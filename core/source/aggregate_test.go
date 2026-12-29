package source

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/heartleo/zlib/core/model"
)

type stubAuthErr struct{ msg string }

func (e *stubAuthErr) Error() string      { return e.msg }
func (e *stubAuthErr) AuthRequired() bool { return true }

type mockProvider struct {
	id         string
	name       string
	kind       model.SourceKind
	discoverFn func(ctx context.Context, category string, page int) ([]model.SourceBook, error)
	searchFn   func(ctx context.Context, query string, page int) ([]model.SourceBook, error)
	cats       []model.SourceCategory
}

func (p *mockProvider) ID() string             { return p.id }
func (p *mockProvider) Kind() model.SourceKind { return p.kind }
func (p *mockProvider) Name() string           { return p.name }
func (p *mockProvider) Categories(context.Context) ([]model.SourceCategory, error) {
	return p.cats, nil
}
func (p *mockProvider) Discover(ctx context.Context, category string, page int) ([]model.SourceBook, error) {
	if p.discoverFn != nil {
		return p.discoverFn(ctx, category, page)
	}
	return nil, nil
}
func (p *mockProvider) Search(ctx context.Context, query string, page int) ([]model.SourceBook, error) {
	if p.searchFn != nil {
		return p.searchFn(ctx, query, page)
	}
	return nil, nil
}
func (p *mockProvider) GetDetail(context.Context, string) (model.SourceBook, error) {
	return model.SourceBook{}, ErrNotFound
}
func (p *mockProvider) GetTOC(context.Context, string) ([]model.Chapter, error) {
	return nil, ErrAcquisitionOnly
}
func (p *mockProvider) GetContent(context.Context, string) (string, error) {
	return "", ErrAcquisitionOnly
}

func TestSourceConfigShowOnHome(t *testing.T) {
	var cfg model.SourceConfig
	if !cfg.ShowOnHome() {
		t.Fatal("empty ConfigJSON must default ShowOnHome to true")
	}

	cfg.ConfigJSON = `{"bookSourceName":"Fixture","customOrder":3,"nested":{"a":1}}`
	if !cfg.ShowOnHome() {
		t.Fatal("omitted show_on_home must default to true")
	}

	cfg.SetShowOnHome(false)
	if cfg.ShowOnHome() {
		t.Fatal("expected ShowOnHome false after SetShowOnHome(false)")
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(cfg.ConfigJSON), &obj); err != nil {
		t.Fatalf("ConfigJSON not valid JSON: %v", err)
	}
	if obj["bookSourceName"] != "Fixture" || obj["show_on_home"] != false {
		t.Fatalf("existing keys lost or flag not stored: %s", cfg.ConfigJSON)
	}

	cfg.SetShowOnHome(true)
	if !cfg.ShowOnHome() {
		t.Fatal("expected ShowOnHome true after SetShowOnHome(true)")
	}

	cfg.ConfigJSON = "not-json"
	if !cfg.ShowOnHome() {
		t.Fatal("malformed JSON should fall back to true")
	}
	cfg.SetShowOnHome(false)
	if cfg.ShowOnHome() {
		t.Fatal("expected malformed JSON to be replaced cleanly")
	}
}

func TestDeduplicateBooksISBN(t *testing.T) {
	books := []model.SourceBook{
		{
			SourceID: "src-a", SourceName: "A", BookURL: "a/1",
			Title: "Three Body", Authors: []string{"Cixin Liu"},
			ISBN: "ISBN-13: 978-7-5366-9293-0", Format: "txt",
		},
		{
			SourceID: "src-b", SourceName: "B", BookURL: "b/1",
			Title: "三体", Authors: []string{"刘慈欣"},
			ISBN: "7-5366-9293-5", Format: "epub",
			CoverURL: "https://covers.example/1.jpg", Description: "Sci-fi classic",
		},
		{
			SourceID: "src-c", SourceName: "C", BookURL: "c/2",
			Title: "Different Book", Authors: []string{"Other Author"},
			ISBN: "978-0-306-40615-7", Format: "epub",
		},
	}

	merged := DeduplicateBooks(books)
	if len(merged) != 2 {
		t.Fatalf("want 2 merged books, got %d: %+v", len(merged), merged)
	}
	if merged[0].Key != "9787536692930" {
		t.Fatalf("unexpected canonical ISBN key: %q", merged[0].Key)
	}
	if merged[0].Primary.SourceID != "src-b" {
		t.Fatalf("expected richer epub/cover/desc edition to be Primary, got %+v", merged[0].Primary)
	}
	if len(merged[0].Sources) != 2 {
		t.Fatalf("expected 2 sources in group, got %d", len(merged[0].Sources))
	}
	if merged[1].Key != "9780306406157" {
		t.Fatalf("unexpected second ISBN key: %q", merged[1].Key)
	}
}

func TestDeduplicateBooksCJKTitleAuthorAndPrimary(t *testing.T) {
	books := []model.SourceBook{
		{
			SourceID: "src-1", BookURL: "u/1",
			Title: "三體", Authors: []string{"劉慈欣"},
			Format: "pdf",
		},
		{
			SourceID: "src-1", BookURL: "u/1", // duplicate (source_id, book_url)
			Title: "三体", Authors: []string{"刘慈欣"},
			Format: "pdf",
		},
		{
			SourceID: "src-2", BookURL: "u/2",
			Title: "  三体  ", Authors: []string{"刘慈欣"},
			CoverURL: "https://covers.example/santi.jpg",
			Description: "Earth-Trisolaris",
			Format: "epub",
		},
		{
			SourceID: "src-1", BookURL: "u/1984-a",
			Title: "１９８４", Authors: []string{"George Orwell"},
			Format: "txt",
		},
		{
			SourceID: "src-2", BookURL: "u/1984-b",
			Title: "1984", Authors: []string{"george orwell"},
			CoverURL: "https://covers.example/1984.jpg",
			Format: "epub",
		},
		{
			SourceID: "src-3", BookURL: "u/other",
			Title: "1984", Authors: []string{"Another Writer"},
			Format: "epub",
		},
	}

	merged := DeduplicateBooks(books)
	if len(merged) != 3 {
		t.Fatalf("want 3 merged books, got %d: %+v", len(merged), merged)
	}
	// Stable first-seen order: 三体, then 1984 (Orwell), then 1984 (Another Writer)
	if merged[0].Key != "三体|刘慈欣" {
		t.Fatalf("unexpected CJK key: %q", merged[0].Key)
	}
	if merged[0].Primary.SourceID != "src-2" || len(merged[0].Sources) != 2 {
		t.Fatalf("expected primary src-2 and 2 deduped sources, got primary=%s sources=%d", merged[0].Primary.SourceID, len(merged[0].Sources))
	}
	if merged[1].Key != "1984|georgeorwell" {
		t.Fatalf("numeric title should not be stripped, got key %q", merged[1].Key)
	}
	if merged[1].Primary.SourceID != "src-2" || len(merged[1].Sources) != 2 {
		t.Fatalf("unexpected 1984 merge: %+v", merged[1])
	}
	if merged[2].Key != "1984|anotherwriter" {
		t.Fatalf("different author should stay distinct: %q", merged[2].Key)
	}
}

func TestDiscoverAggregatedTimeoutIsolationAndSwimlanes(t *testing.T) {
	m := NewManager()

	fast := &mockProvider{
		id: "fast", name: "Fast Catalog", kind: model.SourceKindOPDS,
		discoverFn: func(ctx context.Context, category string, page int) ([]model.SourceBook, error) {
			return []model.SourceBook{
				{BookURL: "fast/1", Title: "Shared Book", Authors: []string{"Alice"}, Format: "txt"},
				{BookURL: "fast/2", Title: "Fast Only", Authors: []string{"Bob"}, Format: "epub"},
			}, nil
		},
	}
	peer := &mockProvider{
		id: "peer", name: "Peer Plugin", kind: model.SourceKindPlugin,
		discoverFn: func(ctx context.Context, category string, page int) ([]model.SourceBook, error) {
			return []model.SourceBook{
				{
					BookURL: "peer/1", Title: "Shared Book", Authors: []string{"Alice"},
					CoverURL: "https://covers.example/shared.jpg", Description: "Rich edition", Format: "epub",
				},
			}, nil
		},
	}
	slow := &mockProvider{
		id: "slow", name: "Hanging Source", kind: model.SourceKindRSS,
		discoverFn: func(ctx context.Context, category string, page int) ([]model.SourceBook, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
	}
	locked := &mockProvider{
		id: "locked", name: "Locked Plugin", kind: model.SourceKindPlugin,
		discoverFn: func(ctx context.Context, category string, page int) ([]model.SourceBook, error) {
			return nil, &stubAuthErr{msg: "sign in required"}
		},
	}
	disabled := &mockProvider{
		id: "disabled", name: "Disabled", kind: model.SourceKindRSS,
		discoverFn: func(ctx context.Context, category string, page int) ([]model.SourceBook, error) {
			t.Error("disabled provider should not be queried")
			return nil, nil
		},
	}

	for _, reg := range []struct {
		p       Provider
		enabled bool
	}{
		{fast, true}, {peer, true}, {slow, true}, {locked, true}, {disabled, false},
	} {
		if err := m.Register(reg.p, reg.enabled); err != nil {
			t.Fatal(err)
		}
	}

	if got := len(m.Providers(true)); got != 4 {
		t.Fatalf("Providers(true) = %d, want 4", got)
	}
	if got := len(m.Providers(false)); got != 5 {
		t.Fatalf("Providers(false) = %d, want 5", got)
	}

	start := time.Now()
	res := m.DiscoverAggregated(t.Context(), []string{"peer", "fast", "slow", "locked", "disabled"}, "科幻", 1, 80*time.Millisecond)
	elapsed := time.Since(start)
	if elapsed > time.Second {
		t.Fatalf("slow source stalled DiscoverAggregated for %v", elapsed)
	}

	// Order follows explicit sourceIDs (disabled excluded)
	var laneIDs []string
	for _, lane := range res.Swimlanes {
		laneIDs = append(laneIDs, lane.SourceID)
	}
	if !slices.Equal(laneIDs, []string{"peer", "fast", "slow", "locked"}) {
		t.Fatalf("unexpected swimlane order: %v", laneIDs)
	}
	if len(res.Merged) != 2 {
		t.Fatalf("want 2 deduplicated books, got %d: %+v", len(res.Merged), res.Merged)
	}
	if res.Merged[0].Primary.SourceID != "peer" || len(res.Merged[0].Sources) != 2 {
		t.Fatalf("expected peer primary with 2 sources, got %+v", res.Merged[0])
	}
	if res.Errors["slow"] == "" {
		t.Fatalf("expected timeout error for slow source, got %+v", res.Errors)
	}
	if !res.Swimlanes[3].NeedsAuth || res.Errors["locked"] == "" {
		t.Fatalf("expected NeedsAuth on locked swimlane, got %+v", res.Swimlanes[3])
	}

	// Non-nil empty slice selects zero sources (distinct from nil = all enabled).
	empty := m.DiscoverAggregated(t.Context(), []string{}, "", 1, 80*time.Millisecond)
	if len(empty.Swimlanes) != 0 || len(empty.Merged) != 0 {
		t.Fatalf("expected empty result for empty sourceIDs, got %+v", empty)
	}
}

func TestSearchMergedMultiSource(t *testing.T) {
	m := NewManager()
	_ = m.Register(&mockProvider{
		id: "s1", name: "Source One", kind: model.SourceKindPlugin,
		searchFn: func(ctx context.Context, query string, page int) ([]model.SourceBook, error) {
			return []model.SourceBook{
				{BookURL: "1", Title: "Dune", Authors: []string{"Frank Herbert"}, ISBN: "978-0-441-17271-9", Format: "epub", CoverURL: "https://covers.example/dune.jpg"},
			}, nil
		},
	}, true)
	_ = m.Register(&mockProvider{
		id: "s2", name: "Source Two", kind: model.SourceKindOPDS,
		searchFn: func(ctx context.Context, query string, page int) ([]model.SourceBook, error) {
			return []model.SourceBook{
				{BookURL: "2", Title: "Dune (Paperback)", Authors: []string{"Frank Herbert"}, ISBN: "9780441172719", Format: "txt"},
			}, nil
		},
	}, true)
	_ = m.Register(&mockProvider{
		id: "broken", name: "Broken", kind: model.SourceKindRSS,
		searchFn: func(ctx context.Context, query string, page int) ([]model.SourceBook, error) {
			return nil, errors.New("upstream 502")
		},
	}, true)

	res := m.SearchMerged(t.Context(), "Dune", 1, 200*time.Millisecond)
	if len(res.Merged) != 1 || len(res.Merged[0].Sources) != 2 || res.Merged[0].Primary.SourceID != "s1" {
		t.Fatalf("unexpected merged search result: %+v", res.Merged)
	}
	if res.Errors["broken"] == "" {
		t.Fatalf("expected broken error captured, got %+v", res.Errors)
	}
}
