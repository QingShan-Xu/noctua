package service_test

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/heartleo/zlib/core/library"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/purify"
	"github.com/heartleo/zlib/core/service"
	"github.com/heartleo/zlib/core/source"
	replica "github.com/heartleo/zlib/core/sync"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func openApp(t *testing.T, cfg service.Config) *service.App {
	t.Helper()
	if cfg.DataDir == "" {
		cfg.DataDir = t.TempDir()
	}
	app, err := service.Open(cfg)
	check(t, err)
	t.Cleanup(func() { check(t, app.Close()) })
	return app
}

const story = "Chapter 1\nAn amber lantern.\nChapter 2\nThe last crossing."

func TestImportReadAndExport(t *testing.T) {
	ctx := t.Context()
	vault := t.TempDir()
	dir := t.TempDir()
	app := openApp(t, service.Config{DataDir: dir, ObsidianDir: vault})
	events, cancel := app.SubscribeEvents()
	defer cancel()
	b, err := app.ImportBytes(ctx, "Light.txt", []byte(story))
	check(t, err)
	if b.Title != "Light" || len(b.Files) != 2 || !b.Files[0].IsPrimary || b.Files[1].Format != "EPUB" || b.AmbientColor == "" {
		t.Fatalf("unexpected book %v", b)
	}
	file := filepath.Join(t.TempDir(), "Copy.txt")
	check(t, os.WriteFile(file, []byte(story), 0600))
	dup, err := app.ImportFile(ctx, file)
	check(t, err)
	if dup.ID != b.ID || len(dup.Files) != 2 {
		t.Fatal("duplicate edition")
	}
	for _, r := range []model.PurifyRule{
		{Scope: model.PurifyScopeBook, ScopeID: b.ID, Pattern: "gold", Replacement: "silver"},
		{Scope: model.PurifyScopeSource, ScopeID: "fixture", Pattern: "red", Replacement: "gold"},
		{Scope: model.PurifyScopeGlobal, Pattern: "amber", Replacement: "red"},
		{Scope: model.PurifyScopeBook, ScopeID: "elsewhere", Pattern: "lantern", Replacement: "wrong"},
	} {
		r.Enabled = true
		check(t, app.Store.SavePurifyRule(&r))
	}
	ch, err := app.GetChapterContent(b.ID, 0, purify.ApplyOptions{SourceID: "fixture"})
	check(t, err)
	if !strings.Contains(ch.Blocks[1].Text, "silver lantern") {
		t.Fatal(ch.Blocks)
	}
	all, err := app.GetBookChapters(b.ID)
	check(t, err)
	if len(all) != 2 || !strings.Contains(all[0].Blocks[1].Text, "red lantern") {
		t.Fatal(all)
	}
	sentences, err := app.Sentences(b.ID, 0)
	check(t, err)
	if len(sentences) < 2 {
		t.Fatal(sentences)
	}
	reader, surface, err := app.OpenReader(b.ID, model.PresetModernSans, model.SurfaceSoftIvory, 500, 800)
	check(t, err)
	if reader.PageCount() == 0 || surface.ID != model.SurfaceSoftIvory {
		t.Fatal("reader")
	}
	n, err := reader.Annotate(b.ID, 10, 24, "sage", "Keep this lantern")
	check(t, err)
	check(t, app.CreateAnnotation(&n))
	n.NoteMarkdown = "Remember the lantern"
	check(t, app.UpdateAnnotation(&n))
	hits, err := app.OmniSearch(ctx, "lantern", b.ID)
	check(t, err)
	for _, kind := range []string{"passage", "annotation", "ai_ask"} {
		if !slices.ContainsFunc(hits, func(h model.OmniSearchHit) bool { return h.Kind == kind }) {
			t.Fatal(hits)
		}
	}
	for _, format := range []string{"markdown", "html", "csv", "txt", "json", "anki"} {
		data, err := app.ExportThoughts(b.ID, format)
		check(t, err)
		if !strings.Contains(string(data), "lantern") || strings.Contains(string(data), dir) {
			t.Fatalf("export %s: %s", format, data)
		}
	}
	vaultFile := filepath.Join(vault, "Noctua-"+b.ID+".md")
	data, err := os.ReadFile(vaultFile)
	check(t, err)
	if !strings.Contains(string(data), "Remember the lantern") {
		t.Fatal(string(data))
	}
	check(t, app.DeleteAnnotation(n.ID))
	data, err = os.ReadFile(vaultFile)
	check(t, err)
	if strings.Contains(string(data), "lantern") {
		t.Fatal("stale vault")
	}
	check(t, app.SaveProgress(&model.ReadingProgress{BookID: b.ID, Percent: 30, Locator: reader.Locator()}))
	check(t, app.RecordReadingSession(&model.ReadingSession{BookID: b.ID, DurationSec: 90}))
	stats, err := app.GetStats()
	check(t, err)
	if stats.TotalSeconds != 90 || stats.BooksReading != 1 || stats.AnnotationCount != 0 {
		t.Fatal(stats)
	}
	ops, err := app.Store.PendingSyncOps(0)
	check(t, err)
	var changes []string
	for _, op := range ops {
		switch op.EntityType {
		case "annotation", "progress", "session":
			changes = append(changes, op.EntityType+"/"+string(op.OpKind))
		}
	}
	if !slices.Equal(changes, []string{"annotation/upsert", "annotation/upsert", "annotation/delete", "progress/upsert", "session/upsert"}) {
		t.Fatal(changes)
	}
	cancel()
	var types []string
	for e := range events {
		types = append(types, e.Type)
	}
	for _, kind := range []string{"book:imported", "annotation:changed", "progress:updated"} {
		if !slices.Contains(types, kind) {
			t.Fatal(types)
		}
	}
}

func TestArticleAndSources(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/feed" {
			io.WriteString(w, `<rss version="2.0"><channel><item><title>Lantern</title><link>/article</link></item></channel></rss>`)
			return
		}
		io.WriteString(w, `<title>Lantern</title><aside>Remove this</aside><article><p>Only the lantern remained.</p></article>`)
	}))
	defer srv.Close()
	cfg := service.Config{DataDir: t.TempDir(), HTTPClient: &source.SafeHTTPClient{AllowLoopbackForTests: true}, ExternalSearch: true}
	app := openApp(t, cfg)
	for range 2 {
		b, err := app.ImportURL(t.Context(), srv.URL+"/article")
		check(t, err)
		if b.Title != "Lantern" || len(b.Files) != 1 || b.Files[0].Format != "EPUB" {
			t.Fatal(b)
		}
	}
	hits, err := app.Store.SearchPassages("remained", "", 10)
	check(t, err)
	if len(hits) != 1 || strings.Contains(hits[0].Snippet, "Remove") {
		t.Fatal(hits)
	}
	src := model.SourceConfig{Kind: model.SourceKindRSS, Name: "Test", BaseURL: srv.URL + "/feed", Enabled: true}
	check(t, app.SaveSource(&src))
	check(t, app.Close())
	app = openApp(t, cfg)
	results, err := app.OmniSearch(t.Context(), "lantern", "")
	check(t, err)
	if !slices.ContainsFunc(results, func(h model.OmniSearchHit) bool { return h.Kind == "source_book" }) {
		t.Fatal(results)
	}
	target := model.SourceBook{SourceID: src.ID, BookURL: srv.URL + "/article"}
	loc, text, err := app.SwitchSource(t.Context(), target, "Lantern", model.Locator{ChapterIndex: 3, Quote: &model.QuoteAnchor{Exact: "lantern"}})
	check(t, err)
	if loc.ChapterIndex != 0 || loc.CharOffset != 9 || text != "Only the lantern remained." {
		t.Fatal(loc, text)
	}
	check(t, app.DeleteSource(src.ID))
	if _, ok := app.Sources.Provider(src.ID); ok {
		t.Fatal("stale registration")
	}
	_, err = app.ImportURL(t.Context(), "file:fixture")
	if !errors.Is(err, source.ErrUnsafeURL) {
		t.Fatal(err)
	}
}

func TestLegacyAndConcurrentImports(t *testing.T) {
	root := t.TempDir()
	check(t, os.Mkdir(filepath.Join(root, "books"), 0700))
	check(t, os.WriteFile(filepath.Join(root, "books", "Legacy.txt"), []byte("A legacy edition."), 0600))
	app := openApp(t, service.Config{LegacyConfigDir: root})
	if app.Migration.Imported != 1 {
		t.Fatal(app.Migration)
	}
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			_, stop := app.SubscribeEvents()
			defer stop()
			_, err := app.ImportBytes(t.Context(), "Light.txt", []byte(story))
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	all, err := app.Store.ListBooks(library.BookFilter{Query: "Light"})
	check(t, err)
	if len(all) != 1 || len(all[0].Files) != 2 {
		t.Fatal(all)
	}
}

func TestMultiBackendSync(t *testing.T) {
	ctx := t.Context()
	one := replica.LocalFolderBackend{Dir: t.TempDir()}
	two := replica.LocalFolderBackend{Dir: t.TempDir()}
	a := openApp(t, service.Config{SyncBackends: []replica.Backend{one, two}})
	b, err := a.ImportBytes(ctx, "Light.txt", []byte(story))
	check(t, err)
	n := model.Annotation{BookID: b.ID, SelectedText: "amber", NoteMarkdown: "first"}
	check(t, a.CreateAnnotation(&n))
	check(t, a.SaveProgress(&model.ReadingProgress{BookID: b.ID, Percent: 45}))
	events, stop := a.SubscribeEvents()
	defer stop()
	check(t, a.Sync(ctx))
	select {
	case e := <-events:
		if e.Type != "sync:completed" {
			t.Fatal(e)
		}
	default:
		t.Fatal("missing event")
	}
	other := openApp(t, service.Config{SyncBackends: []replica.Backend{two}})
	check(t, other.Sync(ctx))
	remote, err := other.Store.GetBook(b.ID)
	check(t, err)
	if remote.Progress.Percent != 45 || len(remote.Files) != 2 || remote.Files[0].LocalPath == b.Files[0].LocalPath {
		t.Fatal(remote)
	}
	hits, err := other.Store.SearchPassages("lantern", b.ID, 10)
	check(t, err)
	if len(hits) != 1 {
		t.Fatal(hits)
	}
	n.NoteMarkdown = "second"
	check(t, other.UpdateAnnotation(&n))
	check(t, other.Sync(ctx))
	check(t, a.Sync(ctx))
	found, err := a.Store.ListAnnotations(library.AnnotationFilter{Query: "second"})
	check(t, err)
	if len(found) != 1 || found[0].ID != n.ID {
		t.Fatal(found)
	}
	check(t, a.DeleteAnnotation(n.ID))
	check(t, a.Sync(ctx))
	check(t, other.Sync(ctx))
	_, err = other.Store.GetAnnotation(n.ID)
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	local, err := a.Store.ListSyncOps("", 0)
	check(t, err)
	mirror := replica.NewEngine(one, replica.Options{})
	ops, err := mirror.PullOps(ctx)
	check(t, err)
	if len(ops) != len(local) {
		t.Fatal("duplicate or missing ops")
	}
	for _, op := range local {
		if op.SyncedAt == 0 {
			t.Fatal("unacknowledged operation")
		}
	}
}

func TestConversionUsesBookIDAfterMetadataEdit(t *testing.T) {
	app := openApp(t, service.Config{})
	one, err := app.ImportBytes(t.Context(), "First.md", []byte("First edition."))
	check(t, err)
	two, err := app.ImportBytes(t.Context(), "Second.md", []byte("Second edition."))
	check(t, err)
	two.Title = one.Title
	check(t, app.Store.SaveBook(two))
	out, err := app.ConvertToEPUB(t.Context(), two.ID)
	check(t, err)
	if out.ID != two.ID || len(out.Files) != 2 {
		t.Fatal("conversion attached to wrong book")
	}
	one, err = app.Store.GetBook(one.ID)
	check(t, err)
	if len(one.Files) != 1 {
		t.Fatal("unrelated book changed")
	}
}

func TestEncryptedSync(t *testing.T) {
	backend := replica.LocalFolderBackend{Dir: t.TempDir()}
	cfg := service.Config{SyncBackends: []replica.Backend{backend}, SyncOptions: replica.Options{Passphrase: []byte("fixture")}}
	a := openApp(t, cfg)
	b, err := a.ImportBytes(t.Context(), "Paper.md", []byte("Amber lantern"))
	check(t, err)
	check(t, a.Sync(t.Context()))
	raw, err := backend.Get(t.Context(), "blobs/"+b.Files[0].SHA256)
	check(t, err)
	if strings.Contains(string(raw), "Amber lantern") {
		t.Fatal("unencrypted asset")
	}
	peer := openApp(t, cfg)
	check(t, peer.Sync(t.Context()))
	got, err := peer.GetBookChapters(b.ID)
	check(t, err)
	if got[0].Blocks[0].Text != "Amber lantern" {
		t.Fatal(got)
	}
}
