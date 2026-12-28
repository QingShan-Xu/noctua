package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/heartleo/zlib/core/library"
	"github.com/heartleo/zlib/core/model"
	replica "github.com/heartleo/zlib/core/sync"
)

// Sync merges immutable operation IDs across all backends. A failed round
// keeps pulled records for retry and never acknowledges a partial delivery.
func (a *App) Sync(ctx context.Context) error {
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	local, err := a.Store.ListSyncOps("", 0)
	if err != nil {
		return err
	}
	var known replica.Merger
	if _, err = known.Merge(local); err != nil {
		return err
	}
	for _, engine := range a.engines {
		batch, err := engine.PullOps(ctx)
		if err != nil {
			return err
		}
		if _, err = a.inbox.Merge(batch); err != nil {
			return err
		}
	}
	fresh, err := known.Merge(a.inbox.Snapshot())
	if err != nil {
		return err
	}
	ops := known.Snapshot()
	if len(fresh) > 0 {
		if err = a.replay(ctx, fresh, &known); err != nil {
			return err
		}
	}
	books, err := a.Store.ListBooks(library.BookFilter{})
	if err != nil {
		return err
	}
	for i := range books {
		b := &books[i]
		if len(b.Files) == 0 || b.Files[0].Format == "PDF" {
			continue
		}
		toc, err := a.Store.ListChapters(b.ID)
		if err != nil {
			return err
		}
		if len(toc) == 0 {
			ir, err := a.parse(b)
			if err != nil {
				return err
			}
			if err = a.Store.IndexBookContent(b.ID, ir); err != nil {
				return err
			}
		}
	}
	for i, engine := range a.engines {
		if err = a.publishAssets(ctx, i, books); err != nil {
			return err
		}
		for start := 0; start < len(ops); start += 256 {
			if err = engine.PushOps(ctx, ops[start:min(start+256, len(ops))]); err != nil {
				return err
			}
		}
	}
	var ids []string
	for _, op := range local {
		if op.SyncedAt == 0 {
			ids = append(ids, op.OpID)
		}
	}
	for _, op := range fresh {
		ids = append(ids, op.OpID)
	}
	if len(ids) > 0 {
		if err = a.Store.MarkSynced(ids); err != nil {
			return err
		}
	}
	a.events.emit(Event{Type: "sync:completed"})
	return nil
}

func (a *App) publishAssets(ctx context.Context, i int, books []model.Book) error {
	keys, err := a.backends[i].List(ctx, "blobs/")
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, key := range keys {
		seen[key] = true
	}
	upload := func(hash, path string) error {
		if hash == "" || seen["blobs/"+hash] {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if fmt.Sprintf("%x", sha256.Sum256(data)) != hash {
			return errors.New("invalid local asset digest")
		}
		_, err = a.engines[i].PutBlob(ctx, data)
		return err
	}
	for _, b := range books {
		if err = upload(b.CoverHash, a.Store.CoverPath(b.CoverHash)); err != nil {
			return err
		}
		for _, f := range b.Files {
			if err = upload(f.SHA256, f.LocalPath); err != nil {
				return err
			}
		}
	}
	return nil
}

// EnsureBlob reads through the configured encrypted backends. Each engine
// verifies its cache and the plaintext digest before returning any bytes.
func (a *App) EnsureBlob(ctx context.Context, hash string) ([]byte, error) {
	var failures []error
	for _, engine := range a.engines {
		data, err := engine.EnsureBlob(ctx, hash)
		if err == nil {
			return data, nil
		}
		failures = append(failures, err)
	}
	return nil, errors.Join(failures...)
}

func (a *App) assetPath(hash, format string) (string, error) {
	if len(hash) != 64 || hash != strings.ToLower(hash) {
		return "", fs.ErrInvalid
	}
	if _, err := hex.DecodeString(hash); err != nil {
		return "", fs.ErrInvalid
	}
	if format == "" {
		return a.Store.CoverPath(hash), nil
	}
	if len(format) > 16 || strings.Trim(format, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
		return "", fs.ErrInvalid
	}
	return filepath.Join(a.dir, "blobs", "sha256", hash[:2], hash+"."+strings.ToLower(format)), nil
}

func (a *App) fetchAsset(ctx context.Context, hash, format string) error {
	path, err := a.assetPath(hash, format)
	if err != nil {
		return err
	}
	if data, err := os.ReadFile(path); err == nil && fmt.Sprintf("%x", sha256.Sum256(data)) == hash {
		return nil
	}
	data, err := a.EnsureBlob(ctx, hash)
	if err != nil {
		return err
	}
	store := replica.LocalFolderBackend{Dir: filepath.Dir(path)}
	return store.Put(ctx, filepath.Base(path), data)
}

func (a *App) fetchRevision(ctx context.Context, op model.SyncOp, merged *replica.Merger) error {
	if op.OpKind == model.SyncOpDelete {
		return nil
	}
	switch op.EntityType {
	case "book":
		var b model.Book
		if err := json.Unmarshal([]byte(op.PayloadJSON), &b); err != nil {
			return err
		}
		if b.CoverHash != "" {
			return a.fetchAsset(ctx, b.CoverHash, "")
		}
	case "book_file":
		var f model.BookFile
		if err := json.Unmarshal([]byte(op.PayloadJSON), &f); err != nil {
			return err
		}
		if parent, ok := merged.Latest("book", f.BookID); ok && parent.OpKind == model.SyncOpDelete {
			return nil
		}
		if f.LocalPath != "" || f.Format == "" {
			return fs.ErrInvalid
		}
		return a.fetchAsset(ctx, f.SHA256, f.Format)
	}
	return nil
}
