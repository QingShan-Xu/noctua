package server_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/heartleo/zlib/core/assist"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/plugin"
	"github.com/heartleo/zlib/core/server"
)

func TestPluginAPI(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "demo")
	check(t, os.MkdirAll(dir, 0700))
	const body = `
 import {writeFile,readFile} from "node:fs/promises"
 const auth={needsAuth:true,message:"Connect"}
 export async function echo(v){return v}
 export function authStatus(){
   const tok = noctua.secrets.get("tok")
   return {logged_in: Boolean(tok), account: tok ? "user@example.com" : ""}
 }
 export function authStep(stepId, input){
   if(!stepId){
     return {kind:"form", step_id:"creds", submit_label:"Sign In", fields:[{name:"token", label:"Token", kind:"password", required:true}]}
   }
   if(stepId === "qr"){
     return {kind:"qr", qr_data:"https://login.example/qr", poll_token:"p1", poll_interval_ms:1000}
   }
   if(!input || input.token !== "FAKE-TOK"){
     return {kind:"form", step_id:"creds", message:"bad token"}
   }
   noctua.secrets.set("tok", input.token)
   return {kind:"done", status: authStatus()}
 }
 export function authPoll(tok){
   if(tok === "p1"){
     noctua.secrets.set("tok", "FAKE-QR")
     return {kind:"done", status: authStatus()}
   }
   return {kind:"qr", poll_token:tok}
 }
 export function search(q,page){return q==="locked"?auth:[{title:q+page,book_url:"ref"}]}
 export function discover(c,page){return search(c,page)}
 export function getDetail(ref){return {book_url:ref,title:"Fixture"}}
 export async function download(ref,path){
   if(ref==="locked")return auth
   if(ref==="limited")return {error:"Unavailable"}
   await writeFile(path,"Chapter 1\nBroken lantern.")
   return {path,format:"txt"}
 }
 export async function deliver(file,meta){return {content:await readFile(file,"utf8"),meta}}
 `
	manifest := fmt.Sprintf(`{"id":"demo","name":"Demo","version":"1.0.0","description":"Test","entrypoint":"main.js","capabilities":["content_source","deliver_book"],"permissions":["storage:sandbox","secrets"],"sha256":"%x"}`, sha256.Sum256([]byte(body)))
	for name, data := range map[string]string{"main.js": body, "plugin.json": manifest} {
		check(t, os.WriteFile(filepath.Join(dir, name), []byte(data), 0600))
	}
	hash, err := plugin.DirectorySHA256(dir)
	check(t, err)
	registry := fmt.Sprintf(`[{"id":"demo","name":"Demo","version":"1.0.0","package_url":"demo","sha256":%q}]`, hash)
	check(t, os.WriteFile(filepath.Join(root, "registry.json"), []byte(registry), 0600))
	f := setup(t, server.ServerConfig{Token: "fixture", ImportDir: root}, assist.ChatClient{})
	const base = api + "plugins"
	const id = base + "/demo"
	request := func(method, path, body string, status int) []byte {
		t.Helper()
		return f.request(t, method, path, body, "application/json", status, "Authorization", "Bearer fixture")
	}
	f.request(t, "GET", base, "", "", 401)
	request("GET", base+"/registry?source=../registry.json", "", 403)
	if v := parse[[]model.PluginRegistryEntry](t, request("GET", base+"/registry?source=registry.json", "", 200)); len(v) != 1 || v[0].SHA256 != hash {
		t.Fatal(v)
	}
	request("POST", base+"/install", `{"path":"../demo"}`, 403)
	req := fmt.Sprintf(`{"path":"demo","sha256":%q}`, hash)
	info := parse[model.InstalledPlugin](t, request("POST", base+"/install", req, 201))
	if !info.SupportsAuth || len(info.Methods) != 9 || !info.Enabled {
		t.Fatal(info)
	}
	request("POST", base+"/install", req, 409)
	if len(parse[[]model.InstalledPlugin](t, request("GET", base, "", 200))) != 1 {
		t.Fatal("missing plugin")
	}
	if _, ok := f.app.Sources.Provider("demo"); !ok {
		t.Fatal("missing provider")
	}
	// Legacy /ui/ routes no longer exist.
	request("GET", id+"/ui/", "", 404)

	// Zero-UI declarative auth endpoints: status -> step (form) -> submit -> poll -> logout.
	st := parse[model.PluginAuthStatus](t, request("GET", id+"/auth/status", "", 200))
	if st.LoggedIn {
		t.Fatalf("expected signed out: %+v", st)
	}
	step := parse[model.PluginAuthStep](t, request("POST", id+"/auth/step", `{}`, 200))
	if step.Kind != "form" || len(step.Fields) != 1 {
		t.Fatalf("unexpected step: %+v", step)
	}
	done := parse[model.PluginAuthStep](t, request("POST", id+"/auth/step", `{"step_id":"creds","input":{"token":"FAKE-TOK"}}`, 200))
	if done.Kind != "done" || done.Status == nil || !done.Status.LoggedIn {
		t.Fatalf("unexpected done: %+v", done)
	}
	st = parse[model.PluginAuthStatus](t, request("GET", id+"/auth/status", "", 200))
	if !st.LoggedIn || st.Account != "user@example.com" {
		t.Fatalf("expected signed in status: %+v", st)
	}
	qrDone := parse[model.PluginAuthStep](t, request("POST", id+"/auth/poll", `{"poll_token":"p1"}`, 200))
	if qrDone.Kind != "done" || qrDone.Status == nil || !qrDone.Status.LoggedIn {
		t.Fatalf("unexpected poll done: %+v", qrDone)
	}
	outSt := parse[model.PluginAuthStatus](t, request("POST", id+"/auth/logout", `{}`, 200))
	if outSt.LoggedIn {
		t.Fatalf("expected logged out: %+v", outSt)
	}
	st = parse[model.PluginAuthStatus](t, request("GET", id+"/auth/status", "", 200))
	if st.LoggedIn {
		t.Fatalf("expected signed out after logout: %+v", st)
	}

	data := request("POST", id+"/call/echo", `{"args":[{"key":"value"}]}`, 200)
	if v := parse[model.PluginCallResult](t, data); string(v.Result) != `{"key":"value"}` || v.NeedsAuth {
		t.Fatal(v)
	}
	for _, op := range []struct{ url, body string }{{"/search?q=locked", ""}, {"/acquire", `{"ref":"locked"}`}} {
		method := "GET"
		if op.body != "" {
			method = "POST"
		}
		v := parse[map[string]any](t, request(method, id+op.url, op.body, 401))
		if v["needs_auth"] != true || v["plugin_id"] != "demo" || v["message"] != "Connect" {
			t.Fatal(v)
		}
	}
	request("POST", id+"/acquire", `{"ref":"limited"}`, 422)
	if v := parse[model.PluginCallResult](t, request("POST", id+"/call/search", `{"args":["locked"]}`, 200)); !v.NeedsAuth || v.Message != "Connect" {
		t.Fatal(v)
	}
	for query, want := range map[string]string{"/search?q=book&page=2": "book2", "/discover?category=recent": "recent1"} {
		hits := parse[[]model.SourceBook](t, request("GET", id+query, "", 200))
		if len(hits) != 1 || hits[0].Title != want || hits[0].SourceID != "demo" {
			t.Fatal(hits)
		}
	}
	detail := parse[model.SourceBook](t, request("GET", id+"/detail?ref=ref", "", 200))
	if detail.BookURL != "ref" {
		t.Fatal(detail)
	}
	events, stop := f.app.SubscribeEvents()
	defer stop()
	b := parse[model.Book](t, request("POST", id+"/acquire", `{"ref":"ref"}`, 200))
	if len(b.Files) == 0 || b.Files[0].LocalPath != "" {
		t.Fatal("bad book")
	}
	select {
	case ev := <-events:
		if ev.Type != "book:imported" || ev.BookID != b.ID {
			t.Fatal(ev)
		}
	default:
		t.Fatal("missing import event")
	}
	hits, err := f.app.Store.SearchPassages("lantern", b.ID, 10)
	check(t, err)
	if len(hits) != 1 {
		t.Fatal(hits)
	}
	data = request("POST", id+"/deliver", fmt.Sprintf(`{"book_id":%q}`, b.ID), 200)
	if bytes.Contains(data, []byte("local_path")) || !bytes.Contains(data, []byte("Broken lantern")) {
		t.Fatal("unexpected delivery")
	}
	request("PATCH", id, `{}`, 400)
	request("PATCH", id, `{"enabled":false}`, 200)
	if _, ok := f.app.Sources.Provider("demo"); ok {
		t.Fatal("disabled provider")
	}
	request("POST", id+"/call/echo", "{}", 403)
	request("GET", id+"/auth/status", "", 403)
	request("PATCH", id, `{"enabled":true}`, 200)
	request("DELETE", id, "", 204)
	if _, ok := f.app.Sources.Provider("demo"); ok {
		t.Fatal("uninstalled provider")
	}
}

func TestPluginOpaqueOriginRejected(t *testing.T) {
	f := setup(t, server.ServerConfig{}, assist.ChatClient{})
	f.request(t, http.MethodPost, api+"plugins/demo/call/test", "{}", "application/json", 403, "Origin", "null")
}
