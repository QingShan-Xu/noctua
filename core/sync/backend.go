package sync

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Backend stores opaque bytes. Keys are relative slash-separated paths.
// List returns full keys under a directory prefix (empty or ending in "/").
// Missing objects report fs.ErrNotExist.
type Backend interface {
	Get(context.Context, string) ([]byte, error)
	Put(context.Context, string, []byte) error
	List(context.Context, string) ([]string, error)
	Delete(context.Context, string) error
}

func validKey(s string) bool {
	return s != "." && fs.ValidPath(s) && !strings.ContainsAny(s, "\\:\x00\r\n")
}

func validPrefix(p string) bool {
	return p == "" || strings.HasSuffix(p, "/") && validKey(strings.TrimSuffix(p, "/"))
}

func request(ctx context.Context, method, base, key string, data []byte) (*http.Request, error) {
	if key != "" && !validKey(key) && !validPrefix(key) {
		return nil, fs.ErrInvalid
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("invalid sync endpoint")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/" + key
	u.RawPath = ""
	return http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(data))
}

func send(req *http.Request, tr http.RoundTripper) ([]byte, error) {
	client := http.Client{Timeout: 5 * time.Minute, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == 404:
		return nil, fs.ErrNotExist
	case req.Method == "MKCOL" && resp.StatusCode == 405:
		return nil, nil
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return nil, fmt.Errorf("sync %s returned HTTP %d", req.Method, resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}
