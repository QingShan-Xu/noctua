package sync

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
)

// NoctuaServerBackend speaks the opaque-object Sync API. BaseURL is the
// server origin, optionally including a reverse proxy prefix.
type NoctuaServerBackend struct {
	BaseURL   string
	Token     string `json:"-"`
	Transport http.RoundTripper
}

func (b NoctuaServerBackend) do(ctx context.Context, method, key, prefix string, data []byte) ([]byte, error) {
	route := "api/sync/objects"
	if key != "" {
		route += "/" + key
	}
	req, err := request(ctx, method, b.BaseURL, route, data)
	if err != nil {
		return nil, err
	}
	if key == "" {
		req.URL.RawQuery = "prefix=" + url.QueryEscape(prefix)
	}
	if b.Token != "" {
		req.Header.Set("Authorization", "Bearer "+b.Token)
	}
	if method == "PUT" {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	return send(req, b.Transport)
}

func (b NoctuaServerBackend) Get(ctx context.Context, key string) ([]byte, error) {
	if !validKey(key) {
		return nil, fs.ErrInvalid
	}
	return b.do(ctx, "GET", key, "", nil)
}

func (b NoctuaServerBackend) Put(ctx context.Context, key string, data []byte) error {
	if !validKey(key) {
		return fs.ErrInvalid
	}
	_, err := b.do(ctx, "PUT", key, "", data)
	return err
}

func (b NoctuaServerBackend) Delete(ctx context.Context, key string) error {
	if !validKey(key) {
		return fs.ErrInvalid
	}
	_, err := b.do(ctx, "DELETE", key, "", nil)
	return err
}

func (b NoctuaServerBackend) List(ctx context.Context, prefix string) ([]string, error) {
	if !validPrefix(prefix) {
		return nil, fs.ErrInvalid
	}
	data, err := b.do(ctx, "GET", "", prefix, nil)
	if err != nil {
		return nil, err
	}
	var result struct {
		Keys []string `json:"keys"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	for _, key := range result.Keys {
		if !validKey(key) || !strings.HasPrefix(key, prefix) {
			return nil, fs.ErrInvalid
		}
	}
	return result.Keys, nil
}

// NewSyncHandler serves the same opaque object API as NoctuaServerBackend.
// Mount on a TLS server with a dedicated backend per account. It refuses
// unauthenticated access even when the host omitted its token.
func NewSyncHandler(store Backend, token string, maxObjectBytes int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		ctx := r.Context()
		const route = "/api/sync/objects"
		var err error
		if r.URL.Path == route && r.Method == "GET" {
			prefix := r.URL.Query().Get("prefix")
			if !validPrefix(prefix) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			var keys []string
			keys, err = store.List(ctx, prefix)
			if err == nil {
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string][]string{"keys": keys})
				return
			}
		} else {
			key, ok := strings.CutPrefix(r.URL.Path, route+"/")
			if !ok || !validKey(key) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			switch r.Method {
			case "GET":
				var data []byte
				data, err = store.Get(ctx, key)
				if err == nil {
					w.Header().Set("Content-Type", "application/octet-stream")
					w.Write(data)
					return
				}
			case "PUT":
				data, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, maxObjectBytes))
				if readErr != nil {
					var tooLarge *http.MaxBytesError
					if errors.As(readErr, &tooLarge) {
						w.WriteHeader(http.StatusRequestEntityTooLarge)
					} else {
						w.WriteHeader(http.StatusBadRequest)
					}
					return
				}
				err = store.Put(ctx, key, data)
			case "DELETE":
				err = store.Delete(ctx, key)
			default:
				w.Header().Set("Allow", "GET, PUT, DELETE")
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
		}
		switch {
		case errors.Is(err, fs.ErrNotExist):
			w.WriteHeader(http.StatusNotFound)
		case err != nil:
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
}
