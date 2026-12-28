package sync

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/heartleo/zlib/core/model"
)

// LocalFolderBackend publishes by rename so folder watchers only see complete objects.
type LocalFolderBackend struct{ Dir string }

func (b LocalFolderBackend) root(ctx context.Context, key string) (*os.Root, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !validKey(key) {
		return nil, fs.ErrInvalid
	}
	if err := os.MkdirAll(b.Dir, 0700); err != nil {
		return nil, err
	}
	return os.OpenRoot(b.Dir)
}

func (b LocalFolderBackend) Get(ctx context.Context, key string) ([]byte, error) {
	root, err := b.root(ctx, key)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.ReadFile(key)
}

func (b LocalFolderBackend) Put(ctx context.Context, key string, data []byte) error {
	root, err := b.root(ctx, key)
	if err != nil {
		return err
	}
	defer root.Close()
	dir := path.Dir(key)
	if err := root.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp := path.Join(dir, ".partial-"+model.NewID())
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return root.Rename(tmp, key)
}

func (b LocalFolderBackend) Delete(ctx context.Context, key string) error {
	root, err := b.root(ctx, key)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.Remove(key)
}

func (b LocalFolderBackend) List(ctx context.Context, prefix string) ([]string, error) {
	if !validPrefix(prefix) {
		return nil, fs.ErrInvalid
	}
	root, err := b.root(ctx, "list")
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var keys []string
	start := path.Clean(prefix)
	err = fs.WalkDir(root.FS(), start, func(key string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if d.Type().IsRegular() && strings.HasPrefix(key, prefix) && !strings.HasPrefix(d.Name(), ".partial-") {
			keys = append(keys, key)
		}
		return ctx.Err()
	})
	return keys, err
}
