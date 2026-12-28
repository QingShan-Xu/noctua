package sync

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/heartleo/zlib/core/model"
)

type Options struct {
	Passphrase []byte `json:"-"`
	CacheDir   string // private to this replica
	CacheBytes int64  // zero disables disk caching
}

// Keep compressed log records from expanding without bound on a small device.
// This limit does not apply to book assets.
const maxLogBytes = 128 << 20

type logWriter struct {
	io.Writer
	remaining int
}

func (w *logWriter) Write(p []byte) (int, error) {
	if len(p) > w.remaining {
		return 0, errors.New("oplog exceeds size limit")
	}
	w.remaining -= len(p)
	return w.Writer.Write(p)
}

type Engine struct {
	backend        Backend
	opts           Options
	logMu, cacheMu sync.Mutex
	remote         Merger
	seen           map[string]bool
}

func NewEngine(backend Backend, opts Options) *Engine {
	opts.Passphrase = slices.Clone(opts.Passphrase)
	return &Engine{backend: backend, opts: opts, seen: make(map[string]bool)}
}

// Latest and History include acknowledged local and downloaded operations.
func (e *Engine) Latest(kind, id string) (Revision, bool) {
	return e.remote.Latest(kind, id)
}

func (e *Engine) History(kind, id string) []Revision {
	return e.remote.History(kind, id)
}

type checkpoint struct {
	Keys []string       `json:"keys"`
	Ops  []model.SyncOp `json:"ops"`
}

// Checkpoint pairs the download cursor with exactly the revisions it covers.
// Persist it locally after committing the corresponding library changes.
func (e *Engine) Checkpoint() ([]byte, error) {
	e.logMu.Lock()
	defer e.logMu.Unlock()
	raw, err := json.Marshal(checkpoint{slices.Sorted(maps.Keys(e.seen)), e.remote.Snapshot()})
	if err != nil {
		return nil, err
	}
	return e.seal("checkpoint", raw)
}

// ResumeEngine restores an incremental session for the same backend and account.
func ResumeEngine(backend Backend, opts Options, data []byte) (*Engine, error) {
	e := NewEngine(backend, opts)
	raw, err := e.open("checkpoint", data)
	if err != nil {
		return nil, err
	}
	var state checkpoint
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil, err
	}
	for _, key := range state.Keys {
		if !logKey(key) {
			return nil, fs.ErrInvalid
		}
		e.seen[key] = true
	}
	if _, err := e.remote.Merge(state.Ops); err != nil {
		return nil, err
	}
	return e, nil
}

func (e *Engine) seal(scope string, data []byte) ([]byte, error) {
	if len(e.opts.Passphrase) == 0 {
		return data, nil
	}
	return Encrypt(e.opts.Passphrase, data, scope)
}

func (e *Engine) open(scope string, data []byte) ([]byte, error) {
	if len(e.opts.Passphrase) == 0 {
		return data, nil
	}
	return Decrypt(e.opts.Passphrase, data, scope)
}

func (e *Engine) publish(ctx context.Context, ops []model.SyncOp, snapshot bool) (string, error) {
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if err := json.NewEncoder(&logWriter{z, maxLogBytes}).Encode(ops); err != nil {
		return "", err
	}
	if err := z.Close(); err != nil {
		return "", err
	}
	data, err := e.seal("oplog", buf.Bytes())
	if err != nil {
		return "", err
	}
	suffix := ".batch"
	if snapshot {
		suffix = ".snapshot"
	}
	key := "ops/" + digest(data) + suffix
	if e.seen[key] {
		return key, nil
	}
	if err := e.backend.Put(ctx, key, data); err != nil {
		return "", err
	}
	if snapshot {
		// A provider can acknowledge a truncated upload. Never prune the
		// originals until the replacement is readable and byte-identical.
		got, err := e.backend.Get(ctx, key)
		if err != nil {
			return "", err
		}
		if !bytes.Equal(got, data) {
			return "", errors.Join(errors.New("snapshot verification failed"), e.backend.Delete(ctx, key))
		}
	}
	return key, nil
}

// PushOps accepts a retry of the same local outbox. Only publish operations
// absent from this replica's acknowledged remote state.
func (e *Engine) PushOps(ctx context.Context, ops []model.SyncOp) error {
	e.logMu.Lock()
	defer e.logMu.Unlock()
	var batch Merger
	unique, err := batch.Merge(ops)
	if err != nil {
		return err
	}
	var fresh []model.SyncOp
	for _, op := range unique {
		if r, ok := e.remote.byID[op.OpID]; ok {
			if r.SyncOp != op {
				return errors.New("conflicting operation ID")
			}
			continue
		}
		fresh = append(fresh, op)
	}
	if len(fresh) == 0 {
		return nil
	}
	key, err := e.publish(ctx, fresh, false)
	if err != nil {
		return err
	}
	if _, err = e.remote.Merge(fresh); err != nil {
		return err
	}
	e.seen[key] = true
	return nil
}

func (e *Engine) readBatch(ctx context.Context, key string) ([]model.SyncOp, error) {
	data, err := e.backend.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	if strings.SplitN(key[4:], ".", 2)[0] != digest(data) {
		return nil, errors.New("oplog digest mismatch")
	}
	data, err = e.open("oplog", data)
	if err != nil {
		return nil, err
	}
	z, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer z.Close()
	raw, err := io.ReadAll(io.LimitReader(z, maxLogBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxLogBytes {
		return nil, errors.New("oplog exceeds size limit")
	}
	var ops []model.SyncOp
	if err = json.Unmarshal(raw, &ops); err != nil {
		return nil, err
	}
	return ops, nil
}

func logKey(key string) bool {
	name, ok := strings.CutPrefix(key, "ops/")
	hash, suffix, _ := strings.Cut(name, ".")
	return ok && validHash(hash) && (suffix == "batch" || suffix == "snapshot")
}

// PullOps tracks immutable object identities rather than a high-water timestamp.
// A device offline for a month can still publish older, previously unseen edits.
// On restart, replay is safe because operation IDs are immutable.
func (e *Engine) PullOps(ctx context.Context) ([]model.SyncOp, error) {
	e.logMu.Lock()
	defer e.logMu.Unlock()
	keys, err := e.backend.List(ctx, "ops/")
	if err != nil {
		return nil, err
	}
	next := make(map[string]bool, len(keys))
	var batch []model.SyncOp
	for _, key := range keys {
		if !logKey(key) || next[key] {
			continue
		}
		next[key] = true
		if e.seen[key] {
			continue
		}
		ops, err := e.readBatch(ctx, key)
		if err != nil {
			return nil, err
		}
		batch = append(batch, ops...)
	}
	fresh, err := e.remote.Merge(batch)
	if err != nil {
		return nil, err
	}
	e.seen = next
	return fresh, nil
}

// Compact writes a lossless compressed snapshot before deleting only the
// immutable objects it actually read. Concurrent uploads survive compaction.
func (e *Engine) Compact(ctx context.Context) error {
	e.logMu.Lock()
	defer e.logMu.Unlock()
	reader := NewEngine(e.backend, e.opts)
	if _, err := reader.PullOps(ctx); err != nil {
		return err
	}
	if len(reader.seen) < 2 {
		return nil
	}
	key, err := reader.publish(ctx, reader.remote.Snapshot(), true)
	if err != nil {
		return err
	}
	for old := range reader.seen {
		if old == key {
			continue
		}
		if err := e.backend.Delete(ctx, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// RunCompaction blocks until cancellation or a storage error.
func (e *Engine) RunCompaction(ctx context.Context, interval time.Duration) error {
	if interval <= 0 {
		return errors.New("compaction interval must be positive")
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := e.Compact(ctx); err != nil {
				return err
			}
		}
	}
}

func validHash(hash string) bool {
	if len(hash) != 64 || hash != strings.ToLower(hash) {
		return false
	}
	_, err := hex.DecodeString(hash)
	return err == nil
}

func (e *Engine) PutBlob(ctx context.Context, data []byte) (string, error) {
	hash := digest(data)
	key := "blobs/" + hash
	sealed, err := e.seal(key, data)
	if err != nil {
		return "", err
	}
	return hash, e.backend.Put(ctx, key, sealed)
}

// EnsureBlob verifies even cache hits. Assets larger than the entire quota
// are returned directly without evicting the rest of the library.
func (e *Engine) EnsureBlob(ctx context.Context, hash string) ([]byte, error) {
	if !validHash(hash) {
		return nil, fs.ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	e.cacheMu.Lock()
	defer e.cacheMu.Unlock()
	cache := LocalFolderBackend{Dir: e.opts.CacheDir}
	enabled := cache.Dir != "" && e.opts.CacheBytes > 0
	if enabled {
		data, err := cache.Get(ctx, hash)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err == nil && digest(data) == hash {
			now := time.Now()
			if err := os.Chtimes(filepath.Join(cache.Dir, hash), now, now); err != nil {
				return nil, err
			}
			return data, e.evict(cache.Dir)
		}
	}
	key := "blobs/" + hash
	data, err := e.backend.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	data, err = e.open(key, data)
	if err != nil {
		return nil, err
	}
	if digest(data) != hash {
		return nil, errors.New("blob digest mismatch")
	}
	if enabled && int64(len(data)) <= e.opts.CacheBytes {
		if err := cache.Put(ctx, hash, data); err != nil {
			return nil, err
		}
		if err := e.evict(cache.Dir); err != nil {
			return nil, err
		}
	}
	return data, nil
}

func (e *Engine) evict(dir string) error {
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var entries []fs.FileInfo
	var total int64
	for _, file := range files {
		if !validHash(file.Name()) || !file.Type().IsRegular() {
			continue
		}
		info, err := file.Info()
		if err != nil {
			return err
		}
		entries = append(entries, info)
		total += info.Size()
	}
	slices.SortFunc(entries, func(a, b fs.FileInfo) int { return a.ModTime().Compare(b.ModTime()) })
	for _, entry := range entries {
		if total <= e.opts.CacheBytes {
			break
		}
		if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
		total -= entry.Size()
	}
	return nil
}
