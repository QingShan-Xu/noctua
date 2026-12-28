package sync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/heartleo/zlib/core/model"
	"golang.org/x/net/webdav"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestClockRollbackAndObserve(t *testing.T) {
	h := NewHLC("reader")
	now := time.UnixMilli(1000)
	h.now = func() time.Time { return now }
	prev := h.Tick()
	now = time.UnixMilli(1)
	for range 500 {
		ts := h.Tick()
		if ts <= prev {
			t.Fatal("clock regressed")
		}
		prev = ts
	}
	remote := "0000000000001234-ffffffff-z"
	ts, err := h.Observe(remote)
	check(t, err)
	if ts <= remote || h.Tick() <= ts {
		t.Fatal(ts)
	}
	if _, err := h.Observe("broken"); err == nil {
		t.Fatal("bad timestamp accepted")
	}
}

func edit(h *HLC, kind, id, text string) model.SyncOp {
	return model.SyncOp{OpID: model.NewID(), DeviceID: h.node, HLCTS: h.Tick(), EntityType: kind, EntityID: id, OpKind: model.SyncOpUpsert, PayloadJSON: text}
}

func TestOfflineMergeAndCompaction(t *testing.T) {
	ctx := t.Context()
	store := LocalFolderBackend{t.TempDir()}
	a, b := NewEngine(store, Options{}), NewEngine(store, Options{})
	x, y := NewHLC("a"), NewHLC("b")
	shared := model.NewID()
	left := []model.SyncOp{edit(x, "annotation", shared, `{"note_markdown":"left"}`), edit(x, "annotation", model.NewID(), "{}")}
	right := []model.SyncOp{edit(y, "annotation", shared, `{"note_markdown":"right"}`), edit(y, "annotation", model.NewID(), "{}")}
	var wg sync.WaitGroup
	for e, batch := range map[*Engine][]model.SyncOp{a: left, b: right} {
		wg.Go(func() {
			if err := e.PushOps(ctx, batch); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	check(t, a.PushOps(ctx, left))
	for _, e := range []*Engine{a, b} {
		ops, err := e.PullOps(ctx)
		check(t, err)
		if len(ops) != 2 || len(e.remote.Snapshot()) != 4 || len(e.remote.History("annotation", shared)) != 1 {
			t.Fatal(ops)
		}
	}
	if !reflect.DeepEqual(a.remote.Snapshot(), b.remote.Snapshot()) {
		t.Fatal("replicas diverged")
	}
	check(t, b.Compact(ctx))
	keys, err := store.List(ctx, "ops/")
	check(t, err)
	if len(keys) != 1 || !strings.HasSuffix(keys[0], ".snapshot") {
		t.Fatal(keys)
	}
	fresh, err := a.PullOps(ctx)
	check(t, err)
	if len(fresh) != 0 {
		t.Fatal("replayed snapshot")
	}
	replay, err := NewEngine(store, Options{}).PullOps(ctx)
	check(t, err)
	if !reflect.DeepEqual(replay, a.remote.Snapshot()) {
		t.Fatal("lost revision")
	}
	// An older clock can publish after a snapshot.
	old := edit(NewHLC("old"), "tag", model.NewID(), "{}")
	old.HLCTS = "0000000000000001-00000000-old"
	check(t, b.PushOps(ctx, []model.SyncOp{old}))
	fresh, err = a.PullOps(ctx)
	check(t, err)
	if !slices.Equal(fresh, []model.SyncOp{old}) {
		t.Fatal(fresh)
	}
}

func TestMergeAllDeliveryOrders(t *testing.T) {
	h := NewHLC("a")
	for _, kind := range []string{"collection", "annotation", "purify_rule", "tag", "progress"} {
		id := model.NewID()
		ops := []model.SyncOp{edit(h, kind, id, `{"percent":30}`), edit(h, kind, id, `{"percent":10}`), edit(h, kind, id, "")}
		ops[2].OpKind = model.SyncOpDelete
		// Each possible four-delivery trace, including duplicates and omissions.
		for trace := 0; trace < 81; trace++ {
			var m Merger
			seen := map[int]bool{}
			best := -1
			for n, i := trace, 0; i < 4; i, n = i+1, n/3 {
				idx := n % 3
				best = max(best, idx)
				seen[idx] = true
				_, err := m.Merge(ops[idx : idx+1])
				check(t, err)
				r, ok := m.Latest(kind, id)
				if !ok || r.OpID != ops[best].OpID || (r.DeletedAt != 0) != (best == 2) || len(m.History(kind, id)) != len(seen)-1 {
					t.Fatal(kind, trace, r)
				}
			}
		}
	}
}

func TestEncryptedReplica(t *testing.T) {
	store := LocalFolderBackend{t.TempDir()}
	ctx := t.Context()
	opt := Options{Passphrase: []byte("fixture")}
	a := NewEngine(store, opt)
	op := edit(NewHLC("reader"), "annotation", model.NewID(), `{"note_markdown":"fixture private"}`)
	check(t, a.PushOps(ctx, []model.SyncOp{op}))
	plain := []byte("fixture private")
	hash, err := a.PutBlob(ctx, plain)
	check(t, err)
	keys, err := store.List(ctx, "")
	check(t, err)
	for _, key := range keys {
		raw, err := store.Get(ctx, key)
		check(t, err)
		if !bytes.HasPrefix(raw, []byte(magic)) || bytes.Contains(raw, plain) {
			t.Fatal("plaintext stored")
		}
	}
	b := NewEngine(store, opt)
	ops, err := b.PullOps(ctx)
	check(t, err)
	if len(ops) != 1 || ops[0] != op {
		t.Fatal(ops)
	}
	got, err := b.EnsureBlob(ctx, hash)
	check(t, err)
	if !bytes.Equal(got, plain) {
		t.Fatal("wrong content")
	}
	bad := NewEngine(store, Options{Passphrase: []byte("wrong-fixture")})
	if _, err := bad.PullOps(ctx); err == nil {
		t.Fatal("wrong passphrase accepted")
	}
	if _, err := bad.EnsureBlob(ctx, hash); err == nil {
		t.Fatal("wrong passphrase accepted")
	}
}

func TestLRUAndIntegrity(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	store := LocalFolderBackend{t.TempDir()}
	e := NewEngine(store, Options{CacheDir: dir, CacheBytes: 6})
	var hashes []string
	for i, s := range []string{"one", "two", "tri"} {
		hash, err := e.PutBlob(ctx, []byte(s))
		check(t, err)
		hashes = append(hashes, hash)
		if i == 2 {
			_, err = e.EnsureBlob(ctx, hashes[0])
			check(t, err)
		}
		_, err = e.EnsureBlob(ctx, hash)
		check(t, err)
		if i < 2 {
			ts := time.Unix(int64(i+1), 0)
			check(t, os.Chtimes(filepath.Join(dir, hash), ts, ts))
		}
	}
	if _, err := os.Stat(filepath.Join(dir, hashes[1])); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("wrong LRU victim")
	}
	check(t, store.Put(ctx, "blobs/"+hashes[1], []byte("corrupt")))
	if _, err := e.EnsureBlob(ctx, hashes[1]); err == nil {
		t.Fatal("corrupt blob accepted")
	}
}

func exerciseBackend(t *testing.T, b Backend) {
	t.Helper()
	ctx := context.Background()
	if b.Put(ctx, "../escape", nil) == nil {
		t.Fatal("accepted traversal")
	}
	key := "ops/sub/a + b"
	check(t, b.Put(ctx, key, []byte("sample")))
	check(t, b.Put(ctx, key, []byte("update")))
	got, err := b.Get(ctx, key)
	check(t, err)
	if string(got) != "update" {
		t.Fatal(string(got))
	}
	list, err := b.List(ctx, "ops/")
	check(t, err)
	if len(list) != 1 || list[0] != key {
		t.Fatal(list)
	}
	check(t, b.Delete(ctx, key))
	if _, err = b.Get(ctx, key); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestLocalAndWebDAV(t *testing.T) {
	exerciseBackend(t, LocalFolderBackend{t.TempDir()})
	handler := &webdav.Handler{Prefix: "/dav", FileSystem: webdav.NewMemFS(), LockSystem: webdav.NewMemLS()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "test" || p != "fixture" {
			w.WriteHeader(401)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	defer srv.Close()
	exerciseBackend(t, WebDAVBackend{BaseURL: srv.URL + "/dav", Username: "test", Password: "fixture"})
}

func TestS3SignatureAndPagination(t *testing.T) {
	b := S3Backend{Bucket: "library", AccessKey: "test", SecretKey: "fixture", Region: "test-1"}
	req, err := http.NewRequest("GET", "https://store.test/library/A%20+%20B?prefix=a+b%2F&list-type=2", nil)
	check(t, err)
	check(t, b.Sign(req, nil, time.Date(2024, 2, 3, 4, 5, 6, 0, time.UTC)))
	const want = "84deee2745be960c4e7e38f2f0e2e798e11e8d95a53e1a968c8dd416823a0896"
	if !strings.HasSuffix(req.Header.Get("Authorization"), "Signature="+want) {
		t.Fatal("SigV4 mismatch")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" || r.Header.Get("X-Amz-Content-Sha256") != digest(nil) {
			t.Error("missing signed headers")
		}
		if r.Method == "HEAD" {
			return
		}
		if r.URL.Query().Get("prefix") != "ops/" {
			t.Error("missing prefix")
		}
		if r.URL.Query().Get("continuation-token") == "next+" {
			fmt.Fprint(w, "<ListBucketResult><Contents><Key>ops/b</Key></Contents></ListBucketResult>")
		} else {
			fmt.Fprint(w, "<ListBucketResult><Contents><Key>ops/a</Key></Contents><IsTruncated>true</IsTruncated><NextContinuationToken>next+</NextContinuationToken></ListBucketResult>")
		}
	}))
	defer srv.Close()
	b.Endpoint = srv.URL
	check(t, b.Head(t.Context(), "ops/a"))
	got, err := b.List(t.Context(), "ops/")
	check(t, err)
	if !slices.Equal(got, []string{"ops/a", "ops/b"}) {
		t.Fatal(got)
	}
}

func TestNoctuaHTTP(t *testing.T) {
	store := LocalFolderBackend{t.TempDir()}
	srv := httptest.NewServer(NewSyncHandler(store, "fixture", 64))
	defer srv.Close()
	b := NoctuaServerBackend{BaseURL: srv.URL, Token: "fixture"}
	exerciseBackend(t, b)
	if err := b.Put(t.Context(), "oversized", make([]byte, 65)); err == nil {
		t.Fatal("upload limit ignored")
	}
	b.Token = ""
	if _, err := b.List(t.Context(), ""); err == nil {
		t.Fatal("missing credentials accepted")
	}
}

type corruptSnapshotStore struct{ Backend }

func (b corruptSnapshotStore) Put(ctx context.Context, key string, data []byte) error {
	if strings.HasSuffix(key, ".snapshot") {
		data = data[:len(data)/2]
	}
	return b.Backend.Put(ctx, key, data)
}

func TestCompactRequiresVerifiedSnapshot(t *testing.T) {
	ctx := t.Context()
	store := LocalFolderBackend{t.TempDir()}
	e := NewEngine(corruptSnapshotStore{store}, Options{})
	h := NewHLC("test")
	for range 2 {
		check(t, e.PushOps(ctx, []model.SyncOp{edit(h, "annotation", model.NewID(), "{}")}))
	}
	if err := e.Compact(ctx); err == nil {
		t.Fatal("accepted truncated snapshot")
	}
	ops, err := NewEngine(store, Options{}).PullOps(ctx)
	check(t, err)
	if len(ops) != 2 {
		t.Fatal("lost remote batches")
	}
}

func TestResumeProgressRollback(t *testing.T) {
	ctx := t.Context()
	store := LocalFolderBackend{t.TempDir()}
	a := NewEngine(store, Options{})
	h := NewHLC("test")
	earlier := edit(h, "progress", "book", `{"book_id":"book","percent":85}`)
	later := edit(h, "progress", "book", `{"book_id":"book","percent":10}`)
	check(t, a.PushOps(ctx, []model.SyncOp{earlier}))
	state, err := a.Checkpoint()
	check(t, err)
	b, err := ResumeEngine(store, Options{}, state)
	check(t, err)
	check(t, a.PushOps(ctx, []model.SyncOp{later}))
	fresh, err := b.PullOps(ctx)
	check(t, err)
	current, ok := b.Latest("progress", "book")
	history := b.History("progress", "book")
	if !slices.Equal(fresh, []model.SyncOp{later}) || !ok || current.SyncOp != later || len(history) != 1 || history[0].SyncOp != earlier {
		t.Fatal("resume lost progress or replayed old operations")
	}
}

func TestS3ObjectMethods(t *testing.T) {
	store := LocalFolderBackend{t.TempDir()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/library/")
		if r.Header.Get("X-Amz-Security-Token") != "fixture" || !strings.Contains(r.Header.Get("Authorization"), ";x-amz-security-token") {
			t.Error("missing signed session token")
		}
		ctx := r.Context()
		if r.URL.Query().Get("list-type") == "2" {
			keys, err := store.List(ctx, r.URL.Query().Get("prefix"))
			if err != nil {
				t.Error(err)
			}
			fmt.Fprint(w, "<ListBucketResult>")
			for _, k := range keys {
				fmt.Fprintf(w, "<Contents><Key>%s</Key></Contents>", k)
			}
			fmt.Fprint(w, "</ListBucketResult>")
			return
		}
		switch r.Method {
		case "GET":
			data, err := store.Get(ctx, key)
			if err != nil {
				w.WriteHeader(404)
				return
			}
			w.Write(data)
		case "PUT":
			data, err := io.ReadAll(r.Body)
			if err != nil || digest(data) != r.Header.Get("X-Amz-Content-Sha256") {
				t.Error("wrong S3 payload hash")
			}
			if err := store.Put(ctx, key, data); err != nil {
				t.Error(err)
			}
		case "DELETE":
			if err := store.Delete(ctx, key); err != nil {
				t.Error(err)
			}
		default:
			t.Error("unexpected method")
		}
	}))
	defer srv.Close()
	exerciseBackend(t, S3Backend{Endpoint: srv.URL, Bucket: "library", Region: "test-1", AccessKey: "test", SecretKey: "fixture", SessionToken: "fixture"})
}
