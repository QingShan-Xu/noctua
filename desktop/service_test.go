package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
