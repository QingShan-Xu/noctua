// Package server serves the Noctua library over HTTP, SSE, OPDS and Sync.
package server

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/heartleo/zlib/core/format"
	"github.com/heartleo/zlib/core/plugin"
	"github.com/heartleo/zlib/core/service"
	"github.com/heartleo/zlib/core/source"
	replica "github.com/heartleo/zlib/core/sync"
)

type ServerConfig struct {
	Token           string `json:"-"`
	WebDir          string
	AllowedOrigins  []string
	MaxRequestBytes int64
	// ImportDir confines path imports, including symlinks, to this directory.
	// Without it only direct loopback requests without an Origin can use paths.
	ImportDir string
}

type api struct {
	*service.App
	cfg   ServerConfig
	uiKey [32]byte
}

func NewHandler(app *service.App, cfg ServerConfig) http.Handler {
	if cfg.MaxRequestBytes <= 0 {
		cfg.MaxRequestBytes = 128 << 20
	}
	s := &api{App: app, cfg: cfg}
	rand.Read(s.uiKey[:])
	m := http.NewServeMux()
	m.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) { jsonOut(w, 200, map[string]string{"status": "ok"}) })
	m.HandleFunc("GET /api/v1/events", s.events)
	s.bookRoutes(m)
	s.pluginRoutes(m)
	s.thoughtRoutes(m)
	s.studioRoutes(m)
	s.opdsRoutes(m)
	if cfg.Token != "" {
		m.HandleFunc("POST /api/v1/sync", func(w http.ResponseWriter, r *http.Request) {
			if err := app.Sync(r.Context()); err != nil {
				problem(w, 502, "sync failed")
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	}
	m.Handle("/api/sync/", replica.NewSyncHandler(app.SyncStore, cfg.Token, cfg.MaxRequestBytes))
	// Reserve API prefixes even when a static directory is mounted.
	m.Handle("/api/", http.NotFoundHandler())
	m.Handle("/opds/", http.NotFoundHandler())
	if cfg.WebDir != "" {
		m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" && r.Method != "HEAD" {
				http.NotFound(w, r)
				return
			}
			dir, err := os.OpenRoot(cfg.WebDir)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			defer dir.Close()
			http.FileServerFS(dir.FS()).ServeHTTP(w, r)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Add("Vary", "Origin")
		origin := r.Header.Get("Origin")
		if origin != "" {
			if !s.allowOrigin(r, origin) && !frameOrigin(m, r) {
				problem(w, 403, "origin denied")
				return
			}
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Methods", "GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Range, Last-Event-ID")
			h.Set("Access-Control-Expose-Headers", "Content-Disposition, ETag, Content-Range")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(204)
			return
		}
		// The static app must load before a reader can enter a token.
		if cfg.WebDir != "" {
			if handler, pattern := m.Handler(r); pattern == "/" {
				handler.ServeHTTP(w, r)
				return
			}
		}
		bearer := cfg.Token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+cfg.Token)) == 1
		if (cfg.Token != "" || origin == "null") && !bearer && !s.pluginAuth(m, r) {
			h.Set("WWW-Authenticate", "Bearer")
			problem(w, 401, "bearer token required")
			return
		}
		limit := cfg.MaxRequestBytes
		if !strings.HasPrefix(r.URL.Path, "/api/sync/") && r.URL.Path != "/api/v1/books/import" && r.URL.Path != "/api/v1/sources/import-legado" {
			limit = min(limit, 2<<20)
		}
		if r.ContentLength > limit {
			problem(w, 413, "request too large")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		m.ServeHTTP(w, r)
	})
}

func (s *api) allowOrigin(r *http.Request, origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.User != nil || u.Hostname() == "" || u.Path != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	if u.Host == r.Host && (u.Scheme == "https") == (r.TLS != nil) {
		return true
	}
	if s.cfg.AllowedOrigins == nil {
		return loopback(u.Hostname())
	}
	return slices.Contains(s.cfg.AllowedOrigins, origin) || slices.Contains(s.cfg.AllowedOrigins, "*")
}

func loopback(host string) bool { return host == "localhost" || net.ParseIP(host).IsLoopback() }

func jsonOut(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, status int, message string) {
	jsonOut(w, status, map[string]string{"error": message})
}

// Parser and storage errors may include paths, URLs or provider data.
func fail(w http.ResponseWriter, err error) {
	var large *http.MaxBytesError
	var auth *plugin.ErrAuthRequired
	var public *plugin.PublicError
	switch {
	case errors.As(err, &public):
		problem(w, 422, public.Message)
	case errors.As(err, &auth):
		jsonOut(w, 401, map[string]any{"needs_auth": true, "plugin_id": auth.PluginID, "message": auth.Message})
	case errors.Is(err, fs.ErrExist):
		problem(w, 409, "already installed")
	case errors.As(err, &large), errors.Is(err, source.ErrResponseTooLarge):
		problem(w, 413, "request too large")
	case errors.Is(err, sql.ErrNoRows), errors.Is(err, fs.ErrNotExist), errors.Is(err, source.ErrNotFound):
		problem(w, 404, "not found")
	case errors.Is(err, fs.ErrPermission):
		problem(w, 403, "access denied")
	case errors.Is(err, format.ErrUnsupportedFormat):
		problem(w, 415, "unsupported book format")
	case errors.Is(err, service.ErrBoundary):
		problem(w, 422, service.ErrBoundary.Error())
	case errors.Is(err, source.ErrUnsafeURL):
		problem(w, 400, "unsafe URL")
	case errors.Is(err, sql.ErrConnDone), errors.Is(err, fs.ErrClosed):
		problem(w, 503, "library unavailable")
	default:
		problem(w, 400, "invalid request")
	}
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		fail(w, err)
		return false
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		fail(w, err)
		return false
	}
	if string(raw) == "null" || json.Unmarshal(raw, dst) != nil {
		problem(w, 400, "invalid JSON")
		return false
	}
	return true
}

func respond(w http.ResponseWriter, v any, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	jsonOut(w, 200, v)
}

func list[T any](w http.ResponseWriter, v []T, err error) {
	if v == nil {
		v = []T{}
	}
	respond(w, v, err)
}

func deleted(w http.ResponseWriter, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}

func (s *api) events(w http.ResponseWriter, r *http.Request) {
	ch, cancel := s.SubscribeEvents()
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	ctrl := http.NewResponseController(w)
	io.WriteString(w, ": connected\n\n")
	if ctrl.Flush() != nil {
		return
	}
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case e, ok := <-ch:
			if !ok {
				return
			}
			data, _ := json.Marshal(e)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Type, data)
		case <-ticker.C:
			io.WriteString(w, ": keepalive\n\n")
		}
		if ctrl.Flush() != nil {
			return
		}
	}
}
