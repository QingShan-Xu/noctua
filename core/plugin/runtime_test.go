package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MoeForge/moejs"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/reader"
	"github.com/heartleo/zlib/core/source"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, dir, name, data string) {
	t.Helper()
	file := filepath.Join(dir, name)
	check(t, os.MkdirAll(filepath.Dir(file), 0700))
	check(t, os.WriteFile(file, []byte(data), 0600))
}

func fixture(t *testing.T, id, body string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, "main.mjs", body)
	write(t, dir, "plugin.json", fmt.Sprintf(`{"id":%q,"name":"Fixture","version":"1.0.0","description":"Mock","entrypoint":"main.mjs","capabilities":["content_source","deliver_book"],"permissions":["storage:sandbox","network:http","secrets"],"sha256":"%x"}`, id, sha256.Sum256([]byte(body))))
	return dir
}

func manager(t *testing.T, opts Options) *Manager {
	t.Helper()
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "NOCTUA_PROXY", "ZLIB_PROXY"} {
		t.Setenv(name, "")
	}
	m, err := NewManager(t.TempDir(), opts)
	check(t, err)
	t.Cleanup(m.Close)
	return m
}

func install(t *testing.T, m *Manager, id, body string) model.InstalledPlugin {
	t.Helper()
	p, err := m.InstallFromDir(fixture(t, id, body), "")
	check(t, err)
	return p
}

func TestModulesAndIsolation(t *testing.T) {
	m := manager(t, Options{})
	for _, id := range []string{"one", "two"} {
		dir := fixture(t, id, `
   import {store} from "./lib/write.ts"
   import {readFileSync} from "node:fs"
   let count=0
   export async function save(){
    await store(noctua.pluginId)
    const {text}=await import("./lib/read.js")
    return [++count,text(readFileSync(noctua.dataDir+"/state"))]
   }
   export function read(name){return readFileSync(name,"utf8")}
   export function dynamic(){return Function("return 1")()}
   export function escape(){return import("../outside.js")}
   export async function error(){throw Error("fixture failure")}
   export async function alive(){setInterval(()=>{},100);await new Promise(r=>setTimeout(r,1));return true}
  `)
		write(t, dir, "lib/write.ts", `import {writeFile} from "node:fs/promises";export async function store(s:string){await writeFile("state",s)}`)
		write(t, dir, "lib/read.js", `import {Buffer} from "node:buffer"; export function text(b){return Buffer.from(b).toString()}`)
		p, err := m.InstallFromDir(dir, "")
		check(t, err)
		if !slices.Contains(p.Methods, "save") || p.SupportsAuth || !p.Enabled {
			t.Fatal(p)
		}
	}
	var wg sync.WaitGroup
	for range 6 {
		for _, id := range []string{"one", "two"} {
			wg.Go(func() {
				v, err := m.Call(t.Context(), id, "save")
				if err != nil || string(v.Result) != `[1,"`+id+`"]` {
					t.Errorf("%s: %s %v", id, v.Result, err)
				}
			})
		}
	}
	wg.Wait()
	for _, name := range []string{"../state.json", "/data/../../two/data/state", "/etc/passwd"} {
		if _, err := m.Call(t.Context(), "one", "read", name); err == nil {
			t.Fatal("escaped", name)
		}
	}
	for _, name := range []string{"dynamic", "escape", "missing"} {
		if _, err := m.Call(t.Context(), "one", name); err == nil {
			t.Fatal(name)
		}
	}
	if _, err := m.Call(t.Context(), "one", "error"); err == nil || !strings.Contains(err.Error(), "fixture failure") {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	_, err := m.Call(ctx, "one", "alive")
	check(t, err)
}

func TestInterruptAndMemory(t *testing.T) {
	m := manager(t, Options{Timeout: 2 * time.Second, MemoryLimit: 4 << 20})
	install(t, m, "limits", `
 export function spin(){while(true){}}
 export function pending(){return new Promise(()=>{})}
 export async function later(){await Promise.resolve(1);for(;;){}}
 export function oom(){const keep=[];for(;;)keep.push(new Uint8Array(256*1024))}
 export function ok(){return 7}
 `)
	for _, method := range []string{"spin", "later", "pending"} {
		ctx, cancel := context.WithTimeout(t.Context(), 80*time.Millisecond)
		_, err := m.Call(ctx, "limits", method)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(method, err)
		}
	}
	if _, err := m.Call(t.Context(), "limits", "oom"); !errors.Is(err, moejs.ErrMemoryLimit) {
		t.Fatalf("want memory interrupt, got %v", err)
	}
	v, err := m.Call(t.Context(), "limits", "ok")
	check(t, err)
	if string(v.Result) != "7" {
		t.Fatal(v)
	}
}

func TestPackageBoundaries(t *testing.T) {
	m := manager(t, Options{})
	dir := fixture(t, "demo", "export function hello(){}")
	write(t, dir, "extra.txt", "original")
	hash, err := DirectorySHA256(dir)
	check(t, err)
	write(t, dir, "extra.txt", "changed")
	if _, err = m.InstallFromDir(dir, hash); err == nil {
		t.Fatal("package tampering accepted")
	}
	manifest := filepath.Join(dir, "plugin.json")
	raw, err := os.ReadFile(manifest)
	check(t, err)
	// Plugins must never ship UI or request ui:webview.
	for _, bad := range []string{
		strings.Replace(string(raw), `"entrypoint":"main.mjs"`, `"entrypoint":"main.mjs","ui":"ui/index.html"`, 1),
		strings.Replace(string(raw), `"secrets"`, `"ui:webview"`, 1),
	} {
		write(t, dir, "plugin.json", bad)
		if _, e := reader.LoadPluginManifest(manifest); e == nil {
			t.Fatal("UI field or permission accepted:", bad)
		}
	}
	write(t, dir, "plugin.json", string(raw))
	if err = os.Symlink(manifest, filepath.Join(dir, "link")); err == nil {
		if _, e := m.InstallFromDir(dir, ""); e == nil {
			t.Fatal("symlink accepted")
		}
	}
	if _, e := m.InstallFromDir(fixture(t, "bad", `import "../escape.js"`), ""); e == nil {
		t.Fatal("escaped import")
	}
	if len(m.List()) != 0 {
		t.Fatal(m.List())
	}
}

func TestZipLifecycle(t *testing.T) {
	m := manager(t, Options{})
	dir := fixture(t, "test", `export function go(){return true}`)
	for _, extra := range []string{"../escape", "ui/../../outside", "/absolute", "asset"} {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		check(t, z.AddFS(os.DirFS(dir)))
		_, err := z.Create(extra)
		check(t, err)
		check(t, z.Close())
		file := filepath.Join(t.TempDir(), "test.zip")
		check(t, os.WriteFile(file, buf.Bytes(), 0600))
		_, err = m.Install(t.Context(), InstallRequest{Path: file, SHA256: fmt.Sprintf("%x", sha256.Sum256(buf.Bytes()))})
		if extra != "asset" {
			if err == nil {
				t.Fatal(extra)
			}
			continue
		}
		check(t, err)
	}
	_, err := m.SetEnabled("test", false)
	check(t, err)
	other, err := NewManager(filepath.Dir(m.dir), Options{})
	check(t, err)
	defer other.Close()
	if _, err = other.Call(t.Context(), "test", "go"); !errors.Is(err, fs.ErrPermission) {
		t.Fatal(err)
	}
	_, err = other.SetEnabled("test", true)
	check(t, err)
	_, err = other.Call(t.Context(), "test", "go")
	check(t, err)
	check(t, other.Uninstall("test"))
	if len(other.List()) != 0 {
		t.Fatal(other.List())
	}
}

func TestRedirectAndSSRF(t *testing.T) {
	final := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/first" {
			http.Redirect(w, r, "/last", 302)
			return
		}
		for _, k := range []string{"Cookie", "Authorization", "remix-userid", "remix-userkey", "X-Api-Key", "Referer"} {
			if r.Header.Get(k) != "" {
				t.Errorf("leaked %s", k)
			}
		}
		w.Write([]byte("ok"))
	}))
	defer final.Close()
	start := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") == "" || r.Header.Get("Authorization") == "" || r.Header.Get("remix-userkey") == "" {
			t.Error("same-origin credentials lost")
		}
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/next", 302)
			return
		}
		http.Redirect(w, r, final.URL+"/first", 302)
	}))
	defer start.Close()
	const body = `export async function get(url){return (await fetch(url,{headers:{Cookie:"fixture",Authorization:"fixture","remix-userid":"fixture","remix-userkey":"FAKE-KEY","X-Api-Key":"fixture"}})).text()}`
	m := manager(t, Options{AllowLoopbackForTests: true})
	install(t, m, "test", body)
	v, err := m.Call(t.Context(), "test", "get", start.URL)
	check(t, err)
	if string(v.Result) != `"ok"` {
		t.Fatal(v)
	}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("private target reached proxy") }))
	defer proxy.Close()
	for _, p := range []string{"", proxy.URL} {
		denied := manager(t, Options{Proxy: p})
		install(t, denied, "test", body)
		for _, url := range []string{start.URL, "http://169.254.169.254", "http://[::1]", "http://[::ffff:127.0.0.1]", "http://192.168.1.1", "http://100.100.100.200"} {
			if _, err := denied.Call(t.Context(), "test", "get", url); err == nil {
				t.Fatal("accepted", url)
			}
		}
	}
}

func TestSourceAndTransfers(t *testing.T) {
	m := manager(t, Options{})
	p := install(t, m, "test", `
 import {writeFile,readFile} from "node:fs/promises"
 export const search=async()=>({needsAuth:true,message:"Sign in"})
 export function getTOC(){return [{href:"chapter"}]}
 export function getChapter(href){return href}
 export async function download(ref,dest){
  await writeFile(dest,ref)
  if(ref==="fail")throw Error("fail")
  return {path:ref==="escape"?"/data/state":dest,format:"txt"}
 }
 export async function deliver(file,meta){return [file,await readFile(file,"utf8"),meta]}
 `)
	src, err := m.Provider(p.Manifest.ID)
	check(t, err)
	if src.Kind() != model.SourceKindPlugin {
		t.Fatal(src)
	}
	var auth *ErrAuthRequired
	if _, err = src.Search(t.Context(), "query", 1); !errors.As(err, &auth) || auth.PluginID != "test" {
		t.Fatal(err)
	}
	chapters, err := src.GetTOC(t.Context(), "toc")
	check(t, err)
	if v, err := src.GetContent(t.Context(), chapters[0].Href); err != nil || v != "chapter" {
		t.Fatal(v, err)
	}
	for _, ref := range []string{"fail", "escape", ""} {
		if _, err = m.Acquire(t.Context(), "test", ref); err == nil {
			t.Fatal("accepted", ref)
		}
	}
	file, err := m.Acquire(t.Context(), "test", "text")
	check(t, err)
	defer os.Remove(file)
	result, err := m.Deliver(t.Context(), "test", file, "meta")
	check(t, err)
	var v []string
	check(t, json.Unmarshal(result.Result, &v))
	if len(v) != 3 || !strings.HasPrefix(v[0], "/data/.inbox/") || v[1] != "text" || v[2] != "meta" {
		t.Fatal(v)
	}
	for _, name := range []string{".inbox", ".downloads"} {
		files, err := os.ReadDir(filepath.Join(m.dir, "test", "data", name))
		if err != nil || len(files) != 0 {
			t.Fatal(files, err)
		}
	}
}

func TestPermissionBoundary(t *testing.T) {
	m := manager(t, Options{AllowLoopbackForTests: true})
	dir := fixture(t, "restricted", `
  export async function read(){return (await import("node:fs")).readFileSync("/data/state")}
  export async function get(url){return (await fetch(url)).status}
  export function noop(){}
 `)
	file := filepath.Join(dir, "plugin.json")
	raw, err := os.ReadFile(file)
	check(t, err)
	write(t, dir, "plugin.json", strings.Replace(string(raw), `"storage:sandbox","network:http"`, `"network:https"`, 1))
	_, err = m.InstallFromDir(dir, "")
	check(t, err)
	write(t, m.dir, "restricted/data/state", "fixture")
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("HTTP request escaped permission check") }))
	defer server.Close()
	if _, err = m.Call(t.Context(), "restricted", "read"); err == nil {
		t.Fatal("read without storage grant")
	}
	if _, err = m.Call(t.Context(), "restricted", "get", server.URL); err == nil {
		t.Fatal("HTTP without grant")
	}
	result, err := m.Call(t.Context(), "restricted", "noop")
	check(t, err)
	if string(result.Result) != "null" {
		t.Fatal("missing null result")
	}
}

func TestDirectoryLinksCannotEscape(t *testing.T) {
	m := manager(t, Options{})
	install(t, m, "first", `import {readFile} from "node:fs/promises";export function read(){return readFile("link","utf8")}`)
	install(t, m, "second", `export function test(){}`)
	write(t, m.dir, "second/data/other", "fixture")
	link := filepath.Join(m.dir, "first", "data", "link")
	if err := os.Symlink(filepath.Join("..", "..", "second", "data", "other"), link); err != nil {
		t.Skip("symlinks unavailable")
	}
	if _, err := m.Call(t.Context(), "first", "read"); err == nil {
		t.Fatal("data link escaped root")
	}
}

func TestRedirectLimits(t *testing.T) {
	from := httptest.NewRequest("GET", "https://catalog.example/item", nil)
	req := httptest.NewRequest("GET", "http://catalog.example/item", nil)
	if err := checkRedirect(req, []*http.Request{from}); err == nil {
		t.Fatal("HTTPS downgrade allowed")
	}
	chain := slices.Repeat([]*http.Request{from}, 10)
	check(t, checkRedirect(from, chain))
	if err := checkRedirect(from, append(chain, from)); err == nil {
		t.Fatal("eleventh redirect allowed")
	}
}

func TestShowOnHomePersistence(t *testing.T) {
	m := manager(t, Options{})
	p := install(t, m, "homeflag", `export function categories(){return []}`)
	if !p.ShowOnHome {
		t.Fatal("newly installed plugin should default ShowOnHome to true")
	}
	updated, err := m.SetShowOnHome("homeflag", false)
	check(t, err)
	if updated.ShowOnHome || !updated.Enabled {
		t.Fatalf("unexpected state after SetShowOnHome(false): %+v", updated)
	}
	// Toggling Enabled preserves ShowOnHome.
	updated, err = m.SetEnabled("homeflag", false)
	check(t, err)
	if updated.ShowOnHome || updated.Enabled {
		t.Fatalf("SetEnabled overwrote ShowOnHome: %+v", updated)
	}
	updated, err = m.SetEnabled("homeflag", true)
	check(t, err)
	if updated.ShowOnHome || !updated.Enabled {
		t.Fatalf("SetEnabled(true) overwrote ShowOnHome: %+v", updated)
	}

	// Reload from disk and confirm persistence.
	reloaded, err := NewManager(filepath.Dir(m.dir), Options{})
	check(t, err)
	defer reloaded.Close()
	got, err := reloaded.Get("homeflag")
	check(t, err)
	if got.ShowOnHome {
		t.Fatalf("ShowOnHome=false did not survive reload: %+v", got)
	}

	// Simulate legacy state.json without show_on_home key -> defaults to true.
	statePath := filepath.Join(m.dir, "homeflag", "state.json")
	raw, err := os.ReadFile(statePath)
	check(t, err)
	var st map[string]any
	check(t, json.Unmarshal(raw, &st))
	delete(st, "show_on_home")
	legacyBytes, err := json.Marshal(st)
	check(t, err)
	check(t, os.WriteFile(statePath, legacyBytes, 0600))

	legacyMgr, err := NewManager(filepath.Dir(m.dir), Options{})
	check(t, err)
	defer legacyMgr.Close()
	got, err = legacyMgr.Get("homeflag")
	check(t, err)
	if !got.ShowOnHome {
		t.Fatalf("legacy state.json without show_on_home should default to true: %+v", got)
	}
}

func TestChartProviderNativeAndFallback(t *testing.T) {
	m := manager(t, Options{})

	// 1. Native charts() + chart(chartId, category, page)
	install(t, m, "native", `
		export function charts(){ return [{id:"hot",name:"热门",description:"Top picks"}] }
		export function chart(chartId, category, page){
			return [{book_url:"n:1", title:chartId + ":" + category + ":" + page}]
		}
	`)
	prov, err := m.Provider("native")
	check(t, err)
	cp, ok := prov.(source.ChartProvider)
	if !ok {
		t.Fatal("plugin provider must implement source.ChartProvider")
	}
	charts, err := cp.Charts(t.Context())
	check(t, err)
	if len(charts) != 1 || charts[0].ID != "hot" || charts[0].Name != "热门" {
		t.Fatalf("unexpected native charts: %+v", charts)
	}
	books, err := cp.Chart(t.Context(), "hot", "科幻", 2)
	check(t, err)
	if len(books) != 1 || books[0].Title != "hot:科幻:2" || books[0].SourceID != "native" {
		t.Fatalf("unexpected native chart books: %+v", books)
	}

	// 2. Legacy plugin without charts()/chart(): synthesizes charts from categories(kind=="chart")
	// and falls back to discover().
	install(t, m, "legacy", `
		export function categories(){
			return [
				{name:"热门", url:"popular", kind:"chart"},
				{name:"科幻", url:"q:科幻", channel:"publish", standard:"科幻", kind:"category"}
			]
		}
		export function discover(cat, page){
			return [{book_url:"l:1", title:"discover:" + cat + ":" + page}]
		}
	`)
	legacyProv, err := m.Provider("legacy")
	check(t, err)
	legacyCP := legacyProv.(source.ChartProvider)
	charts, err = legacyCP.Charts(t.Context())
	check(t, err)
	if len(charts) != 1 || charts[0].ID != "popular" || charts[0].Name != "热门" {
		t.Fatalf("unexpected synthesized charts: %+v", charts)
	}
	books, err = legacyCP.Chart(t.Context(), "popular", "", 1)
	check(t, err)
	if len(books) != 1 || books[0].Title != "discover:popular:1" {
		t.Fatalf("unexpected fallback chart(no cat): %+v", books)
	}
	books, err = legacyCP.Chart(t.Context(), "popular", "科幻", 3)
	check(t, err)
	if len(books) != 1 || books[0].Title != "discover:q:科幻:3" {
		t.Fatalf("unexpected fallback chart(with cat): %+v", books)
	}

	// 3. Minimal plugin without charts() or categories() returns empty charts, no error.
	install(t, m, "minimal", `export function discover(){ return [] }`)
	minProv, err := m.Provider("minimal")
	check(t, err)
	charts, err = minProv.(source.ChartProvider).Charts(t.Context())
	check(t, err)
	if len(charts) != 0 {
		t.Fatalf("expected empty charts, got %+v", charts)
	}
}

func TestSecretVaultIsolationAndAuthFlows(t *testing.T) {
	m := manager(t, Options{AllowLoopbackForTests: true})

	// 1. Plugin without "secrets" permission cannot access noctua.secrets.
	noSecDir := t.TempDir()
	const noSecBody = `export function hasSecrets(){ return typeof noctua.secrets !== "undefined" }`
	write(t, noSecDir, "main.mjs", noSecBody)
	write(t, noSecDir, "plugin.json", fmt.Sprintf(`{"id":"nosec","name":"NoSec","version":"1.0.0","description":"No secrets","entrypoint":"main.mjs","capabilities":["content_source"],"sha256":"%x"}`, sha256.Sum256([]byte(noSecBody))))
	_, err := m.InstallFromDir(noSecDir, "")
	check(t, err)
	res, err := m.Call(t.Context(), "nosec", "hasSecrets")
	check(t, err)
	if string(res.Result) != "false" {
		t.Fatalf("plugin without secrets permission must not see noctua.secrets: %s", res.Result)
	}

	// 2. Headless declarative form + QR poll + encrypted secret vault isolation + logout wipe.
	p1 := install(t, m, "vault.one", `
		import { readFileSync } from "node:fs"
		export function authStatus() {
			const tok = noctua.secrets.get("token")
			return { logged_in: Boolean(tok), account: tok ? "user@example.com" : "" }
		}
		export function authStep(stepId, input) {
			if (!stepId) {
				return {
					kind: "form",
					step_id: "creds",
					title: "Sign in",
					submit_label: "Login",
					fields: [
						{ name: "email", label: "Email", kind: "text", required: true },
						{ name: "pass", label: "Password", kind: "password", required: true },
					],
				}
			}
			if (stepId === "qr_start") {
				return { kind: "qr", step_id: "qr_wait", qr_data: "https://login.example/qr/1", poll_token: "tok-1", poll_interval_ms: 1000 }
			}
			if (input.pass !== "fixture-secret") {
				return { kind: "form", step_id: "creds", message: "bad pass", field_errors: { pass: "invalid" } }
			}
			noctua.secrets.set("token", "FAKE-TOKEN-ONE")
			return { kind: "done", status: authStatus() }
		}
		export function authPoll(tok) {
			if (tok === "tok-1") {
				noctua.secrets.set("token", "FAKE-QR-TOKEN")
				return { kind: "done", status: authStatus() }
			}
			return { kind: "qr", poll_token: tok, qr_data: "https://login.example/qr/1" }
		}
		export function readToken() { return noctua.secrets.get("token") }
		export function tryReadEnc() { return readFileSync("/data/../.secrets.enc", "utf8") }
	`)
	if !p1.SupportsAuth {
		t.Fatalf("expected SupportsAuth=true, got %+v", p1)
	}
	install(t, m, "vault.two", `export function readToken() { return noctua.secrets.get("token") }`)

	st, err := m.AuthStatus(t.Context(), "vault.one")
	check(t, err)
	if st.LoggedIn {
		t.Fatalf("expected signed out initially: %+v", st)
	}
	step, err := m.AuthStep(t.Context(), "vault.one", "", nil)
	check(t, err)
	if step.Kind != "form" || len(step.Fields) != 2 {
		t.Fatalf("unexpected initial form step: %+v", step)
	}
	badStep, err := m.AuthStep(t.Context(), "vault.one", "creds", map[string]any{"email": "user@example.com", "pass": "wrong"})
	check(t, err)
	if badStep.Kind != "form" || badStep.FieldErrors["pass"] != "invalid" {
		t.Fatalf("expected validation error: %+v", badStep)
	}
	doneStep, err := m.AuthStep(t.Context(), "vault.one", "creds", map[string]any{"email": "user@example.com", "pass": "fixture-secret"})
	check(t, err)
	if doneStep.Kind != "done" || doneStep.Status == nil || !doneStep.Status.LoggedIn || doneStep.Status.Account != "user@example.com" {
		t.Fatalf("expected done auth step: %+v", doneStep)
	}

	// Verify encrypted at rest (ciphertext does not contain plaintext token) and isolated across plugins.
	encBytes, err := os.ReadFile(filepath.Join(m.dir, "vault.one", secretFileName))
	check(t, err)
	if bytes.Contains(encBytes, []byte("FAKE-TOKEN-ONE")) {
		t.Fatal("secret file must be encrypted, found plaintext token")
	}
	if _, err := m.Call(t.Context(), "vault.one", "tryReadEnc"); err == nil {
		t.Fatal("plugin must not read .secrets.enc via node:fs")
	}
	otherTok, err := m.Call(t.Context(), "vault.two", "readToken")
	check(t, err)
	if string(otherTok.Result) != "null" {
		t.Fatalf("plugin two leaked plugin one's secret: %s", otherTok.Result)
	}

	// QR poll flow
	qrStep, err := m.AuthStep(t.Context(), "vault.one", "qr_start", nil)
	check(t, err)
	if qrStep.Kind != "qr" || qrStep.PollToken != "tok-1" {
		t.Fatalf("unexpected qr step: %+v", qrStep)
	}
	qrDone, err := m.AuthPoll(t.Context(), "vault.one", qrStep.PollToken)
	check(t, err)
	if qrDone.Kind != "done" || qrDone.Status == nil || !qrDone.Status.LoggedIn {
		t.Fatalf("unexpected qr poll done: %+v", qrDone)
	}

	// Logout unconditionally wipes host secrets even without a logout() export.
	outSt, err := m.AuthLogout(t.Context(), "vault.one")
	check(t, err)
	if outSt.LoggedIn {
		t.Fatalf("expected logged out: %+v", outSt)
	}
	afterTok, err := m.Call(t.Context(), "vault.one", "readToken")
	check(t, err)
	if string(afterTok.Result) != "null" {
		t.Fatalf("secrets must be cleared on logout, got %s", afterTok.Result)
	}

	// 3. RFC 8252 System-Browser Loopback PKCE OAuth flow.
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectURI := r.URL.Query().Get("redirect_uri")
		state := r.URL.Query().Get("state")
		if r.URL.Query().Get("code_challenge_method") != "S256" || r.URL.Query().Get("code_challenge") == "" {
			http.Error(w, "missing PKCE", 400)
			return
		}
		http.Redirect(w, r, redirectURI+"?code=FAKE-CODE&state="+state, http.StatusFound)
	}))
	defer authSrv.Close()

	oauthDir := t.TempDir()
	oauthBody := fmt.Sprintf(`
		export function authStatus() { return { logged_in: Boolean(noctua.secrets.get("oauth_token")), account: "oauth-user" } }
		export function authStep(stepId, input) {
			if (!stepId) {
				return { kind: "oauth", auth_url: %q, scopes: ["read"], pkce: true, callback_path: "/cb" }
			}
			if (stepId === "oauth_callback" && input.code === "FAKE-CODE" && input.code_verifier) {
				noctua.secrets.set("oauth_token", "FAKE-OAUTH-TOK")
				return { kind: "done", status: authStatus() }
			}
			return { kind: "error", message: "bad callback" }
		}
	`, authSrv.URL+"/authorize")
	write(t, oauthDir, "main.mjs", oauthBody)
	write(t, oauthDir, "plugin.json", fmt.Sprintf(`{"id":"oauth.demo","name":"OAuthDemo","version":"1.0.0","description":"OAuth","entrypoint":"main.mjs","capabilities":["content_source"],"permissions":["secrets","auth:oauth"],"sha256":"%x"}`, sha256.Sum256([]byte(oauthBody))))
	_, err = m.InstallFromDir(oauthDir, "")
	check(t, err)

	oauthInit, err := m.AuthStep(t.Context(), "oauth.demo", "", nil)
	check(t, err)
	if oauthInit.Kind != "oauth" || !oauthInit.PKCE {
		t.Fatalf("unexpected oauth init step: %+v", oauthInit)
	}
	oauthDone, err := m.StartOAuthPKCE(t.Context(), "oauth.demo", oauthInit, func(targetURL string) error {
		go func() {
			resp, e := http.Get(targetURL)
			if e == nil {
				resp.Body.Close()
			}
		}()
		return nil
	})
	check(t, err)
	if oauthDone.Kind != "done" || oauthDone.Status == nil || !oauthDone.Status.LoggedIn {
		t.Fatalf("expected OAuth PKCE completion, got %+v", oauthDone)
	}
}
