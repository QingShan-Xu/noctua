package server

import (
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/heartleo/zlib/core/plugin"
)

const (
	pluginBase  = "/api/v1/plugins"
	callPattern = "POST " + pluginBase + "/{id}/call/{method}"
)

func (s *api) pluginRoutes(m *http.ServeMux) {
	m.HandleFunc("GET "+pluginBase, func(w http.ResponseWriter, r *http.Request) { jsonOut(w, 200, s.ListPlugins()) })
	m.HandleFunc("GET "+pluginBase+"/registry", s.registry)
	m.HandleFunc("POST "+pluginBase+"/install", s.install)
	m.HandleFunc("PATCH "+pluginBase+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Enabled     *bool    `json:"enabled"`
			ShowOnHome  *bool    `json:"show_on_home"`
			ChartWeight *float64 `json:"chart_weight"`
		}
		if !decode(w, r, &req) {
			return
		}
		if req.Enabled == nil && req.ShowOnHome == nil && req.ChartWeight == nil {
			problem(w, 400, "missing enabled, show_on_home or chart_weight")
			return
		}
		id := r.PathValue("id")
		var (
			v   any
			err error
		)
		if req.Enabled != nil {
			v, err = s.SetPluginEnabled(id, *req.Enabled)
		}
		if err == nil && req.ShowOnHome != nil {
			v, err = s.SetPluginShowOnHome(id, *req.ShowOnHome)
		}
		if err == nil && req.ChartWeight != nil {
			v, err = s.SetPluginChartWeight(id, *req.ChartWeight)
		}
		respond(w, v, err)
	})
	m.HandleFunc("DELETE "+pluginBase+"/{id}", func(w http.ResponseWriter, r *http.Request) { deleted(w, s.UninstallPlugin(r.PathValue("id"))) })
	m.HandleFunc("GET "+pluginBase+"/{id}/auth/status", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.PluginAuthStatus(r.Context(), r.PathValue("id"))
		respond(w, v, err)
	})
	m.HandleFunc("POST "+pluginBase+"/{id}/auth/step", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			StepID string         `json:"step_id"`
			Input  map[string]any `json:"input"`
		}
		if !decode(w, r, &req) {
			return
		}
		v, err := s.PluginAuthStep(r.Context(), r.PathValue("id"), req.StepID, req.Input)
		respond(w, v, err)
	})
	m.HandleFunc("POST "+pluginBase+"/{id}/auth/poll", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			PollToken string `json:"poll_token"`
		}
		if !decode(w, r, &req) {
			return
		}
		v, err := s.PluginAuthPoll(r.Context(), r.PathValue("id"), req.PollToken)
		respond(w, v, err)
	})
	m.HandleFunc("POST "+pluginBase+"/{id}/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.PluginAuthLogout(r.Context(), r.PathValue("id"))
		respond(w, v, err)
	})
	m.HandleFunc(callPattern, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Args []any `json:"args"`
		}
		if !decode(w, r, &req) {
			return
		}
		v, err := s.CallPlugin(r.Context(), r.PathValue("id"), r.PathValue("method"), req.Args...)
		respond(w, v, err)
	})
	m.HandleFunc("GET "+pluginBase+"/{id}/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		v, err := s.SearchPlugin(r.Context(), r.PathValue("id"), q.Get("q"), max(1, page))
		list(w, v, err)
	})
	m.HandleFunc("GET "+pluginBase+"/{id}/discover", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page, _ := strconv.Atoi(q.Get("page"))
		v, err := s.DiscoverPlugin(r.Context(), r.PathValue("id"), q.Get("category"), max(1, page))
		list(w, v, err)
	})
	m.HandleFunc("GET "+pluginBase+"/{id}/detail", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.PluginBookDetail(r.Context(), r.PathValue("id"), r.URL.Query().Get("ref"))
		respond(w, v, err)
	})
	m.HandleFunc("POST "+pluginBase+"/{id}/acquire", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Ref string `json:"ref"`
		}
		if !decode(w, r, &req) {
			return
		}
		if req.Ref == "" {
			problem(w, 400, "missing ref")
			return
		}
		b, err := s.AcquireFromPlugin(r.Context(), r.PathValue("id"), req.Ref)
		if err != nil {
			fail(w, err)
			return
		}
		jsonOut(w, 200, publicBook(b))
	})
	m.HandleFunc("POST "+pluginBase+"/{id}/deliver", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			BookID string `json:"book_id"`
		}
		if !decode(w, r, &req) {
			return
		}
		v, err := s.DeliverWithPlugin(r.Context(), r.PathValue("id"), req.BookID)
		respond(w, v, err)
	})
}

// Keep the same filesystem boundary as book imports. A remote client must
// use an administrator-provided root, including for directories and zip files.
func (s *api) pluginPath(r *http.Request, name string) (*os.Root, string, error) {
	if s.cfg.ImportDir == "" {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !loopback(host) || !localHost(r.Host) || r.Header.Get("Origin") != "" || r.Header.Get("Forwarded") != "" || r.Header.Get("X-Forwarded-For") != "" {
			return nil, "", fs.ErrPermission
		}
		return nil, name, nil
	}
	if filepath.IsAbs(name) {
		base, err := filepath.Abs(s.cfg.ImportDir)
		if err != nil {
			return nil, "", err
		}
		name, err = filepath.Rel(base, name)
		if err != nil {
			return nil, "", fs.ErrPermission
		}
	}
	if !filepath.IsLocal(name) {
		return nil, "", fs.ErrPermission
	}
	root, err := os.OpenRoot(s.cfg.ImportDir)
	return root, name, err
}

func (s *api) registry(w http.ResponseWriter, r *http.Request) {
	src := r.URL.Query().Get("source")
	if !strings.HasPrefix(src, "https://") {
		root, name, err := s.pluginPath(r, src)
		if err != nil {
			fail(w, err)
			return
		}
		if root != nil {
			defer root.Close()
			f, e := root.Open(name)
			if e != nil {
				fail(w, e)
				return
			}
			defer f.Close()
			v, e := plugin.ReadRegistry(f)
			list(w, v, e)
			return
		}
	}
	v, err := s.LoadPluginRegistry(r.Context(), src)
	list(w, v, err)
}

func (s *api) install(w http.ResponseWriter, r *http.Request) {
	var req plugin.InstallRequest
	if !decode(w, r, &req) {
		return
	}
	if req.Path != "" {
		var err error
		req.Root, req.Path, err = s.pluginPath(r, req.Path)
		if err != nil {
			fail(w, err)
			return
		}
		if req.Root != nil {
			defer req.Root.Close()
		}
	}
	v, err := s.InstallPlugin(r.Context(), req)
	if err != nil {
		fail(w, err)
		return
	}
	jsonOut(w, 201, v)
}
