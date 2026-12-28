package library

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/heartleo/zlib/core/format"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/internal/ebookmeta"
	"github.com/heartleo/zlib/internal/metasource"
)

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func opened(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "reader #1?"))
	must(t, err)
	t.Cleanup(func() { must(t, s.Close()) })
	return s
}
func fixture(t *testing.T, dir, name, text string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	must(t, os.MkdirAll(filepath.Dir(p), 0700))
	must(t, os.WriteFile(p, []byte(text), 0600))
	return p
}
func newBook(t *testing.T, s *Store) *model.Book {
	t.Helper()
	b := &model.Book{Title: "Night crossing", Authors: []string{"Test"}, Tags: []string{"sea"}}
	must(t, s.SaveBook(b))
	return b
}

func TestSchemaReopenAndSync(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	must(t, err)
	var wal string
	must(t, s.db.QueryRow("PRAGMA journal_mode").Scan(&wal))
	if wal != "wal" {
		t.Fatalf("journal mode %s", wal)
	}
	for _, name := range strings.Fields("books book_files collections book_collections sources chapters reading_progress annotations reading_sessions purify_rules sync_oplog ai_context books_fts content_fts schema_migrations") {
		var n int
		must(t, s.db.QueryRow("SELECT count(*) FROM "+name).Scan(&n))
	}
	b := newBook(t, s)
	device := s.DeviceID()
	ops, err := s.PendingSyncOps(10)
	must(t, err)
	if len(ops) != 1 || ops[0].EntityID != b.ID || ops[0].OpKind != model.SyncOpUpsert {
		t.Fatalf("%+v", ops)
	}
	must(t, s.Close())
	s, err = Open(dir)
	must(t, err)
	defer s.Close()
	if s.DeviceID() != device {
		t.Fatal("device changed")
	}
	op := model.SyncOp{EntityID: b.ID, EntityType: "book", OpKind: model.SyncOpUpsert, PayloadJSON: "{}"}
	must(t, s.AppendSyncOp(&op))
	got, err := s.ListSyncOps(ops[0].HLCTS, 5)
	must(t, err)
	if len(got) != 1 || got[0].OpID != op.OpID || got[0].HLCTS <= ops[0].HLCTS {
		t.Fatalf("%+v", got)
	}
	if s.MarkSynced([]string{op.OpID, "missing"}) == nil {
		t.Fatal("partial receipt accepted")
	}
	pending, err := s.PendingSyncOps(0)
	must(t, err)
	if len(pending) != 2 {
		t.Fatal("receipt was not rolled back")
	}
	must(t, s.MarkSynced([]string{op.OpID, ops[0].OpID}))
	pending, err = s.PendingSyncOps(0)
	must(t, err)
	if len(pending) != 0 {
		t.Fatal("still pending")
	}
	must(t, s.DeleteBook(b.ID))
	if _, err = s.GetBook(b.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("deleted book: %v", err)
	}
	got, err = s.ListSyncOps(op.HLCTS, 0)
	must(t, err)
	if len(got) != 1 || got[0].OpKind != model.SyncOpDelete {
		t.Fatalf("missing tombstone %+v", got)
	}
}

func TestTXTToEPUBImportFTS(t *testing.T) {
	dir := t.TempDir()
	src := fixture(t, dir, "月下航行.txt", "第一章 出发\n夜色笼罩了海面。\n\n第二章 抵达\n远方的灯塔照亮了归途。\n")
	dst := filepath.Join(dir, "月下航行.epub")
	s := opened(t)
	start := time.Now()
	must(t, format.ConvertToEPUB(src, dst))
	convert := time.Since(start)
	start = time.Now()
	b, err := s.ImportFile(t.Context(), dst, ImportOptions{})
	must(t, err)
	elapsed := time.Since(start)
	ch, err := s.ListChapters(b.ID)
	must(t, err)
	if len(ch) != 2 {
		t.Fatalf("chapters %+v", ch)
	}
	start = time.Now()
	books, err := s.SearchBooks("月下航行", 10)
	must(t, err)
	hits, err := s.SearchPassages("灯塔照亮", b.ID, 10)
	must(t, err)
	search := time.Since(start)
	if len(books) != 1 || books[0].ID != b.ID || len(hits) != 1 || hits[0].ChapterIndex != 1 || hits[0].ChapterTitle != "第二章 抵达" || !strings.Contains(hits[0].Snippet, "灯塔照亮了归途") || hits[0].Locator.CharOffset != 10 {
		t.Fatalf("books=%+v hits=%+v", books, hits)
	}
	t.Logf("TXT -> EPUB -> SQLite FTS5: chapters=%d books=%d passages=%d chapter_index=%d offset=%d snippet=%q", len(ch), len(books), len(hits), hits[0].ChapterIndex, hits[0].Locator.CharOffset, hits[0].Snippet)
	t.Logf("convert=%s import+index=%s book+passage_search=%s", convert, elapsed, search)
	hits, err = s.SearchPassages("灯塔", "", 5)
	must(t, err)
	if len(hits) != 1 {
		t.Fatal("short search missed")
	}
	b, err = s.ImportFile(t.Context(), src, ImportOptions{})
	must(t, err)
	if len(b.Files) != 2 || b.Files[0].Format != "EPUB" || !b.Files[0].IsPrimary || b.Files[1].Format != "TXT" || b.Files[1].IsPrimary {
		t.Fatalf("%+v", b.Files)
	}
}

func TestConcurrentDedupAndAggregation(t *testing.T) {
	s := opened(t)
	dir := t.TempDir()
	text := "Chapter 1\nA single passage."
	src := fixture(t, dir, "raw.txt", text)
	opts := ImportOptions{Title: "Test—BOOK", Authors: []string{"T. Test"}, ISBN: "0-306-40615-2"}
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if _, err := s.ImportFile(t.Context(), src, opts); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	books, err := s.ListBooks(BookFilter{})
	must(t, err)
	if len(books) != 1 || len(books[0].Files) != 1 {
		t.Fatalf("duplicates %+v", books)
	}
	f := books[0].Files[0]
	data, err := os.ReadFile(f.LocalPath)
	must(t, err)
	if string(data) != text || f.SHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) {
		t.Fatal("wrong blob")
	}
	for _, tc := range []struct {
		file, body string
		opt        ImportOptions
	}{
		{"test.md", "# Other\nBody", ImportOptions{Title: "ＴＥＳＴ book", Authors: []string{"t test"}}},
		{"copy.html", "<p>Other text</p>", ImportOptions{Title: "Other", ISBN: "9780306406157"}},
	} {
		b, err := s.ImportFile(t.Context(), fixture(t, dir, tc.file, tc.body), tc.opt)
		must(t, err)
		if b.ID != books[0].ID {
			t.Fatal("duplicate logical title")
		}
	}
	other, err := s.ImportFile(t.Context(), fixture(t, dir, "other.txt", "distinct"), ImportOptions{Title: opts.Title, Authors: []string{"Another"}})
	must(t, err)
	if other.ID == books[0].ID {
		t.Fatal("distinct author merged")
	}
	books, err = s.ListBooks(BookFilter{Format: "md", Author: "T. Test"})
	must(t, err)
	if len(books) != 1 || len(books[0].Files) != 3 {
		t.Fatalf("%+v", books)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = s.ImportFile(ctx, src, opts); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	ops, err := s.ListSyncOps("", 0)
	must(t, err)
	for _, op := range ops {
		if strings.Contains(op.PayloadJSON, s.dir) {
			t.Fatal("local path in sync payload")
		}
	}
}

func TestAmbientCover(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 20, 20))
	for y := range 20 {
		for x := range 20 {
			img.Set(x, y, color.RGBA{0x3A, 0x5F, 0x7D, 255})
		}
	}
	img.Set(2, 4, color.White)
	var buf bytes.Buffer
	must(t, png.Encode(&buf, img))
	data := bytes.Clone(buf.Bytes())
	if c := AmbientColor(data); c != "#3A5F7D" {
		t.Fatalf("dominant color %s", c)
	}
	buf.Reset()
	must(t, gif.Encode(&buf, img, nil))
	if len(AmbientColor(buf.Bytes())) != 7 {
		t.Fatal("GIF")
	}
	buf.Reset()
	must(t, jpeg.Encode(&buf, img, nil))
	if len(AmbientColor(buf.Bytes())) != 7 {
		t.Fatal("JPEG")
	}
	if AmbientColor([]byte("bad")) != "" {
		t.Fatal("invalid cover accepted")
	}
	s := opened(t)
	dst := filepath.Join(t.TempDir(), "art.epub")
	must(t, format.WriteEPUB(&model.BookIR{Title: "Art", CoverData: data, Chapters: []model.IRChapter{{Title: "Test"}}}, dst))
	b, err := s.ImportFile(t.Context(), dst, ImportOptions{})
	must(t, err)
	cover, err := os.ReadFile(s.CoverPath(b.CoverHash))
	must(t, err)
	if b.AmbientColor != "#3A5F7D" || !bytes.Equal(cover, data) {
		t.Fatal("cover store mismatch")
	}
}

type catalogue struct{ during func() }

func (c catalogue) Name() string { return "fixture" }
func (c catalogue) Identify(ctx context.Context, q metasource.Query) ([]metasource.Candidate, error) {
	if c.during != nil {
		c.during()
	}
	return []metasource.Candidate{{Title: q.Title, Authors: q.Authors, Publisher: "Provider", Description: "Provider text", Tags: []string{"catalogue"}, Languages: []string{"en"}, EditionLevel: true, Identifiers: []ebookmeta.Identifier{{Scheme: "isbn", Value: "9780306406157"}}}}, ctx.Err()
}
func TestEnrichPreservesEdits(t *testing.T) {
	s := opened(t)
	b := newBook(t, s)
	provider := catalogue{during: func() {
		b.Publisher = "Edited"
		if err := s.SaveBook(b); err != nil {
			t.Error(err)
		}
	}}
	got, err := s.EnrichMetadata(t.Context(), b.ID, EnrichConfig{Sources: []metasource.Source{provider}})
	must(t, err)
	if got.Publisher != "Edited" || !slices.Equal(got.Tags, b.Tags) || got.Description != "Provider text" || got.ISBN != "9780306406157" {
		t.Fatalf("%+v", got)
	}
	got.Description = ""
	got.Tags = nil
	must(t, s.SaveBook(got))
	got, err = s.EnrichMetadata(t.Context(), b.ID, EnrichConfig{Sources: []metasource.Source{catalogue{}}})
	must(t, err)
	if got.Description != "" || len(got.Tags) != 0 {
		t.Fatal("enrichment replaced explicitly cleared fields")
	}
}

func TestChaptersAndSearch(t *testing.T) {
	s := opened(t)
	b := newBook(t, s)
	for _, q := range []string{"crossing", "sea", "es"} {
		books, err := s.SearchBooks(q, 5)
		must(t, err)
		if len(books) != 1 {
			t.Fatalf("query %s: %+v", q, books)
		}
	}
	b.Title = "Morning"
	must(t, s.SaveBook(b))
	books, err := s.SearchBooks("crossing", 5)
	must(t, err)
	if len(books) != 0 {
		t.Fatal("stale title")
	}
	books, err = s.ListBooks(BookFilter{Tag: "sea", Query: "Morning"})
	must(t, err)
	if len(books) != 1 {
		t.Fatal("filtered title")
	}
	ir := &model.BookIR{Chapters: []model.IRChapter{
		{Index: 6, Title: "Earlier", Blocks: []model.IRBlock{{Kind: "paragraph", Text: "Nothing here"}}},
		{Index: 9, Title: "Later", Href: "last.xhtml", Blocks: []model.IRBlock{{Kind: "paragraph", Text: strings.Repeat("水", 90) + `A "rare" phrase`}}},
	}}
	must(t, s.IndexBookContent(b.ID, ir))
	ir.Chapters[1].Index = 6
	if s.IndexBookContent(b.ID, ir) == nil {
		t.Fatal("duplicate index accepted")
	}
	hits, err := s.SearchPassages(`"rare"`, b.ID, 1)
	must(t, err)
	if len(hits) != 1 || hits[0].ChapterIndex != 9 || hits[0].Locator.CharOffset != 92 || !strings.Contains(hits[0].Snippet, "rare") {
		t.Fatalf("rollback or snippet failure %+v", hits)
	}
	ch, err := s.GetChapter(b.ID, 9)
	must(t, err)
	ch.Title = "New"
	must(t, s.SaveChapter(ch))
	hits, err = s.SearchPassages("phrase", b.ID, 5)
	must(t, err)
	if len(hits) != 1 || hits[0].ChapterTitle != "New" {
		t.Fatalf("stale title %+v", hits)
	}
	must(t, s.DeleteChapter(b.ID, 9))
	hits, err = s.SearchPassages("rare", "", 5)
	must(t, err)
	if len(hits) != 0 {
		t.Fatal("stale passage")
	}
}

func TestReadingAndAnnotations(t *testing.T) {
	s := opened(t)
	b := newBook(t, s)
	p := &model.ReadingProgress{BookID: b.ID, Percent: 35, Locator: model.Locator{ChapterIndex: 1, TotalProgression: .35, Quote: &model.QuoteAnchor{Exact: "Test"}}}
	must(t, s.SaveReadingProgress(p))
	got, err := s.GetReadingProgress(b.ID)
	must(t, err)
	if got.Locator.Quote.Exact != "Test" || got.DeviceID != s.DeviceID() {
		t.Fatalf("%+v", got)
	}
	current, err := s.ListReadingNow(5)
	must(t, err)
	if len(current) != 1 || current[0].Progress.Percent != 35 || current[0].Status != model.BookStatusReading {
		t.Fatalf("%+v", current)
	}
	a := &model.Annotation{BookID: b.ID, Kind: model.AnnotationHighlight, Locator: p.Locator, EndLocator: &model.Locator{ChapterIndex: 1, CharOffset: 12}, SelectedText: "after the rain", NoteMarkdown: "shoreline", Tags: []string{"trip"}}
	must(t, s.SaveAnnotation(a))
	a.NoteMarkdown = "harbour"
	must(t, s.SaveAnnotation(a))
	saved, err := s.GetAnnotation(a.ID)
	must(t, err)
	if saved.BookTitle != b.Title || saved.EndLocator.CharOffset != 12 || !slices.Equal(saved.BookAuthors, b.Authors) {
		t.Fatalf("%+v", saved)
	}
	notes, err := s.ListAnnotations(AnnotationFilter{BookID: b.ID, Query: "harbour", Kind: a.Kind, Tag: "trip"})
	must(t, err)
	if len(notes) != 1 {
		t.Fatalf("%+v", notes)
	}
	notes, err = s.ListAnnotations(AnnotationFilter{Query: "shoreline"})
	must(t, err)
	if len(notes) > 0 {
		t.Fatal("stale annotation")
	}
	session := &model.ReadingSession{BookID: b.ID, StartedAt: time.Now().UnixMilli(), DurationSec: 75, WordsRead: 48}
	must(t, s.SaveReadingSession(session))
	session.DurationSec = 120
	must(t, s.SaveReadingSession(session))
	read, err := s.GetReadingSession(session.ID)
	must(t, err)
	if read.DurationSec != 120 {
		t.Fatal("duration")
	}
	old := time.Now().AddDate(0, 0, -14).Unix()
	other := &model.ReadingSession{BookID: b.ID, StartedAt: old, EndedAt: old + 90}
	must(t, s.SaveReadingSession(other))
	sessions, err := s.ListReadingSessions(b.ID, 10)
	must(t, err)
	if len(sessions) != 2 {
		t.Fatal("missing session")
	}
	stats, err := s.ComputeStats()
	must(t, err)
	if stats.TotalSeconds != 210 || stats.TodaySeconds != 120 || stats.WeekSeconds != 120 || stats.BooksReading != 1 || stats.AnnotationCount != 1 || len(stats.DailyHeatmap) != 2 {
		t.Fatalf("%+v", stats)
	}
	p.Percent = 101
	if s.SaveReadingProgress(p) == nil {
		t.Fatal("accepted invalid progress")
	}
	p.Percent = 100
	must(t, s.SaveReadingProgress(p))
	must(t, s.DeleteAnnotation(a.ID))
	must(t, s.DeleteReadingSession(session.ID))
	must(t, s.DeleteReadingProgress(b.ID))
	stats, err = s.ComputeStats()
	must(t, err)
	if stats.BooksFinished != 1 || stats.TotalSeconds != 90 || stats.AnnotationCount != 0 {
		t.Fatalf("%+v", stats)
	}
	if _, err = s.GetAnnotation(a.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("deleted annotation visible")
	}
}

func TestCollectionsSourcesRulesAndAI(t *testing.T) {
	s := opened(t)
	b := newBook(t, s)
	shelf := &model.Collection{Name: "Shelf"}
	must(t, s.SaveCollection(shelf))
	nested := &model.Collection{Name: "Child", ParentID: shelf.ID}
	must(t, s.SaveCollection(nested))
	shelf.ParentID = nested.ID
	if s.SaveCollection(shelf) == nil {
		t.Fatal("allowed cycle")
	}
	must(t, s.AddToCollection(b.ID, nested.ID))
	must(t, s.AddToCollection(b.ID, nested.ID))
	c, err := s.GetCollection(nested.ID)
	must(t, err)
	if c.BookCount != 1 {
		t.Fatal("wrong count")
	}
	collections, err := s.ListCollections()
	must(t, err)
	if len(collections) != 2 {
		t.Fatal("missing collections")
	}
	books, err := s.ListBooks(BookFilter{CollectionID: nested.ID})
	must(t, err)
	if len(books) != 1 || !slices.Equal(books[0].Collections, []string{nested.ID}) {
		t.Fatalf("%+v", books)
	}
	must(t, s.RemoveFromCollection(b.ID, nested.ID))
	must(t, s.DeleteCollection(shelf.ID))
	c, err = s.GetCollection(nested.ID)
	must(t, err)
	if c.ParentID != "" || c.BookCount != 0 {
		t.Fatalf("%+v", c)
	}
	src := &model.SourceConfig{Kind: model.SourceKindRSS, Name: "Feed", BaseURL: "https://books.example/feed", ConfigJSON: `{"local":"fixture"}`}
	must(t, s.SaveSource(src))
	src.Enabled = true
	must(t, s.SaveSource(src))
	sources, err := s.ListSources()
	must(t, err)
	if len(sources) != 1 || !sources[0].Enabled {
		t.Fatal("source update")
	}
	got, err := s.GetSource(src.ID)
	must(t, err)
	if got.ConfigJSON != src.ConfigJSON {
		t.Fatal("source config lost")
	}
	ops, err := s.PendingSyncOps(0)
	must(t, err)
	for _, op := range ops {
		if op.EntityType == "source" && strings.Contains(op.PayloadJSON, "fixture") {
			t.Fatal("provider configuration in oplog")
		}
	}
	must(t, s.DeleteSource(src.ID))
	rule := &model.PurifyRule{Name: "Test", Pattern: "[", IsRegex: true}
	if s.SavePurifyRule(rule) == nil {
		t.Fatal("accepted invalid regex")
	}
	rule.Pattern = "test"
	must(t, s.SavePurifyRule(rule))
	rule.Replacement = "new"
	must(t, s.SavePurifyRule(rule))
	gotRule, err := s.GetPurifyRule(rule.ID)
	must(t, err)
	if gotRule.Replacement != "new" {
		t.Fatal("rule update")
	}
	rules, err := s.ListPurifyRules()
	must(t, err)
	if len(rules) != 1 {
		t.Fatal("missing rule")
	}
	must(t, s.DeletePurifyRule(rule.ID))
	v := &model.AIContext{BookID: b.ID, UpToChapter: 2, Summary: "Before", Characters: []model.CharacterCard{{Name: "Test", FirstAppearance: 1}}}
	must(t, s.SaveAIContext(v))
	v.UpToChapter = 9
	v.Summary = "After"
	must(t, s.SaveAIContext(v))
	if _, err = s.GetAIContext(b.ID, 1); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("future snapshot exposed")
	}
	ai, err := s.GetAIContext(b.ID, 5)
	must(t, err)
	if ai.Summary != "Before" || len(ai.Characters) != 1 {
		t.Fatalf("%+v", ai)
	}
	contexts, err := s.ListAIContexts(b.ID)
	must(t, err)
	if len(contexts) != 2 {
		t.Fatal("missing contexts")
	}
	must(t, s.DeleteAIContext(b.ID, 9))
}

func TestLegacyMigration(t *testing.T) {
	dir := t.TempDir()
	s := opened(t)
	fixture(t, dir, ".env", "ZLIB_DOWNLOAD_DIR=older\n")
	fixture(t, dir, "desktop.json", `{"download_dir":"desktop-downloads","library_dirs":["extra","library"]}`)
	fixture(t, dir, "desktop-downloads/four.txt", "fourth")
	fixture(t, dir, "extra/five.txt", "fifth")
	p := fixture(t, dir, "downloads/nested/book.txt", "unchanged")
	before, err := os.Stat(p)
	must(t, err)
	fixture(t, dir, "library/book.md", "# Second\nbook")
	fixture(t, dir, "older/third.html", "<h1>Third</h1><p>text</p>")
	fixture(t, dir, "older/ignore.json", "{}")
	fixture(t, dir, "older/failure.epub", "corrupt")
	report, err := s.MigrateLegacyZLibConfig(dir)
	if err == nil || report.Imported != 5 || report.Failed != 1 {
		t.Fatalf("report=%+v error=%v", report, err)
	}
	report, err = s.MigrateLegacyZLibConfig(dir)
	if err == nil || report.Duplicates != 5 || report.Imported != 0 {
		t.Fatalf("report=%+v error=%v", report, err)
	}
	after, err := os.Stat(p)
	must(t, err)
	data, err := os.ReadFile(p)
	must(t, err)
	if string(data) != "unchanged" || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("migration touched source")
	}
}
