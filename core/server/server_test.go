package server_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/heartleo/zlib/core/assist"
	"github.com/heartleo/zlib/core/format"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/server"
	"github.com/heartleo/zlib/core/service"
	"github.com/heartleo/zlib/core/source"
	replica "github.com/heartleo/zlib/core/sync"
)

const (
	story = "Chapter 1\nAn amber lantern.\nUnseen here.\nChapter 2\nSecret ending."
	api   = "/api/v1/"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	*httptest.Server
	app *service.App
}

func setup(t *testing.T, cfg server.ServerConfig, client assist.ChatClient) fixture {
	t.Helper()
	app, err := service.Open(service.Config{DataDir: t.TempDir(), AI: client})
	check(t, err)
	srv := httptest.NewServer(server.NewHandler(app, cfg))
	t.Cleanup(func() { srv.Close(); check(t, app.Close()) })
	return fixture{srv, app}
}

func (f fixture) request(t *testing.T, method, path, body, mt string, status int, headers ...string) []byte {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, f.URL+path, strings.NewReader(body))
	check(t, err)
	if mt != "" {
		req.Header.Set("Content-Type", mt)
	}
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := f.Client().Do(req)
	check(t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	check(t, err)
	if resp.StatusCode != status {
		t.Fatalf("%s %s returned %d, expected %d: %.200s", method, path, resp.StatusCode, status, data)
	}
	return data
}

func (f fixture) call(t *testing.T, method, path, body string, status int) []byte {
	t.Helper()
	return f.request(t, method, api+path, body, "application/json", status)
}

func parse[T any](t *testing.T, data []byte) T {
	t.Helper()
	var out T
	check(t, json.Unmarshal(data, &out))
	return out
}

func (f fixture) upload(t *testing.T) model.Book {
	t.Helper()
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	file, err := m.CreateFormFile("file", "Lamp & Sea.txt")
	check(t, err)
	_, err = io.WriteString(file, story)
	check(t, err)
	check(t, m.Close())
	data := f.request(t, "POST", api+"books/import", body.String(), m.FormDataContentType(), 201)
	if bytes.Contains(data, []byte("local_path")) {
		t.Fatal("local path exposed")
	}
	b := parse[model.Book](t, data)
	if len(b.Files) != 2 || b.Files[0].Format != "TXT" || b.Files[1].Format != "EPUB" {
		t.Fatal(b)
	}
	return b
}

func TestConnectedMode(t *testing.T) {
	f := setup(t, server.ServerConfig{}, assist.ChatClient{})
	b := f.upload(t)
	path := "books/" + b.ID
	if got := parse[[]model.Book](t, f.call(t, "GET", "books", "", 200)); len(got) != 1 || got[0].ID != b.ID {
		t.Fatal(got)
	}
	f.call(t, "PATCH", path, `{"title":"Water & Light","authors":["test"]}`, 200)
	got := parse[model.Book](t, f.call(t, "GET", path, "", 200))
	if got.Title != "Water & Light" || len(got.Files) != 2 {
		t.Fatal(got)
	}
	f.call(t, "POST", path+"/convert", `{"format":"epub"}`, 200)
	if raw := f.call(t, "GET", path+"/download", "", 200); string(raw) != story {
		t.Fatal("wrong original")
	}
	epub := f.call(t, "GET", path+"/download?format=epub", "", 200)
	ir, err := format.ParseReader(bytes.NewReader(epub), int64(len(epub)), "EPUB", "book.epub")
	check(t, err)
	if len(ir.Chapters) != 2 {
		t.Fatal(ir.Chapters)
	}
	if data := f.call(t, "GET", path+"/cover", "", 200); !bytes.Contains(data, []byte("Water &amp; Light")) {
		t.Fatal(string(data))
	}
	hits := parse[[]model.OmniSearchHit](t, f.call(t, "GET", "search?q=lantern&book_id="+b.ID, "", 200))
	if len(hits) != 2 || hits[0].Kind != "passage" || hits[0].Locator.Quote.Exact != "lantern" || hits[1].Kind != "ai_ask" {
		t.Fatal(hits)
	}
	rule := parse[model.PurifyRule](t, f.call(t, "POST", "purify", `{"scope":"book","scope_id":"`+b.ID+`","pattern":"amber","replacement":"blue"}`, 201))
	f.call(t, "GET", "purify", "", 200)
	preview := f.call(t, "POST", "purify/preview", `{"text":"old old","rule":{"pattern":"old","replacement":"new"}}`, 200)
	if !bytes.Contains(preview, []byte("new new")) {
		t.Fatal(string(preview))
	}
	var chapters []struct{ Text, Title string }
	check(t, json.Unmarshal(f.call(t, "GET", path+"/chapters", "", 200), &chapters))
	if len(chapters) != 2 || !strings.Contains(chapters[0].Text, "blue lantern") {
		t.Fatal(chapters)
	}
	ch := parse[model.IRChapter](t, f.call(t, "GET", path+"/chapters/0", "", 200))
	if ch.Blocks[1].Text != "An blue lantern." {
		t.Fatal(ch)
	}
	f.call(t, "GET", path+"/chapters/2", "", 404)
	f.call(t, "DELETE", "purify/"+rule.ID, "", 204)
	f.call(t, "PUT", path+"/progress", `{"percent":25,"locator":{"chapter_index":0,"char_offset":14}}`, 200)
	now := parse[[]model.Book](t, f.call(t, "GET", "reading-now", "", 200))
	if len(now) != 1 || now[0].Progress.Percent != 25 {
		t.Fatal(now)
	}
	f.call(t, "POST", path+"/sessions", `{"duration_sec":180,"words_read":63}`, 201)
	n := parse[model.Annotation](t, f.call(t, "POST", "annotations", `{"book_id":"`+b.ID+`","kind":"highlight","style_color":"sage","selected_text":"amber lantern","locator":{"chapter_index":0}}`, 201))
	f.call(t, "PATCH", "annotations/"+n.ID, `{"note_markdown":"Return here"}`, 200)
	notes := parse[[]model.Annotation](t, f.call(t, "GET", "annotations?book_id="+b.ID, "", 200))
	if len(notes) != 1 || notes[0].NoteMarkdown != "Return here" {
		t.Fatal(notes)
	}
	stats := parse[model.ReadingStats](t, f.call(t, "GET", "stats", "", 200))
	if stats.TotalSeconds != 180 || stats.AnnotationCount != 1 {
		t.Fatal(stats)
	}
	md := f.call(t, "GET", "thoughts/export?format=markdown&book_id="+b.ID, "", 200)
	if !bytes.Contains(md, []byte("> amber lantern")) || !bytes.Contains(md, []byte("Return here")) {
		t.Fatal(string(md))
	}
	card := f.call(t, "POST", "thoughts/card", `{"annotation_id":"`+n.ID+`"}`, 200)
	var svg struct{ XMLName xml.Name }
	check(t, xml.Unmarshal(card, &svg))
	if svg.XMLName.Local != "svg" {
		t.Fatal("missing SVG")
	}
	f.call(t, "DELETE", "annotations/"+n.ID, "", 204)
	f.call(t, "DELETE", path, "", 204)
	f.call(t, "GET", path, "", 404)
	if data := f.call(t, "GET", "search?q=lantern", "", 200); string(data) != "[]\n" {
		t.Fatal(string(data))
	}
}

func TestOPDSRoundTrip(t *testing.T) {
	f := setup(t, server.ServerConfig{}, assist.ChatClient{})
	f.upload(t)
	client := &source.SafeHTTPClient{AllowLoopbackForTests: true}
	for _, route := range []string{"/opds", "/api/v1/opds", "/opds/v2"} {
		provider := source.NewOPDSProvider(model.SourceConfig{BaseURL: f.URL + route}, client)
		cat, err := provider.Browse(t.Context(), "")
		check(t, err)
		if route != "/opds/v2" {
			if len(cat.Navigation) != 2 {
				t.Fatal(cat)
			}
			for _, nav := range cat.Navigation {
				cat, err = provider.Browse(t.Context(), nav.URL)
				check(t, err)
				if len(cat.Publications) != 1 {
					t.Fatal(cat)
				}
			}
		}
		pub := cat.Publications[0]
		if pub.Title != "Lamp & Sea" || len(pub.Acquisitions) != 2 || pub.Format != "application/epub+zip" {
			t.Fatal(pub)
		}
		data, err := client.Get(t.Context(), pub.DownloadURL)
		check(t, err)
		if !bytes.HasPrefix(data, []byte("PK")) {
			t.Fatal("bad acquisition")
		}
		for query, want := range map[string]int{"Lamp & Sea": 1, "unknown": 0} {
			results, err := provider.Search(t.Context(), query, 1)
			check(t, err)
			if len(results) != want {
				t.Fatalf("%s: %v", route, results)
			}
		}
	}
}

func TestAIReadingBoundary(t *testing.T) {
	var calls atomic.Int32
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		data, err := io.ReadAll(r.Body)
		if err != nil || r.URL.Path != "/api/chat" || bytes.Contains(data, []byte("Secret ending")) || !bytes.Contains(data, []byte("amber lantern")) {
			t.Errorf("wrong model context %s", data)
		}
		if bytes.Contains(data, []byte("first line")) && bytes.Contains(data, []byte("Unseen here")) {
			t.Error("passed offset")
		}
		text := "Amber [1]"
		if bytes.Contains(data, []byte("first_appearance_chapter")) {
			text = `{"characters":[{"name":"Test","first_appearance_chapter":0},{"name":"Future","first_appearance_chapter":1}],"outline":[{"chapter_index":0,"text":"Beginning"}]}`
		}
		json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"content": text}})
	}))
	defer llm.Close()
	f := setup(t, server.ServerConfig{}, assist.ChatClient{Model: "fixture", BaseURL: llm.URL})
	b := f.upload(t)
	prefix := `{"book_id":"` + b.ID + `","current_chapter_index":0,"chapter_index":0`
	for _, action := range []string{"ask", "gloss", "recap", "characters", "characters", "ask", "gloss", "recap"} {
		body := prefix + `,"selection":"amber","question":"What color?"}`
		answer := f.call(t, "POST", "ai/"+action, body, 200)
		if action == "characters" {
			v := parse[model.AIContext](t, answer)
			if len(v.Characters) != 1 || len(v.Outline) != 1 || v.Summary != "Amber [1]" {
				t.Fatal(v)
			}
		} else {
			v := parse[assist.Answer](t, answer)
			if len(v.Citations) != 1 || v.Citations[0].ChapterIndex != 0 {
				t.Fatal(v)
			}
		}
	}
	f.call(t, "POST", "ai/ask", prefix+`,"char_offset":27,"question":"first line"}`, 200)
	f.call(t, "POST", "ai/gloss", prefix+`,"selection":"Secret ending"}`, 422)
	f.call(t, "POST", "ai/gloss", prefix+`,"char_offset":27,"selection":"Unseen here"}`, 422)
	f.call(t, "POST", "ai/recap", `{"book_id":"`+b.ID+`","current_chapter_index":-1}`, 422)
	f.call(t, "POST", "ai/recap", `{"book_id":"`+b.ID+`"}`, 400)
	if calls.Load() != 5 {
		t.Fatalf("unexpected calls: %d", calls.Load())
	}
}

func TestEventsAndSync(t *testing.T) {
	f := setup(t, server.ServerConfig{Token: "fixture"}, assist.ChatClient{})
	f.call(t, "GET", "books", "", 401)
	f.request(t, "GET", "/opds", "", "", 401)
	f.request(t, "GET", "/api/sync/objects", "", "", 401)
	f.request(t, "GET", api+"health", "", "", 200, "Authorization", "Bearer fixture")
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", f.URL+api+"events", nil)
	check(t, err)
	req.Header.Set("Authorization", "Bearer fixture")
	stream, err := f.Client().Do(req)
	check(t, err)
	defer stream.Body.Close()
	b, err := f.app.ImportBytes(ctx, "Lamp.txt", []byte(story))
	check(t, err)
	scan := bufio.NewScanner(stream.Body)
	for scan.Scan() {
		if strings.HasPrefix(scan.Text(), "data: ") {
			break
		}
	}
	ev := parse[service.Event](t, []byte(strings.TrimPrefix(scan.Text(), "data: ")))
	if ev.Type != "book:imported" || ev.BookID != b.ID {
		t.Fatal(ev)
	}
	f.request(t, "POST", api+"sync", "", "", 204, "Authorization", "Bearer fixture")
	backend := replica.NoctuaServerBackend{BaseURL: f.URL, Token: "fixture"}
	device := replica.NewEngine(backend, replica.Options{})
	ops, err := device.PullOps(ctx)
	check(t, err)
	if len(ops) < 3 {
		t.Fatal(ops)
	}
	data, err := device.EnsureBlob(ctx, b.Files[0].SHA256)
	check(t, err)
	if string(data) != story {
		t.Fatal("blob mismatch")
	}
	hash, err := device.PutBlob(ctx, []byte("another device"))
	check(t, err)
	check(t, backend.Delete(ctx, "blobs/"+hash))
}

func TestLimitsOriginsAndPathImports(t *testing.T) {
	root := t.TempDir()
	check(t, os.WriteFile(filepath.Join(root, "Lamp.txt"), []byte(story), 0600))
	f := setup(t, server.ServerConfig{ImportDir: root, MaxRequestBytes: 1024, AllowedOrigins: []string{"https://web.example"}}, assist.ChatClient{})
	f.request(t, "OPTIONS", api+"books", "", "", 204, "Origin", "https://web.example")
	f.request(t, "GET", api+"books", "", "", 403, "Origin", "https://denied.test")
	f.call(t, "POST", "books/import", strings.Repeat("x", 1025), 413)
	f.call(t, "POST", "books/import", `{"path":"../outside.txt"}`, 403)
	f.call(t, "POST", "books/import", `{"path":"Lamp.txt"}`, 201)
	f.call(t, "POST", "books/import", `{"url":"http://127.0.0.1/"}`, 400)
	f.call(t, "POST", "books/import", `{"path":"Lamp.txt"}{}`, 400)
	f.request(t, "GET", "/api/sync/objects", "", "", 401)
	cfg := parse[model.SourceConfig](t, f.call(t, "POST", "sources", `{"kind":"opds","name":"Test","base_url":"https://feed.example/opds"}`, 201))
	f.call(t, "DELETE", "sources?id="+cfg.ID, "", 204)
	f.call(t, "POST", "sources/import-legado", `[{"bookSourceName":"Fixture","bookSourceUrl":"https://source.test"}]`, 200)
	if rows := parse[[]model.SourceConfig](t, f.call(t, "GET", "sources", "", 200)); len(rows) != 1 || rows[0].Kind != "rule" {
		t.Fatal(rows)
	}
}

func TestCoverFromEPUB(t *testing.T) {
	f := setup(t, server.ServerConfig{}, assist.ChatClient{})
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{22, 66, 99, 255})
	var cover bytes.Buffer
	check(t, png.Encode(&cover, img))
	path := filepath.Join(t.TempDir(), "Paper.epub")
	check(t, format.WriteEPUB(&model.BookIR{Title: "Paper", CoverData: cover.Bytes(), Chapters: []model.IRChapter{{Title: "Light"}}}, path))
	payload, err := json.Marshal(map[string]string{"path": path})
	check(t, err)
	b := parse[model.Book](t, f.call(t, "POST", "books/import", string(payload), 201))
	if b.AmbientColor != "#164263" {
		t.Fatal(b.AmbientColor)
	}
	download := f.call(t, "GET", fmt.Sprintf("books/%s/cover", b.ID), "", 200)
	if !bytes.Equal(download, cover.Bytes()) {
		t.Fatal("wrong cover")
	}
}

func TestStaticAppCanLoadBeforeAuthorization(t *testing.T) {
	web := t.TempDir()
	check(t, os.WriteFile(filepath.Join(web, "index.html"), []byte("Noctua"), 0600))
	f := setup(t, server.ServerConfig{WebDir: web, Token: "fixture"}, assist.ChatClient{})
	if string(f.request(t, "GET", "/", "", "", 200)) != "Noctua" {
		t.Fatal("static site unavailable")
	}
	for _, path := range []string{api + "books", "/opds", "/opds/v2", "/api/sync/objects"} {
		f.request(t, "GET", path, "", "", 401)
	}
}
