package sync

import (
	"context"
	"encoding/xml"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

type WebDAVBackend struct {
	BaseURL, Username string
	Password          string `json:"-"`
	Transport         http.RoundTripper
}

func (b WebDAVBackend) do(ctx context.Context, method, key string, data []byte) ([]byte, error) {
	req, err := request(ctx, method, b.BaseURL, key, data)
	if err != nil {
		return nil, err
	}
	if b.Username != "" {
		req.SetBasicAuth(b.Username, b.Password)
	}
	if method == "PROPFIND" {
		req.Header.Set("Depth", "1")
		req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	}
	return send(req, b.Transport)
}

func (b WebDAVBackend) Get(ctx context.Context, key string) ([]byte, error) {
	if !validKey(key) {
		return nil, fs.ErrInvalid
	}
	return b.do(ctx, "GET", key, nil)
}

func (b WebDAVBackend) Delete(ctx context.Context, key string) error {
	if !validKey(key) {
		return fs.ErrInvalid
	}
	_, err := b.do(ctx, "DELETE", key, nil)
	return err
}

func (b WebDAVBackend) Put(ctx context.Context, key string, data []byte) error {
	if !validKey(key) {
		return fs.ErrInvalid
	}
	for i, c := range key {
		if c == '/' {
			if _, err := b.do(ctx, "MKCOL", key[:i], nil); err != nil {
				return err
			}
		}
	}
	_, err := b.do(ctx, "PUT", key, data)
	return err
}

func (b WebDAVBackend) List(ctx context.Context, prefix string) ([]string, error) {
	if !validPrefix(prefix) {
		return nil, fs.ErrInvalid
	}
	base, err := request(ctx, "PROPFIND", b.BaseURL, "", nil)
	if err != nil {
		return nil, err
	}
	const body = `<propfind xmlns="DAV:"><prop><resourcetype/></prop></propfind>`
	var keys []string
	dirs := []string{prefix}
	seen := map[string]bool{}
	// Depth one works on servers that disable infinite-depth queries.
	for len(dirs) > 0 {
		dir := dirs[0]
		dirs = dirs[1:]
		if seen[dir] {
			continue
		}
		seen[dir] = true
		data, err := b.do(ctx, "PROPFIND", dir, []byte(body))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var multistatus struct {
			XMLName xml.Name `xml:"multistatus"`
			Items   []struct {
				Href      string    `xml:"href"`
				Directory *struct{} `xml:"propstat>prop>resourcetype>collection"`
			} `xml:"response"`
		}
		if err := xml.Unmarshal(data, &multistatus); err != nil {
			return nil, err
		}
		parent := base.URL.JoinPath(dir, "/")
		for _, item := range multistatus.Items {
			u, err := parent.Parse(item.Href)
			if err != nil {
				return nil, err
			}
			key, ok := strings.CutPrefix(u.Path, base.URL.Path)
			key = strings.TrimSuffix(key, "/")
			if !ok || !validKey(key) || path.Dir(key) != path.Clean(dir) {
				continue
			}
			if item.Directory != nil || strings.HasSuffix(u.Path, "/") {
				dirs = append(dirs, key+"/")
			} else {
				keys = append(keys, key)
			}
		}
	}
	return keys, nil
}
