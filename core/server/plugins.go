package server

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/heartleo/zlib/core/plugin"
	"golang.org/x/net/html"
)

const (
	pluginBase  = "/api/v1/plugins"
	uiPattern   = "GET " + pluginBase + "/{id}/ui/{path...}"
	callPattern = "POST " + pluginBase + "/{id}/call/{method}"
)

func (s *api) pluginRoutes(m *http.ServeMux) {
	m.HandleFunc("GET "+pluginBase, func(w http.ResponseWriter, r *http.Request) { jsonOut(w, 200, s.ListPlugins()) })
	m.HandleFunc("GET "+pluginBase+"/registry", s.registry)
	m.HandleFunc("POST "+pluginBase+"/install", s.install)
	m.HandleFunc("PATCH "+pluginBase+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Enabled    *bool `json:"enabled"`
			ShowOnHome *bool `json:"show_on_home"`
		}
		if !decode(w, r, &req) {
			return
		}
		if req.Enabled == nil && req.ShowOnHome == nil {
			problem(w, 400, "missing enabled or show_on_home")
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
		respond(w, v, err)
	})
	m.HandleFunc("DELETE "+pluginBase+"/{id}", func(w http.ResponseWriter, r *http.Request) { deleted(w, s.UninstallPlugin(r.PathValue("id"))) })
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
	m.HandleFunc(uiPattern, s.pluginUI)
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

// An opaque-origin frame can authenticate its own calls and subresources
// without receiving the server bearer in the generated document.
func (s *api) frameToken(id, expires string) string {
	mac := hmac.New(sha256.New, s.uiKey[:])
	io.WriteString(mac, id+"\x00"+expires)
	return expires + "." + hex.EncodeToString(mac.Sum(nil))
}

func (s *api) validFrame(id, tok string) bool {
	exp, _, ok := strings.Cut(tok, ".")
	n, err := strconv.ParseInt(exp, 10, 64)
	return ok && err == nil && n >= time.Now().Unix() && hmac.Equal([]byte(tok), []byte(s.frameToken(id, exp)))
}

func (s *api) pluginAuth(m *http.ServeMux, r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, pluginBase+"/") {
		return false
	}
	_, pattern := m.Handler(r)
	id, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, pluginBase+"/"), "/")
	switch pattern {
	case uiPattern:
		if r.Method != http.MethodGet {
			return false
		}
		token := r.URL.Query().Get("ui_token")
		return s.cfg.Token != "" && subtle.ConstantTimeCompare([]byte(s.cfg.Token), []byte(token)) == 1 || s.validFrame(id, token)
	case callPattern:
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		return ok && s.validFrame(id, tok)
	}
	return false
}

func frameOrigin(m *http.ServeMux, r *http.Request) bool {
	if r.Header.Get("Origin") != "null" {
		return false
	}
	probe := *r
	if r.Method == http.MethodOptions {
		probe.Method = r.Header.Get("Access-Control-Request-Method")
	}
	_, pattern := m.Handler(&probe)
	return pattern == callPattern || pattern == uiPattern
}

func (s *api) pluginUI(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	info, err := s.Plugins.Get(id)
	if err != nil {
		fail(w, err)
		return
	}
	root, err := s.Plugins.OpenUIRoot(id)
	if err != nil {
		fail(w, err)
		return
	}
	defer root.Close()
	name := r.PathValue("path")
	entry := strings.TrimPrefix(info.Manifest.UI, "ui/")
	if name == "" {
		name = entry
	}
	if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") {
		http.NotFound(w, r)
		return
	}
	f, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	nonce := rand.Text()
	w.Header().Set("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; base-uri 'none'; form-action 'none'; script-src 'self' 'nonce-"+nonce+"'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'")
	if name != entry {
		if mt := mime.TypeByExtension(path.Ext(name)); mt != "" {
			w.Header().Set("Content-Type", mt)
		}
		http.ServeContent(w, r, name, st.ModTime(), f)
		return
	}
	token := s.frameToken(id, strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10))
	// Browser navigation must shed the full query credential before any
	// plugin script can observe location.search.
	if s.cfg.Token != "" && r.Header.Get("Sec-Fetch-Mode") == "navigate" && subtle.ConstantTimeCompare([]byte(s.cfg.Token), []byte(r.URL.Query().Get("ui_token"))) == 1 {
		http.Redirect(w, r, info.UIURL+"?ui_token="+token, http.StatusFound)
		return
	}
	cfg, _ := json.Marshal(map[string]string{"id": id, "token": token, "base": pluginBase + "/" + id + "/call/"})
	body, err := bridgeHTML(f, nonce, string(cfg), info.UIURL+strings.TrimPrefix(path.Dir(entry)+"/", "./"), token)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(body)
}

// Only relative resources inside this package receive the scoped token.
// A tokenizer keeps markup in strings, comments and inline scripts intact.
func bridgeHTML(r io.Reader, nonce, cfg, base, token string) ([]byte, error) {
	z := html.NewTokenizer(r)
	var body bytes.Buffer
	bridge := "<script nonce=\"" + nonce + "\">(" + bridgeJS + ")(" + cfg + ")</script>"
	injected := false
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if !errors.Is(z.Err(), io.EOF) {
				return nil, z.Err()
			}
			if !injected {
				return append([]byte(bridge), body.Bytes()...), nil
			}
			return body.Bytes(), nil
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			body.Write(z.Raw())
			continue
		}
		t := z.Token()
		for i, a := range t.Attr {
			if a.Key != "src" && !(t.Data == "link" && a.Key == "href") {
				continue
			}
			u, err := url.Parse(strings.TrimPrefix(a.Val, "./"))
			if err != nil || u.IsAbs() || u.Host != "" || !fs.ValidPath(u.Path) || strings.ContainsAny(u.Path, "\\:") {
				continue
			}
			u.Path = base + u.Path
			q := u.Query()
			q.Set("ui_token", token)
			u.RawQuery = q.Encode()
			t.Attr[i].Val = u.String()
		}
		if t.Data == "script" && slices.IndexFunc(t.Attr, func(a html.Attribute) bool { return a.Key == "src" }) < 0 {
			t.Attr = append(t.Attr, html.Attribute{Key: "nonce", Val: nonce})
		}
		body.WriteString(t.String())
		if t.Data == "head" && !injected {
			body.WriteString(bridge)
			injected = true
		}
	}
}

const bridgeJS = `function({id,token,base}){
 const post=(event,payload)=>{
  const message={type:"noctua-plugin",plugin_id:id,event,payload};
  window.webkit?.messageHandlers?.noctua?.postMessage(message);
  if(parent!==window) parent.postMessage(message,"*");
 };
 function proxy(method,args){
  return new Promise((resolve,reject)=>{
   const channel=new MessageChannel();
   const timer=setTimeout(()=>{channel.port1.close();reject(Error("RPC timeout"))},60000);
   channel.port1.onmessage=({data})=>{
    clearTimeout(timer); channel.port1.close();
    if(data.error)reject(Error(data.error));else resolve(data.result);
   };
   parent.postMessage({type:"noctua-plugin-call",plugin_id:id,method,args},"*",[channel.port2]);
  });
 }
 window.noctuaPlugin=Object.freeze({notify:post,async call(method,...args){
  if(!method || method==="." || method===".." || method.includes("/")) throw Error("Invalid method");
  if(window.__NOCTUA_PROXY__ && parent!==window)return proxy(method,args);
  const headers={"Content-Type":"application/json",Authorization:"Bearer "+(window.__NOCTUA_TOKEN__||token)};
  const res=await fetch(base+encodeURIComponent(method),{method:"POST",headers,body:JSON.stringify({args})});
  const value=await res.json();
  if(!res.ok)throw Error(value.message||value.error);
  return value.result;
 }});
}`
