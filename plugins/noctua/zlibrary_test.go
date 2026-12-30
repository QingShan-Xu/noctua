package noctuaplugins_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/heartleo/zlib/core/plugin"
	"github.com/heartleo/zlib/core/reader"
	"github.com/heartleo/zlib/core/source"
	noctuaplugins "github.com/heartleo/zlib/plugins/noctua"
)

func TestZLibraryManifestAndEmbeddedBundle(t *testing.T) {
	manifest, err := reader.LoadPluginManifest("zlibrary/plugin.json")
	if err != nil {
		t.Fatalf("LoadPluginManifest: %v", err)
	}
	if manifest.ID != "noctua.zlibrary" {
		t.Fatalf("unexpected plugin ID %q", manifest.ID)
	}
	for _, name := range []string{"zlibrary/plugin.json", "zlibrary/main.js"} {
		if b, err := noctuaplugins.ZLibrary.ReadFile(name); err != nil || len(b) == 0 {
			t.Fatalf("embedded %s missing: %v", name, err)
		}
	}

	m, err := plugin.NewManager(t.TempDir(), plugin.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	info, err := m.InstallFromDir("zlibrary", "")
	if err != nil {
		t.Fatalf("InstallFromDir: %v", err)
	}
	if !info.Enabled || !info.ShowOnHome || info.Manifest.ID != "noctua.zlibrary" {
		t.Fatalf("unexpected installed info: %+v", info)
	}

	// Status before sign-in
	res, err := m.Call(t.Context(), "noctua.zlibrary", "status")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	var st struct {
		LoggedIn bool   `json:"loggedIn"`
		Domain   string `json:"domain"`
	}
	if err := json.Unmarshal(res.Result, &st); err != nil || st.LoggedIn || st.Domain == "" {
		t.Fatalf("unexpected initial status %s (%v)", res.Result, err)
	}

	// Categories and Charts work offline
	prov, err := m.Provider("noctua.zlibrary")
	if err != nil {
		t.Fatal(err)
	}
	cats, err := prov.Categories(t.Context())
	if err != nil || len(cats) < 2 {
		t.Fatalf("categories: %v (%v)", cats, err)
	}
	hasPublish, hasWebnovel := false, false
	for _, c := range cats {
		if c.Channel == "publish" && c.Standard == "科幻" {
			hasPublish = true
		}
		if c.Channel == "webnovel" && c.Standard == "玄幻" {
			hasWebnovel = true
		}
	}
	if !hasPublish || !hasWebnovel {
		t.Fatalf("expected publish and webnovel standard categories, got %+v", cats)
	}

	cp, ok := prov.(source.ChartProvider)
	if !ok {
		t.Fatal("zlibrary provider must implement source.ChartProvider")
	}
	charts, err := cp.Charts(t.Context())
	if err != nil || len(charts) != 4 {
		t.Fatalf("expected 4 charts, got %+v (%v)", charts, err)
	}
	wantCharts := []string{"popular", "recommended", "newest", "rating"}
	for i, wantID := range wantCharts {
		if charts[i].ID != wantID {
			t.Fatalf("chart[%d] = %+v, want ID %q", i, charts[i], wantID)
		}
	}

	// Discover requires auth when signed out
	var authErr *plugin.ErrAuthRequired
	if _, err := prov.Discover(t.Context(), "recommended", 1); !errors.As(err, &authErr) {
		t.Fatalf("expected ErrAuthRequired, got %v", err)
	}
}

func TestZLibraryPluginEAPIFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/eapi/user/login":
			if err := r.ParseForm(); err != nil {
				http.Error(w, "bad form", 400)
				return
			}
			if r.Form.Get("email") != "user@example.com" || r.Form.Get("password") != "fixture" {
				w.WriteHeader(200)
				_, _ = w.Write([]byte(`{"success":0,"error":"bad credentials"}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":1,"user":{"id":42,"remix_userkey":"FAKE-KEY"}}`))
		case "/eapi/user/book/recommended", "/eapi/book/most-popular":
			if r.Header.Get("remix-userid") != "42" || r.Header.Get("remix-userkey") != "FAKE-KEY" {
				w.WriteHeader(401)
				_, _ = w.Write([]byte(`{"success":0,"error":"not authorized"}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":1,"books":[{"id":101,"hash":"abc123","title":"The Design of Books","author":"Fixture Author","isbn13":"978-0-306-40615-7","year":2024,"language":"English","extension":"epub","filesizeString":"1.8 MB","interestScore":4.9,"qualityScore":5.0,"cover":"/covers/101.jpg","description":"<p>An editorial book fixture.</p>"}]}`))
		case "/eapi/book/search":
			if r.Header.Get("source") != "android" || r.Header.Get("remix-userkey") != "FAKE-KEY" {
				w.WriteHeader(403)
				return
			}
			_ = r.ParseForm()
			msg := r.Form.Get("message")
			order := r.Form.Get("order")
			if msg == "科幻" && order == "year" {
				_, _ = w.Write([]byte(`{"success":1,"books":[{"id":301,"hash":"sci1","title":"New SciFi","author":"Writer A","isbn":"9787536692930","year":2025,"extension":"epub","interestScore":4.2}]}`))
				return
			}
			if msg == "科幻" && order == "popular" {
				_, _ = w.Write([]byte(`{"success":1,"books":[{"id":302,"hash":"sci2","title":"Low Rating","author":"Writer B","extension":"epub","interestScore":3.5},{"id":303,"hash":"sci3","title":"High Rating","author":"Writer C","extension":"epub","interestScore":4.9}]}`))
				return
			}
			if msg == "编程" && order == "bestmatch" {
				_, _ = w.Write([]byte(`{"success":1,"books":[{"id":304,"hash":"tech1","title":"Clean Systems","author":"Writer D","extension":"epub"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":1,"books":[{"id":202,"hash":"def456","title":"Fixture Search Hit","author":"Test Writer","isbn10":"0306406152","year":2023,"extension":"txt","filesize":2048}]}`))
		case "/eapi/book/101/abc123":
			_, _ = w.Write([]byte(`{"success":1,"book":{"id":101,"hash":"abc123","title":"The Design of Books","author":"Fixture Author","extension":"txt","description":"Detailed blurb."}}`))
		case "/eapi/book/101/abc123/file":
			_, _ = w.Write([]byte(`{"success":1,"file":{"downloadLink":"/dl/101.txt","extension":"txt"}}`))
		case "/dl/101.txt":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("Chapter 1\nFixture body text."))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Create a test copy with network:http enabled so httptest.NewServer loopback works.
	pkgDir := t.TempDir()
	mainBytes, err := os.ReadFile("zlibrary/main.js")
	if err != nil {
		t.Fatal(err)
	}
	manifestBytes, err := os.ReadFile("zlibrary/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	patchedManifest := strings.Replace(string(manifestBytes), `"network:https"`, `"network:http"`, 1)
	if err := os.WriteFile(filepath.Join(pkgDir, "main.js"), mainBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "plugin.json"), []byte(patchedManifest), 0600); err != nil {
		t.Fatal(err)
	}

	m, err := plugin.NewManager(t.TempDir(), plugin.Options{AllowLoopbackForTests: true})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	if _, err := m.InstallFromDir(pkgDir, ""); err != nil {
		t.Fatalf("install test plugin: %v", err)
	}

	// Login via RPC
	res, err := m.Call(t.Context(), "noctua.zlibrary", "login", "user@example.com", "fixture", srv.URL)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if !strings.Contains(string(res.Result), `"loggedIn":true`) || strings.Contains(string(res.Result), "FAKE-KEY") {
		t.Fatalf("unexpected login result (or leaked secret): %s", res.Result)
	}

	prov, err := m.Provider("noctua.zlibrary")
	if err != nil {
		t.Fatal(err)
	}

	// Discover recommended & popular
	rec, err := prov.Discover(t.Context(), "recommended", 1)
	if err != nil || len(rec) != 1 || rec[0].BookURL != "101:abc123" || rec[0].Title != "The Design of Books" || rec[0].ISBN != "978-0-306-40615-7" || !strings.HasPrefix(rec[0].CoverURL, srv.URL+"/covers/101.jpg") {
		t.Fatalf("discover recommended: %+v (%v)", rec, err)
	}
	pop, err := prov.Discover(t.Context(), "popular", 1)
	if err != nil || len(pop) != 1 {
		t.Fatalf("discover popular: %+v (%v)", pop, err)
	}

	// Chart with category filtering and sorting
	cp := prov.(source.ChartProvider)
	newestSciFi, err := cp.Chart(t.Context(), "newest", "科幻", 1)
	if err != nil || len(newestSciFi) != 1 || newestSciFi[0].Title != "New SciFi" || newestSciFi[0].ISBN != "9787536692930" {
		t.Fatalf("chart newest/科幻: %+v (%v)", newestSciFi, err)
	}
	ratingSciFi, err := cp.Chart(t.Context(), "rating", "科幻", 1)
	if err != nil || len(ratingSciFi) != 2 || ratingSciFi[0].Title != "High Rating" {
		t.Fatalf("chart rating/科幻 should sort highest rating first: %+v (%v)", ratingSciFi, err)
	}
	recTech, err := cp.Chart(t.Context(), "recommended", "技术", 1)
	if err != nil || len(recTech) != 1 || recTech[0].Title != "Clean Systems" {
		t.Fatalf("chart recommended/技术: %+v (%v)", recTech, err)
	}

	// Search
	hits, err := prov.Search(t.Context(), "fixture", 1)
	if err != nil || len(hits) != 1 || hits[0].BookURL != "202:def456" || hits[0].ISBN != "0306406152" {
		t.Fatalf("search: %+v (%v)", hits, err)
	}

	// Detail
	det, err := prov.GetDetail(t.Context(), "101:abc123")
	if err != nil || det.Description != "Detailed blurb." {
		t.Fatalf("detail: %+v (%v)", det, err)
	}

	// Acquire / download
	downloaded, err := m.Acquire(t.Context(), "noctua.zlibrary", "101:abc123")
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	defer os.Remove(downloaded)
	content, err := os.ReadFile(downloaded)
	if err != nil || !strings.Contains(string(content), "Fixture body text.") {
		t.Fatalf("downloaded content: %q (%v)", string(content), err)
	}

	// Logout clears session
	if _, err := m.AuthLogout(t.Context(), "noctua.zlibrary"); err != nil {
		t.Fatalf("AuthLogout: %v", err)
	}
	var authErr *plugin.ErrAuthRequired
	if _, err := prov.Discover(t.Context(), "recommended", 1); !errors.As(err, &authErr) {
		t.Fatalf("expected ErrAuthRequired after logout, got %v", err)
	}

	// Zero-UI declarative auth flow (authStep -> password tab -> done -> authStatus -> logout).
	initStep, err := m.AuthStep(t.Context(), "noctua.zlibrary", "", nil)
	if err != nil || initStep.Kind != "form" || len(initStep.Methods) != 2 {
		t.Fatalf("expected 2-method declarative form, got %+v (%v)", initStep, err)
	}
	doneStep, err := m.AuthStep(t.Context(), "noctua.zlibrary", "password", map[string]any{
		"domain":   srv.URL,
		"email":    "user@example.com",
		"password": "fixture",
	})
	if err != nil || doneStep.Kind != "done" || doneStep.Status == nil || !doneStep.Status.LoggedIn {
		t.Fatalf("expected declarative login done, got %+v (%v)", doneStep, err)
	}
	st, err := m.AuthStatus(t.Context(), "noctua.zlibrary")
	if err != nil || !st.LoggedIn || !strings.Contains(st.Account, "user@example.com") {
		t.Fatalf("unexpected AuthStatus after declarative login: %+v (%v)", st, err)
	}
	if _, err := m.AuthLogout(t.Context(), "noctua.zlibrary"); err != nil {
		t.Fatalf("AuthLogout: %v", err)
	}
}

func TestZLibraryHardeningMirrorProbeRetryHTMLAndQuota(t *testing.T) {
	// 1. Blocked/challenged mirror
	blockedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Server", "cloudflare")
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`<html><title>Just a moment...</title><body>cf-browser-verification</body></html>`))
	}))
	defer blockedSrv.Close()

	// 2. Separate-origin CDN server (must NEVER receive remix-userkey / Cookie credentials)
	var cdnAttempts int
	cdnSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("remix-userkey") != "" || r.Header.Get("Cookie") != "" {
			t.Errorf("CDN download leaked account credentials: key=%q cookie=%q", r.Header.Get("remix-userkey"), r.Header.Get("Cookie"))
			w.WriteHeader(400)
			return
		}
		switch r.URL.Path {
		case "/flaky.txt":
			cdnAttempts++
			if cdnAttempts == 1 {
				w.WriteHeader(503)
				_, _ = w.Write([]byte("gateway busy"))
				return
			}
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("Chapter 1\nRecovered after retry."))
		case "/fake-html.epub":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(200)
			_, _ = w.Write([]byte(`<!doctype html><html><title>Just a moment...</title><body>Challenge page</body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer cdnSrv.Close()

	// 3. Healthy fallback mirror supporting /eapi/info/domains, profile quota, saved, downloaded, and CDN links
	healthySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/eapi/info/domains":
			_, _ = w.Write([]byte(`{"success":1,"domains":[{"domain":"mirror.example"}]}`))
		case "/eapi/user/login":
			_, _ = w.Write([]byte(`{"success":1,"user":{"id":77,"remix_userkey":"FAKE-KEY-77"}}`))
		case "/eapi/user/profile":
			_, _ = w.Write([]byte(`{"success":1,"user":{"id":77,"email":"user@example.com","downloads_today":3,"downloads_limit":10,"isPremium":false}}`))
		case "/eapi/user/book/saved":
			_, _ = w.Write([]byte(`{"success":1,"books":[{"id":501,"hash":"sav1","title":"Saved Book","author":"Author S","extension":"epub"}]}`))
		case "/eapi/user/book/downloaded":
			_, _ = w.Write([]byte(`{"success":1,"books":[{"id":502,"hash":"his1","title":"History Book","author":"Author H","extension":"pdf"}]}`))
		case "/eapi/book/601/ok1/file":
			_, _ = w.Write([]byte(`{"success":1,"file":{"downloadLink":"` + cdnSrv.URL + `/flaky.txt","extension":"txt"}}`))
		case "/eapi/book/602/bad1/file":
			_, _ = w.Write([]byte(`{"success":1,"file":{"downloadLink":"` + cdnSrv.URL + `/fake-html.epub","extension":"epub"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer healthySrv.Close()

	// Prepare test plugin copy allowing HTTP loopback
	pkgDir := t.TempDir()
	mainBytes, err := os.ReadFile("zlibrary/main.js")
	if err != nil {
		t.Fatal(err)
	}
	manifestBytes, err := os.ReadFile("zlibrary/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	patchedManifest := strings.Replace(string(manifestBytes), `"network:https"`, `"network:http"`, 1)
	if err := os.WriteFile(filepath.Join(pkgDir, "main.js"), mainBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "plugin.json"), []byte(patchedManifest), 0600); err != nil {
		t.Fatal(err)
	}

	m, err := plugin.NewManager(t.TempDir(), plugin.Options{AllowLoopbackForTests: true})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if _, err := m.InstallFromDir(pkgDir, ""); err != nil {
		t.Fatalf("install: %v", err)
	}

	// Probe both mirrors explicitly: blocked -> challenged, healthy -> healthy + zlibEapi
	probeRes, err := m.Call(t.Context(), "noctua.zlibrary", "probeMirrors", []string{blockedSrv.URL, healthySrv.URL})
	if err != nil {
		t.Fatalf("probeMirrors: %v", err)
	}
	var probes []struct {
		Domain   string `json:"domain"`
		Status   string `json:"status"`
		Healthy  bool   `json:"healthy"`
		ZLibEAPI bool   `json:"zlibEapi"`
	}
	if err := json.Unmarshal(probeRes.Result, &probes); err != nil || len(probes) != 2 {
		t.Fatalf("unexpected probe results %s (%v)", probeRes.Result, err)
	}
	if probes[0].Healthy || probes[0].Status != "challenged" {
		t.Fatalf("expected challenged probe for blocked mirror, got %+v", probes[0])
	}
	if !probes[1].Healthy || !probes[1].ZLibEAPI {
		t.Fatalf("expected healthy EAPI probe for healthy mirror, got %+v", probes[1])
	}

	// Configure fallback mirror list, then log in against the BLOCKED mirror -> must auto-failover to healthySrv!
	if _, err := m.Call(t.Context(), "noctua.zlibrary", "setFallbackMirrors", []string{healthySrv.URL}); err != nil {
		t.Fatalf("setFallbackMirrors: %v", err)
	}
	doneStep, err := m.AuthStep(t.Context(), "noctua.zlibrary", "password", map[string]any{
		"domain":   blockedSrv.URL,
		"email":    "user@example.com",
		"password": "fixture",
	})
	if err != nil || doneStep.Kind != "done" || doneStep.Status == nil || !doneStep.Status.LoggedIn {
		t.Fatalf("expected auto-failover login success, got %+v (%v)", doneStep, err)
	}
	if !strings.Contains(doneStep.Status.Description, "今日剩余下载 7 / 10 次") || !strings.Contains(doneStep.Status.Description, healthySrv.URL) {
		t.Fatalf("expected quota & switched mirror in authStatus description, got %q", doneStep.Status.Description)
	}

	// Saved books & download history
	prov, err := m.Provider("noctua.zlibrary")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := prov.Discover(t.Context(), "saved", 1)
	if err != nil || len(saved) != 1 || saved[0].Title != "Saved Book" {
		t.Fatalf("discover(saved): %+v (%v)", saved, err)
	}
	histRes, err := m.Call(t.Context(), "noctua.zlibrary", "downloadHistory", 1)
	if err != nil || !strings.Contains(string(histRes.Result), "History Book") {
		t.Fatalf("downloadHistory: %s (%v)", histRes.Result, err)
	}

	// Download retries transient 503 on external CDN without leaking credentials
	dlPath, err := m.Acquire(t.Context(), "noctua.zlibrary", "601:ok1")
	if err != nil {
		t.Fatalf("expected download to recover after transient 503: %v", err)
	}
	defer os.Remove(dlPath)
	rawBody, err := os.ReadFile(dlPath)
	if err != nil || !strings.Contains(string(rawBody), "Recovered after retry.") || cdnAttempts != 2 {
		t.Fatalf("unexpected retry download body=%q attempts=%d err=%v", string(rawBody), cdnAttempts, err)
	}

	// Download rejects HTTP 200 anti-bot HTML page instead of importing corrupted book
	if _, err := m.Acquire(t.Context(), "noctua.zlibrary", "602:bad1"); err == nil {
		t.Fatal("expected HTML anti-bot page download to be rejected")
	}
}
