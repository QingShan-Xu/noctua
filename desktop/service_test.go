package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/heartleo/zlib/internal/ebookmeta"
	"github.com/heartleo/zlib/internal/zlib"
)

func TestParseFlexibleCookies(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantUID string
		wantKey string
		wantErr bool
	}{
		{
			name:    "json_array",
			raw:     `[{"name":"remix_userid","value":"1001"},{"name":"remix_userkey","value":"secret1"}]`,
			wantUID: "1001",
			wantKey: "secret1",
		},
		{
			name:    "json_map",
			raw:     `{"remix_userid":"2002","remix_userkey":"secret2"}`,
			wantUID: "2002",
			wantKey: "secret2",
		},
		{
			name:    "netscape_file",
			raw:     "# Netscape HTTP Cookie File\n.z-lib.gd\tTRUE\t/\tTRUE\t0\tremix_userid\t3003\n.z-lib.gd\tTRUE\t/\tTRUE\t0\tremix_userkey\tsecret3\n",
			wantUID: "3003",
			wantKey: "secret3",
		},
		{
			name:    "raw_cookie_header",
			raw:     "Cookie: remix_userid=4004; remix_userkey=secret4; extra=ok",
			wantUID: "4004",
			wantKey: "secret4",
		},
		{
			name:    "missing_remix_fields",
			raw:     "foo=bar; baz=qux",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseFlexibleCookies(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got["remix_userid"] != tc.wantUID || got["remix_userkey"] != tc.wantKey {
				t.Fatalf("got uid=%q key=%q, want uid=%q key=%q",
					got["remix_userid"], got["remix_userkey"], tc.wantUID, tc.wantKey)
			}
		})
	}
}

func buildTestEPUB(t *testing.T, epubPath string) {
	t.Helper()

	var coverBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 80, 120))
	for y := 0; y < 120; y++ {
		for x := 0; x < 80; x++ {
			img.Set(x, y, color.RGBA{R: 22, G: 101, B: 52, A: 255})
		}
	}
	if err := png.Encode(&coverBuf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	f, err := os.Create(epubPath)
	if err != nil {
		t.Fatalf("create epub: %v", err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	defer zw.Close()

	writeEntry := func(name string, data []byte, store bool) {
		hdr := &zip.FileHeader{Name: name}
		if store {
			hdr.Method = zip.Store
		} else {
			hdr.Method = zip.Deflate
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}

	writeEntry("mimetype", []byte("application/epub+zip"), true)
	writeEntry("META-INF/container.xml", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`), false)
	writeEntry("OEBPS/content.opf", []byte(`<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="BookId">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">
    <dc:title>Initial Draft</dc:title>
    <dc:creator>Draft Author</dc:creator>
    <dc:identifier id="BookId">urn:uuid:11111111-1111-1111-1111-111111111111</dc:identifier>
    <meta name="cover" content="cover-img"/>
  </metadata>
  <manifest>
    <item id="cover-img" href="cover.png" media-type="image/png"/>
    <item id="chap1" href="chap1.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="chap1"/>
  </spine>
</package>`), false)
	writeEntry("OEBPS/cover.png", coverBuf.Bytes(), false)
	writeEntry("OEBPS/chap1.xhtml", []byte(`<html xmlns="http://www.w3.org/1999/xhtml"><body><p>Hello</p></body></html>`), false)
}

func TestLocalLibraryScanCoverAndApplyMetadata(t *testing.T) {
	libDir := t.TempDir()
	epubPath := filepath.Join(libDir, "sample.epub")
	buildTestEPUB(t, epubPath)

	svc := &DesktopService{
		settings: DesktopSettings{
			DownloadDir: libDir,
			NameLayout:  "title-author",
		},
		allowedCovers:  make(map[string]struct{}),
		taskMap:        make(map[string]*TransferTask),
		taskCancels:    make(map[string]context.CancelFunc),
		sseSubscribers: make(map[chan sseEvent]struct{}),
	}

	books, err := svc.ScanLocalLibrary(context.Background())
	if err != nil {
		t.Fatalf("ScanLocalLibrary: %v", err)
	}
	if len(books) != 1 {
		t.Fatalf("expected 1 book, got %d", len(books))
	}
	if books[0].Title != "Initial Draft" || !books[0].HasCover {
		t.Fatalf("unexpected scanned book: %+v", books[0])
	}

	srv := httptest.NewServer(newDesktopHTTPHandler(svc, newStaticFSHandler(assets), true))
	defer srv.Close()

	// Verify /api/local-cover serves the embedded PNG
	resp, err := http.Get(srv.URL + "/api/local-cover?path=" + books[0].Path)
	if err != nil {
		t.Fatalf("GET /api/local-cover: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/png") {
		t.Fatalf("unexpected local cover response: status=%d content-type=%q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	// Verify /api/rpc/GetBootstrapState
	rpcResp, err := http.Post(srv.URL+"/api/rpc/GetBootstrapState", "application/json", strings.NewReader("[]"))
	if err != nil {
		t.Fatalf("POST /api/rpc/GetBootstrapState: %v", err)
	}
	defer rpcResp.Body.Close()
	if rpcResp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected rpc status: %d", rpcResp.StatusCode)
	}
	var rpcPayload struct {
		Result BootstrapState `json:"result"`
	}
	if err := json.NewDecoder(rpcResp.Body).Decode(&rpcPayload); err != nil {
		t.Fatalf("decode rpc response: %v", err)
	}
	if len(rpcPayload.Result.KnownDomains) == 0 {
		t.Fatalf("expected non-empty known_domains")
	}

	// Verify ApplyBookMetadata updates fields and renames file
	updated, err := svc.ApplyBookMetadata(context.Background(), ApplyMetaRequest{
		Path: epubPath,
		Fields: map[string]string{
			"title":           "Dune",
			"authors":         "Frank Herbert",
			"publisher":       "Chilton Books",
			"tags":            "Sci-Fi, Classic",
			"identifier:isbn": "9780441172719",
		},
		Rename:     true,
		NameLayout: "title-author",
	})
	if err != nil {
		t.Fatalf("ApplyBookMetadata: %v", err)
	}
	if filepath.Base(updated.Path) != "Dune - Frank Herbert.epub" {
		t.Fatalf("expected renamed file 'Dune - Frank Herbert.epub', got %q", filepath.Base(updated.Path))
	}

	meta, _, err := ebookmeta.ReadFile(updated.Path)
	if err != nil {
		t.Fatalf("ReadFile updated epub: %v", err)
	}
	if meta.Title != "Dune" || len(meta.Authors) != 1 || meta.Authors[0] != "Frank Herbert" || meta.Publisher != "Chilton Books" {
		t.Fatalf("unexpected persisted metadata: %+v", meta)
	}
	if meta.Identifier("isbn") != "9780441172719" {
		t.Fatalf("expected ISBN 9780441172719, got %q", meta.Identifier("isbn"))
	}
}

func TestBackgroundMirrorHealthMonitorDetectsHealthyAndOutage(t *testing.T) {
	var down atomic.Bool
	mockMirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("service unavailable"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":1,"domains":["mock.zlib"]}`))
	}))
	defer mockMirror.Close()

	svc := &DesktopService{
		client:         zlib.NewClient(zlib.WithDomain(mockMirror.URL)),
		settings:       defaultDesktopSettings(),
		allowedCovers:  make(map[string]struct{}),
		taskMap:        make(map[string]*TransferTask),
		taskCancels:    make(map[string]context.CancelFunc),
		sseSubscribers: make(map[chan sseEvent]struct{}),
		healthTrigger:  make(chan struct{}, 1),
		healthInterval: 80 * time.Millisecond,
	}
	sub := svc.subscribeSSE()
	defer svc.unsubscribeSSE(sub)

	svc.startHealthMonitor()
	defer svc.Close()

	waitForOnline := func(wantOnline bool) MirrorHealthStatus {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			select {
			case ev := <-sub:
				if ev.Name != "mirror:health" {
					continue
				}
				h, ok := ev.Data.(MirrorHealthStatus)
				if ok && h.Online == wantOnline {
					return h
				}
			case <-deadline:
				t.Fatalf("timed out waiting for mirror:health online=%v (latest=%+v)", wantOnline, svc.getMirrorHealth())
			}
		}
	}

	healthy := waitForOnline(true)
	if healthy.Status != "healthy" || healthy.LatencyMs <= 0 {
		t.Fatalf("unexpected healthy status: %+v", healthy)
	}

	// Simulate origin outage: background ticker must automatically flip status to unhealthy (red)
	down.Store(true)
	unhealthy := waitForOnline(false)
	if unhealthy.Status != "unhealthy" || unhealthy.Online {
		t.Fatalf("expected unhealthy status after outage, got: %+v", unhealthy)
	}
}

func TestUpdateCheckSelectsPlatformAssetAndDetectsNewerVersion(t *testing.T) {
	assets := []ghReleaseAsset{
		{Name: "Noctua_0.2.0_macos_universal.dmg", Size: 12_000_000, BrowserDownloadURL: "https://example.test/mac.dmg"},
		{Name: "Noctua_0.2.0_macos_universal.app.zip", Size: 10_000_000, BrowserDownloadURL: "https://example.test/mac.zip"},
		{Name: "Noctua_0.2.0_windows_amd64.zip", Size: 6_000_000, BrowserDownloadURL: "https://example.test/win.zip"},
		{Name: "Noctua_0.2.0_linux_amd64.tar.gz", Size: 5_800_000, BrowserDownloadURL: "https://example.test/linux.tar.gz"},
		{Name: "SHA256SUMS.txt", Size: 380, BrowserDownloadURL: "https://example.test/SHA256SUMS.txt"},
	}

	macAsset, sumURL := selectPlatformAsset(assets, "darwin", "arm64")
	if macAsset == nil || macAsset.Name != "Noctua_0.2.0_macos_universal.dmg" || sumURL != "https://example.test/SHA256SUMS.txt" {
		t.Fatalf("darwin selection failed: asset=%+v sumURL=%q", macAsset, sumURL)
	}
	winAsset, _ := selectPlatformAsset(assets, "windows", "amd64")
	if winAsset == nil || winAsset.Name != "Noctua_0.2.0_windows_amd64.zip" {
		t.Fatalf("windows selection failed: asset=%+v", winAsset)
	}
	linuxAsset, _ := selectPlatformAsset(assets, "linux", "amd64")
	if linuxAsset == nil || linuxAsset.Name != "Noctua_0.2.0_linux_amd64.tar.gz" {
		t.Fatalf("linux selection failed: asset=%+v", linuxAsset)
	}

	if !isNewerVersion("v0.1.0", "v0.2.0") {
		t.Fatalf("expected v0.2.0 to be newer than v0.1.0")
	}
	if isNewerVersion("v0.2.0", "v0.2.0") {
		t.Fatalf("expected identical versions not to be newer")
	}
	if isNewerVersion("v0.2.0", "v0.1.9") {
		t.Fatalf("expected older version not to be newer")
	}
}

func TestUpdateDownloadVerifiesSHA256AndRejectsCorruptedFile(t *testing.T) {
	payload := []byte("mock-noctua-universal-dmg-payload-v0.2.0")
	goodSum := sha256.Sum256(payload)
	goodHex := hex.EncodeToString(goodSum[:])

	var corruptChecksum atomic.Bool
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(ghReleasePayload{
				TagName: "v0.2.0",
				HTMLURL: srvURL + "/releases/v0.2.0",
				Body:    "Release v0.2.0 notes",
				Assets: []ghReleaseAsset{
					{
						Name:               "Noctua_0.2.0_macos_universal.dmg",
						Size:               int64(len(payload)),
						BrowserDownloadURL: srvURL + "/Noctua_0.2.0_macos_universal.dmg",
					},
					{
						Name:               "SHA256SUMS.txt",
						Size:               128,
						BrowserDownloadURL: srvURL + "/SHA256SUMS.txt",
					},
				},
			})
		case "/Noctua_0.2.0_macos_universal.dmg":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(payload)
		case "/SHA256SUMS.txt":
			sum := goodHex
			if corruptChecksum.Load() {
				sum = strings.Repeat("0", 64)
			}
			_, _ = fmt.Fprintf(w, "%s  Noctua_0.2.0_macos_universal.dmg\n", sum)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	dlDir := t.TempDir()
	svc := &DesktopService{
		settings:                  defaultDesktopSettings(),
		allowedCovers:             make(map[string]struct{}),
		taskMap:                   make(map[string]*TransferTask),
		taskCancels:               make(map[string]context.CancelFunc),
		sseSubscribers:            make(map[chan sseEvent]struct{}),
		updateAPIURL:              srv.URL + "/latest",
		updateVersionOverride:     "v0.1.0",
		updateDownloadDirOverride: dlDir,
	}
	sub := svc.subscribeSSE()
	defer svc.unsubscribeSSE(sub)

	waitForState := func(targetStates ...string) UpdateStatus {
		t.Helper()
		want := make(map[string]bool, len(targetStates))
		for _, s := range targetStates {
			want[s] = true
		}
		deadline := time.After(5 * time.Second)
		for {
			cur := svc.getUpdateStatus()
			if want[cur.State] {
				return cur
			}
			select {
			case ev := <-sub:
				if ev.Name != "update:status" {
					continue
				}
				if st, ok := ev.Data.(UpdateStatus); ok && want[st.State] {
					return st
				}
			case <-deadline:
				t.Fatalf("timed out waiting for update states %v (latest=%+v)", targetStates, svc.getUpdateStatus())
			}
		}
	}

	// 1. Check finds v0.2.0 update and selects macOS universal DMG
	checked, err := svc.checkForUpdate(context.Background(), "darwin", "arm64")
	if err != nil {
		t.Fatalf("checkForUpdate: %v", err)
	}
	if !checked.HasUpdate || checked.LatestVersion != "v0.2.0" || checked.AssetName != "Noctua_0.2.0_macos_universal.dmg" {
		t.Fatalf("unexpected checked status: %+v", checked)
	}

	// 2. Download & verify with matching SHA-256 succeeds
	if _, err := svc.DownloadAndPrepareUpdate(context.Background()); err != nil {
		t.Fatalf("DownloadAndPrepareUpdate (valid): %v", err)
	}
	ready := waitForState("ready", "error")
	if ready.State != "ready" || !ready.SHA256Verified || ready.FilePath == "" {
		t.Fatalf("expected verified ready state, got: %+v", ready)
	}
	saved, err := os.ReadFile(ready.FilePath)
	if err != nil || !bytes.Equal(saved, payload) {
		t.Fatalf("downloaded file mismatch: err=%v len=%d", err, len(saved))
	}

	// 3. Corrupt checksum must fail verification and remove .part cleanly
	_ = os.Remove(ready.FilePath)
	corruptChecksum.Store(true)
	svc.setUpdateStatus(checked, false)
	if _, err := svc.DownloadAndPrepareUpdate(context.Background()); err != nil {
		t.Fatalf("DownloadAndPrepareUpdate (corrupt): %v", err)
	}
	failed := waitForState("error", "ready")
	if failed.State != "error" || !strings.Contains(failed.Error, "SHA-256 校验失败") {
		t.Fatalf("expected SHA-256 mismatch error, got: %+v", failed)
	}
	if _, err := os.Stat(filepath.Join(dlDir, "Noctua_0.2.0_macos_universal.dmg")); !os.IsNotExist(err) {
		t.Fatalf("corrupted installer must not remain at final path")
	}
	if _, err := os.Stat(filepath.Join(dlDir, "Noctua_0.2.0_macos_universal.dmg.part")); !os.IsNotExist(err) {
		t.Fatalf("corrupted .part file must be removed")
	}
}

func TestIsCleanRegistrationWebPageFiltersInterstitials(t *testing.T) {
	if !isCleanRegistrationWebPage(http.StatusOK, "<html><head><title>Z-Library</title></head></html>") {
		t.Fatalf("expected normal 200 HTML page to be accepted")
	}
	if !isCleanRegistrationWebPage(http.StatusServiceUnavailable, "<html><title>Checking your browser ...</title></html>") {
		t.Fatalf("expected Z-Library 503 JS browser gate to be accepted")
	}
	if isCleanRegistrationWebPage(http.StatusOK, "<html><title>Suspected Phishing | Cloudflare</title></html>") {
		t.Fatalf("expected Cloudflare Suspected Phishing interstitial to be rejected")
	}
	if isCleanRegistrationWebPage(http.StatusForbidden, "<html><title>Access Denied | DiamWall</title></html>") {
		t.Fatalf("expected DiamWall block page to be rejected")
	}
	if isCleanRegistrationWebPage(http.StatusNotFound, "Not Found") {
		t.Fatalf("expected 404 page to be rejected")
	}
}

func TestRemoteMirrorSyncMergesWithoutPollutingPersonalMirrors(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpHome, ".config"))
	t.Cleanup(func() {
		_ = zlib.SetUserMirrors(nil)
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"updated_at": "2026-12-03",
			"domains": ["fresh-zlib-2027.org", "http://127.0.0.1:8080", "retired-zlib.org", "z-lib.gd"],
			"exclude": ["retired-zlib.org"]
		}`))
	}))
	defer srv.Close()

	svc := &DesktopService{
		settings:         defaultDesktopSettings(),
		allowedCovers:    make(map[string]struct{}),
		taskMap:          make(map[string]*TransferTask),
		taskCancels:      make(map[string]context.CancelFunc),
		sseSubscribers:   make(map[chan sseEvent]struct{}),
		remoteMirrorURLs: []string{srv.URL + "/mirrors.json"},
	}

	personal, err := svc.AddUserMirror(context.Background(), "my-donor-mirror.example")
	if err != nil {
		t.Fatalf("AddUserMirror: %v", err)
	}
	if !slices.Contains(personal, "https://my-donor-mirror.example") {
		t.Fatalf("expected personal mirror in list, got %v", personal)
	}

	known, err := svc.SyncRemoteMirrors(context.Background())
	if err != nil {
		t.Fatalf("SyncRemoteMirrors: %v", err)
	}
	if !slices.Contains(known, "https://fresh-zlib-2027.org") {
		t.Fatalf("expected cloud mirror https://fresh-zlib-2027.org in KnownDomains, got %v", known)
	}
	if slices.Contains(known, "https://retired-zlib.org") {
		t.Fatalf("excluded mirror must not appear in KnownDomains: %v", known)
	}
	if !slices.Contains(known, "https://my-donor-mirror.example") {
		t.Fatalf("personal mirror must remain in KnownDomains after cloud sync: %v", known)
	}

	// Cloud-synced mirrors must NOT pollute personal UserMirrors in UI state
	if gotPersonal := svc.personalUserMirrors(); len(gotPersonal) != 1 || gotPersonal[0] != "https://my-donor-mirror.example" {
		t.Fatalf("expected only personal mirror in personalUserMirrors(), got %v", gotPersonal)
	}

	// Reloaded settings from disk must retain cached RemoteMirrors for offline startups
	reloaded, err := LoadDesktopSettings()
	if err != nil {
		t.Fatalf("LoadDesktopSettings: %v", err)
	}
	if !slices.Contains(reloaded.RemoteMirrors, "https://fresh-zlib-2027.org") {
		t.Fatalf("expected persisted RemoteMirrors in desktop.json, got %v", reloaded.RemoteMirrors)
	}
}

func TestCrossPlatformSelfUpdateArchiveExtractors(t *testing.T) {
	tmp := t.TempDir()

	// 1. Windows .zip extraction
	winZip := filepath.Join(tmp, "Noctua_0.2.0_windows_amd64.zip")
	{
		zf, err := os.Create(winZip)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(zf)
		rw, _ := zw.Create("README.md")
		_, _ = rw.Write([]byte("readme"))
		ew, _ := zw.Create("Noctua.exe")
		_, _ = ew.Write([]byte("MZ-NEW-WINDOWS-EXE"))
		_ = zw.Close()
		_ = zf.Close()
	}
	winOut := filepath.Join(tmp, "Noctua.exe.new")
	if err := extractExecutableFromZip(winZip, winOut); err != nil {
		t.Fatalf("extractExecutableFromZip: %v", err)
	}
	if got, _ := os.ReadFile(winOut); string(got) != "MZ-NEW-WINDOWS-EXE" {
		t.Fatalf("unexpected extracted exe content: %q", string(got))
	}

	// 2. Linux .tar.gz extraction
	linTgz := filepath.Join(tmp, "Noctua_0.2.0_linux_amd64.tar.gz")
	{
		tf, err := os.Create(linTgz)
		if err != nil {
			t.Fatal(err)
		}
		gw := gzip.NewWriter(tf)
		tw := tar.NewWriter(gw)
		payload := []byte("ELF-NEW-LINUX-BIN")
		_ = tw.WriteHeader(&tar.Header{
			Name:     "./noctua",
			Mode:     0o755,
			Size:     int64(len(payload)),
			Typeflag: tar.TypeReg,
		})
		_, _ = tw.Write(payload)
		_ = tw.Close()
		_ = gw.Close()
		_ = tf.Close()
	}
	linOut := filepath.Join(tmp, "noctua.new")
	if err := extractExecutableFromTarGz(linTgz, linOut); err != nil {
		t.Fatalf("extractExecutableFromTarGz: %v", err)
	}
	if got, _ := os.ReadFile(linOut); string(got) != "ELF-NEW-LINUX-BIN" {
		t.Fatalf("unexpected extracted linux binary: %q", string(got))
	}

	// 3. macOS .app bundle discovery & real UDZO .dmg silent extraction
	appMacOS := filepath.Join(tmp, "Applications", "Noctua.app", "Contents", "MacOS")
	if err := os.MkdirAll(appMacOS, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeExe := filepath.Join(appMacOS, "noctua")
	_ = os.WriteFile(fakeExe, []byte("OLD-MAC-BIN"), 0o755)
	bundle, ok := findMacOSAppBundle(fakeExe)
	if !ok || bundle != filepath.Join(tmp, "Applications", "Noctua.app") {
		t.Fatalf("findMacOSAppBundle got (%q, %v)", bundle, ok)
	}

	if runtime.GOOS == "darwin" {
		dmgSrc := filepath.Join(tmp, "dmg-src")
		newAppBinDir := filepath.Join(dmgSrc, "Noctua.app", "Contents", "MacOS")
		if err := os.MkdirAll(newAppBinDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(newAppBinDir, "noctua"), []byte("NEW-MAC-BIN-v0.2.0"), 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.Symlink("/Applications", filepath.Join(dmgSrc, "Applications"))

		dmgPath := filepath.Join(tmp, "Noctua_0.2.0_macos_universal.dmg")
		if out, err := exec.Command("hdiutil", "create", "-volname", "NoctuaTest", "-srcfolder", dmgSrc, "-ov", "-format", "UDZO", dmgPath).CombinedOutput(); err != nil {
			t.Fatalf("hdiutil create test dmg: %v (%s)", err, string(out))
		}

		stageDir := filepath.Join(tmp, "stage")
		_ = os.MkdirAll(stageDir, 0o755)
		stagedApp, err := stageMacOSAppFromArchive(dmgPath, stageDir, "Noctua.app")
		if err != nil {
			t.Fatalf("stageMacOSAppFromArchive (.dmg): %v", err)
		}
		gotMac, err := os.ReadFile(filepath.Join(stagedApp, "Contents", "MacOS", "noctua"))
		if err != nil || string(gotMac) != "NEW-MAC-BIN-v0.2.0" {
			t.Fatalf("unexpected staged macOS binary: err=%v got=%q", err, string(gotMac))
		}
	}
}

func TestQueryCachePersistenceAndNonBlockingBootstrap(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpHome, ".config"))

	var remoteHits atomic.Int32
	slowMirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remoteHits.Add(1)
		w.WriteHeader(http.StatusGatewayTimeout)
	}))
	defer slowMirror.Close()

	cachedProf := &zlib.UserProfile{
		ID:    "42",
		Email: "reader@example.com",
		DownloadLimit: zlib.DownloadLimit{
			DailyAmount:    2,
			DailyAllowed:   10,
			DailyRemaining: 8,
		},
		QuotaKnown: true,
	}
	settings := defaultDesktopSettings()
	settings.CachedProfile = cachedProf
	if err := SaveDesktopSettings(settings); err != nil {
		t.Fatalf("SaveDesktopSettings: %v", err)
	}

	svc := &DesktopService{
		client:         zlib.NewClient(zlib.WithDomain(slowMirror.URL)),
		settings:       settings,
		loggedIn:       true,
		email:          "reader@example.com",
		cachedProfile:  cachedProf,
		allowedCovers:  make(map[string]struct{}),
		taskMap:        make(map[string]*TransferTask),
		taskCancels:    make(map[string]context.CancelFunc),
		sseSubscribers: make(map[chan sseEvent]struct{}),
	}

	// 1. GetBootstrapState must return immediately with persisted profile and zero network calls
	state, err := svc.GetBootstrapState(context.Background())
	if err != nil {
		t.Fatalf("GetBootstrapState: %v", err)
	}
	if remoteHits.Load() != 0 {
		t.Fatalf("expected 0 blocking network hits during GetBootstrapState, got %d", remoteHits.Load())
	}
	if state.Auth.Profile == nil || state.Auth.Profile.DailyRemaining != 8 {
		t.Fatalf("expected cached profile in BootstrapState, got %+v", state.Auth.Profile)
	}

	// 2. SaveQueryCache & LoadQueryCache roundtrip
	sampleCache := `{"buster":"noctua-rq-v1","timestamp":1700000000000,"clientState":{"queries":[]}}`
	if err := svc.SaveQueryCache(context.Background(), sampleCache); err != nil {
		t.Fatalf("SaveQueryCache: %v", err)
	}
	loaded, err := svc.LoadQueryCache(context.Background())
	if err != nil {
		t.Fatalf("LoadQueryCache: %v", err)
	}
	if loaded != sampleCache {
		t.Fatalf("LoadQueryCache mismatch: got %q, want %q", loaded, sampleCache)
	}

	// 3. LogoutZLib clears both CachedProfile and query_cache.json
	afterLogout, err := svc.LogoutZLib(context.Background())
	if err != nil {
		t.Fatalf("LogoutZLib: %v", err)
	}
	if afterLogout.Auth.LoggedIn || afterLogout.Auth.Profile != nil {
		t.Fatalf("expected logged out bootstrap state, got %+v", afterLogout.Auth)
	}
	cleared, err := svc.LoadQueryCache(context.Background())
	if err != nil {
		t.Fatalf("LoadQueryCache after logout: %v", err)
	}
	if cleared != "" {
		t.Fatalf("expected empty query cache after logout, got %q", cleared)
	}
	reloadedSettings, err := LoadDesktopSettings()
	if err != nil {
		t.Fatalf("LoadDesktopSettings: %v", err)
	}
	if reloadedSettings.CachedProfile != nil {
		t.Fatalf("expected CachedProfile cleared on disk after logout, got %+v", reloadedSettings.CachedProfile)
	}
}

func TestProxyDetectionParsingAndFallback(t *testing.T) {
	if got := normalizeProxyURL("127.0.0.1:7890"); got != "http://127.0.0.1:7890" {
		t.Fatalf("normalizeProxyURL(bare): got %q, want http://127.0.0.1:7890", got)
	}
	if got := normalizeProxyURL("socks://127.0.0.1:10808"); got != "socks5://127.0.0.1:10808" {
		t.Fatalf("normalizeProxyURL(socks): got %q, want socks5://127.0.0.1:10808", got)
	}
	if got := normalizeProxyURL("direct"); got != "" {
		t.Fatalf("normalizeProxyURL(direct): got %q, want empty", got)
	}

	if !isLoopbackURL("http://127.0.0.1:19436/test") || !isLoopbackURL("https://localhost:3000") || isLoopbackURL("https://zlib.li") {
		t.Fatalf("isLoopbackURL mismatch")
	}

	// Find an unused port and a live mock HTTP proxy listener
	deadLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen dead port: %v", err)
	}
	deadAddr := deadLn.Addr().String()
	_ = deadLn.Close()

	liveLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen live proxy port: %v", err)
	}
	defer liveLn.Close()
	go func() {
		for {
			conn, acceptErr := liveLn.Accept()
			if acceptErr != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 64)
				_, _ = c.Read(buf)
				_, _ = c.Write([]byte("HTTP/1.1 405 Method Not Allowed\r\n\r\n"))
			}(conn)
		}
	}()

	got := probeLocalProxyPorts([]localProxyCandidate{
		{scheme: "http", addr: deadAddr},
		{scheme: "http", addr: liveLn.Addr().String()},
	})
	want := "http://" + liveLn.Addr().String()
	if got != want {
		t.Fatalf("probeLocalProxyPorts: got %q, want %q", got, want)
	}

	// End-to-end check of rapid7/go-get-proxied integration + reachability check
	t.Setenv("HTTPS_PROXY", want)
	if osGot := detectOSSystemProxy(); osGot != want {
		t.Fatalf("detectOSSystemProxy(HTTPS_PROXY): got %q, want %q", osGot, want)
	}

	t.Setenv("ZLIB_PROXY", want)
	if envGot := DetectLocalProxy(); envGot != want {
		t.Fatalf("DetectLocalProxy(ZLIB_PROXY): got %q, want %q", envGot, want)
	}
}

func TestSyncRemoteMirrorsConcurrentCDNRacing(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpHome, ".config"))

	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(3 * time.Second):
			_, _ = w.Write([]byte(`{"domains":[]}`))
		}
	}))
	defer slowSrv.Close()

	fastSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"updated_at":"2026-12-06","domains":["zlib.li","zh.zlib.li","z-library.gy","zh.z-lib.gd"],"exclude":[]}`))
	}))
	defer fastSrv.Close()

	svc := &DesktopService{
		settings:           defaultDesktopSettings(),
		allowedCovers:      make(map[string]struct{}),
		taskMap:            make(map[string]*TransferTask),
		taskCancels:        make(map[string]context.CancelFunc),
		sseSubscribers:     make(map[chan sseEvent]struct{}),
		detectLocalProxyFn: func() string { return "" },
		remoteMirrorURLs:   []string{slowSrv.URL, fastSrv.URL},
	}

	start := time.Now()
	known, err := svc.SyncRemoteMirrors(context.Background())
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("SyncRemoteMirrors: %v", err)
	}
	if elapsed >= 800*time.Millisecond {
		t.Fatalf("expected concurrent race to finish well under 800ms despite slow URL, took %v", elapsed)
	}
	for _, wantDom := range []string{"https://zlib.li", "https://zh.zlib.li", "https://z-library.gy", "https://zh.z-lib.gd"} {
		if !slices.Contains(known, wantDom) {
			t.Fatalf("expected %s in KnownDomains, got %v", wantDom, known)
		}
	}
}

func TestOnWindowFocusDisciplinedChecks(t *testing.T) {
	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpHome, ".config"))

	mockProxy := ""
	svc := &DesktopService{
		settings:        defaultDesktopSettings(),
		allowedCovers:   make(map[string]struct{}),
		taskMap:         make(map[string]*TransferTask),
		taskCancels:     make(map[string]context.CancelFunc),
		sseSubscribers:  make(map[chan sseEvent]struct{}),
		enableAutoProxy: true,
		detectLocalProxyFn: func() string {
			return mockProxy
		},
	}
	svc.rebuildClientFromDisk()
	svc.setMirrorHealth(MirrorHealthStatus{
		Domain: "https://z-lib.gd",
		Status: "healthy",
		Online: true,
	}, false)
	defer svc.Close()

	// 1. Healthy & proxy unchanged: no health recheck triggered
	res1, err := svc.OnWindowFocus(context.Background())
	if err != nil {
		t.Fatalf("OnWindowFocus(1): %v", err)
	}
	if res1.Throttled || res1.ProxyChanged || res1.RecheckedHealth {
		t.Fatalf("expected clean healthy focus noop, got %+v", res1)
	}

	// 2. Immediate second call within 3s is throttled
	res2, err := svc.OnWindowFocus(context.Background())
	if err != nil {
		t.Fatalf("OnWindowFocus(2): %v", err)
	}
	if !res2.Throttled {
		t.Fatalf("expected second focus call within 3s to be throttled, got %+v", res2)
	}

	// 3. Proxy changed after throttle window: triggers client rebuild & health recheck
	svc.mu.Lock()
	svc.lastFocusCheckAt = time.Time{}
	svc.mu.Unlock()
	mockProxy = "http://127.0.0.1:7890"

	res3, err := svc.OnWindowFocus(context.Background())
	if err != nil {
		t.Fatalf("OnWindowFocus(3): %v", err)
	}
	if res3.Throttled || !res3.ProxyChanged || !res3.RecheckedHealth {
		t.Fatalf("expected proxy change + health recheck, got %+v", res3)
	}

	svc.mu.RLock()
	gotClientProxy := svc.clientProxyURL
	svc.mu.RUnlock()
	if gotClientProxy != "http://127.0.0.1:7890" {
		t.Fatalf("expected rebuilt clientProxyURL http://127.0.0.1:7890, got %q", gotClientProxy)
	}
}
