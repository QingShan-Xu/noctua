package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/heartleo/zlib/core/library"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/purify"
	"github.com/heartleo/zlib/core/reader"
	"github.com/heartleo/zlib/core/source"
)

const homeSourceMetaTimeout = 2 * time.Second

func (a *App) provider(s model.SourceConfig) (source.Provider, error) {
	u, err := url.Parse(s.BaseURL)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, source.ErrUnsafeURL
	}
	switch s.Kind {
	case model.SourceKindOPDS:
		return source.NewOPDSProvider(s, a.http), nil
	case model.SourceKindRSS:
		return source.NewRSSProvider(s, a.http), nil
	case model.SourceKindRule:
		return source.NewRuleProvider(s, a.http)
	}
	return nil, errors.New("unsupported provider")
}

func (a *App) SaveSource(s *model.SourceConfig) error {
	a.sourceMu.Lock()
	defer a.sourceMu.Unlock()
	if s == nil {
		return errors.New("missing source")
	}
	if s.ID == "" {
		s.ID = model.NewID()
	}
	if _, err := a.Plugins.Get(s.ID); err == nil {
		return errors.New("ID reserved by a plugin")
	}
	p, err := a.provider(*s)
	if err != nil {
		return err
	}
	if err = a.Store.SaveSource(s); err != nil {
		return err
	}
	return a.Sources.Register(p, s.Enabled)
}

func (a *App) DeleteSource(id string) error {
	a.sourceMu.Lock()
	defer a.sourceMu.Unlock()
	if _, err := a.Plugins.Get(id); err == nil {
		return errors.New("manage this source through plugins")
	}
	if err := a.Store.DeleteSource(id); err != nil {
		return err
	}
	a.Sources.Unregister(id)
	a.events.emit(Event{Type: "source:updated", ID: id})
	return nil
}

func (a *App) SetSourceShowOnHome(id string, show bool) (model.SourceConfig, error) {
	a.sourceMu.Lock()
	defer a.sourceMu.Unlock()
	cfg, err := a.Store.GetSource(id)
	if err != nil {
		return model.SourceConfig{}, err
	}
	cfg.SetShowOnHome(show)
	if err := a.Store.SaveSource(cfg); err != nil {
		return model.SourceConfig{}, err
	}
	a.events.emit(Event{Type: "source:updated", ID: id})
	return *cfg, nil
}

func (a *App) homeSourceDescriptors() []model.HomeSourceInfo {
	var items []model.HomeSourceInfo
	if a.Plugins != nil {
		for _, p := range a.Plugins.List() {
			if !p.Enabled || !slices.Contains(p.Manifest.Capabilities, model.PluginCapContentSource) {
				continue
			}
			if _, ok := a.Sources.EnabledProvider(p.Manifest.ID); !ok {
				continue
			}
			items = append(items, model.HomeSourceInfo{
				ID:         p.Manifest.ID,
				Name:       p.Manifest.Name,
				Kind:       model.SourceKindPlugin,
				Enabled:    true,
				ShowOnHome: p.ShowOnHome,
				Priority:   0,
			})
		}
	}
	if configs, err := a.Store.ListSources(); err == nil {
		for _, cfg := range configs {
			if !cfg.Enabled {
				continue
			}
			if _, ok := a.Sources.EnabledProvider(cfg.ID); !ok {
				continue
			}
			items = append(items, model.HomeSourceInfo{
				ID:         cfg.ID,
				Name:       cfg.Name,
				Kind:       cfg.Kind,
				Enabled:    true,
				ShowOnHome: cfg.ShowOnHome(),
				Priority:   cfg.Priority,
			})
		}
	}
	slices.SortFunc(items, func(x, y model.HomeSourceInfo) int {
		if c := cmp.Compare(y.Priority, x.Priority); c != 0 {
			return c
		}
		if c := cmp.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)); c != 0 {
			return c
		}
		if c := cmp.Compare(x.Name, y.Name); c != 0 {
			return c
		}
		return cmp.Compare(x.ID, y.ID)
	})
	if items == nil {
		return []model.HomeSourceInfo{}
	}
	return items
}

// ListHomeSources returns all enabled content sources sorted by Priority desc,
// Name asc, with Charts and Categories populated under a short per-source timeout.
func (a *App) ListHomeSources(ctx context.Context) []model.HomeSourceInfo {
	items := a.homeSourceDescriptors()
	if len(items) == 0 || ctx.Err() != nil {
		return items
	}
	var wg sync.WaitGroup
	for i := range items {
		prov, ok := a.Sources.EnabledProvider(items[i].ID)
		if !ok {
			continue
		}
		wg.Go(func() {
			sctx, cancel := context.WithTimeout(ctx, homeSourceMetaTimeout)
			defer cancel()
			type meta struct {
				charts []model.SourceChart
				cats   []model.SourceCategory
			}
			ch := make(chan meta, 1)
			go func() {
				var m meta
				if cp, ok := prov.(source.ChartProvider); ok {
					if charts, err := cp.Charts(sctx); err == nil && len(charts) > 0 {
						m.charts = charts
					}
				}
				if cats, err := prov.Categories(sctx); err == nil && len(cats) > 0 {
					m.cats = cats
				}
				ch <- m
			}()
			select {
			case m := <-ch:
				items[i].Charts = m.charts
				items[i].Categories = m.cats
			case <-sctx.Done():
			}
		})
	}
	wg.Wait()
	return items
}

// DiscoverSourceChart queries a specific chart and optional category on a single
// enabled source, falling back gracefully when the source is not a ChartProvider.
func (a *App) DiscoverSourceChart(ctx context.Context, sourceID, chartID, category string, page int) ([]model.SourceBook, error) {
	p, ok := a.Sources.EnabledProvider(sourceID)
	if !ok {
		return nil, source.ErrNotFound
	}
	page = max(1, page)
	if cp, ok := p.(source.ChartProvider); ok {
		return cp.Chart(ctx, chartID, category, page)
	}
	if category != "" {
		return source.DiscoverCategory(ctx, p, category, page)
	}
	if chartID != "" {
		if cats, err := p.Categories(ctx); err == nil {
			for _, c := range cats {
				if c.URL == chartID || c.Name == chartID || c.Standard == chartID {
					return p.Discover(ctx, c.URL, page)
				}
			}
		}
	}
	return p.Discover(ctx, "", page)
}

// DiscoverHomeAggregated queries only enabled sources whose ShowOnHome flag is true.
func (a *App) DiscoverHomeAggregated(ctx context.Context, category string, page int) (source.AggregateResult, error) {
	page = max(1, page)
	if err := ctx.Err(); err != nil {
		return source.AggregateResult{
			Category:  category,
			Page:      page,
			Merged:    []model.MergedBook{},
			Swimlanes: []source.SourceSwimlane{},
		}, err
	}
	items := a.homeSourceDescriptors()
	visibleIDs := make([]string, 0, len(items))
	for _, item := range items {
		if item.ShowOnHome {
			visibleIDs = append(visibleIDs, item.ID)
		}
	}
	res := a.Sources.DiscoverAggregated(ctx, visibleIDs, category, page, source.DefaultPerSourceTimeout)
	return res, ctx.Err()
}

// SearchAllSources queries all enabled sources (regardless of ShowOnHome)
// with per-source timeout isolation and returns deduplicated MergedBooks.
func (a *App) SearchAllSources(ctx context.Context, query string, page int) ([]model.MergedBook, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	res := a.Sources.SearchMerged(ctx, query, page, source.DefaultPerSourceTimeout)
	return res.Merged, ctx.Err()
}

func (a *App) ImportLegado(data []byte) ([]model.SourceConfig, error) {
	configs, err := source.ImportLegado(data)
	if err != nil {
		return nil, err
	}
	for i := range configs {
		if err = a.SaveSource(&configs[i]); err != nil {
			return nil, err
		}
	}
	return configs, nil
}

// SwitchSource aligns a chapter by title and numbering before fetching it.
// A mismatch leaves the caller's previous locator untouched.
func (a *App) SwitchSource(ctx context.Context, target model.SourceBook, title string, loc model.Locator) (model.Locator, string, error) {
	p, ok := a.Sources.Provider(target.SourceID)
	if !ok {
		return loc, "", source.ErrNotFound
	}
	if p.Kind() != model.SourceKindPlugin {
		cfg, err := a.Store.GetSource(target.SourceID)
		if err != nil {
			return loc, "", err
		}
		if !cfg.Enabled {
			return loc, "", source.ErrNotFound
		}
	}
	ref := target.TOCURL
	if ref == "" {
		ref = target.BookURL
	}
	toc, err := p.GetTOC(ctx, ref)
	if err != nil {
		return loc, "", err
	}
	i := source.MatchChapterIndex(title, toc)
	if i < 0 {
		return loc, "", source.ErrNotFound
	}
	body, err := a.Sources.GetContent(ctx, target.SourceID, toc[i].Href)
	if err != nil {
		return loc, "", err
	}
	loc.ChapterIndex, loc.ChapterHref, loc.EPUBCFI = toc[i].ChapterIndex, toc[i].Href, ""
	rules, err := a.Store.ListPurifyRules()
	if err != nil {
		return loc, "", err
	}
	body = purify.NewEngine(rules).Apply(body, purify.ApplyOptions{SourceID: target.SourceID, BookID: toc[i].BookID}).Text
	chapter := model.IRChapter{Index: loc.ChapterIndex, Href: loc.ChapterHref, Blocks: []model.IRBlock{{Kind: model.IRBlockParagraph, Text: body}}}
	_, loc.CharOffset, _ = reader.ResolveLocator([]model.IRChapter{chapter}, loc)
	loc.Progression = float64(loc.CharOffset) / float64(max(1, utf8.RuneCountInString(body)))
	return loc, body, nil
}

func (a *App) OmniSearch(ctx context.Context, query, activeBookID string) ([]model.OmniSearchHit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	query = strings.TrimSpace(query)
	hits := []model.OmniSearchHit{}
	if query != "" {
		books, err := a.Store.SearchBooks(query, 20)
		if err != nil {
			return nil, err
		}
		for _, b := range books {
			hits = append(hits, model.OmniSearchHit{Kind: "book", ID: b.ID, BookID: b.ID, Title: b.Title, Subtitle: strings.Join(b.Authors, ", "), Score: 1})
		}
		passages, err := a.Store.SearchPassages(query, activeBookID, 40)
		if err != nil {
			return nil, err
		}
		for _, p := range passages {
			hits = append(hits, model.OmniSearchHit{Kind: "passage", ID: fmt.Sprintf("%s/%d", p.BookID, p.ChapterIndex), BookID: p.BookID, Title: p.ChapterTitle, Snippet: p.Snippet, Locator: &p.Locator, Score: 0.9})
		}
		notes, err := a.Store.ListAnnotations(library.AnnotationFilter{Query: query, BookID: activeBookID, Limit: 20})
		if err != nil {
			return nil, err
		}
		for _, n := range notes {
			hits = append(hits, model.OmniSearchHit{Kind: "annotation", ID: n.ID, BookID: n.BookID, Title: n.BookTitle, Snippet: strings.TrimSpace(n.SelectedText + " " + n.NoteMarkdown), Locator: &n.Locator, Score: 0.8})
		}
		if a.externalSearch {
			// An unavailable catalogue must not hide successful local matches.
			remote, _ := a.Sources.Search(ctx, query, 1)
			for _, b := range remote[:min(30, len(remote))] {
				hits = append(hits, model.OmniSearchHit{Kind: "source_book", ID: b.BookURL, Title: b.Title, Subtitle: b.SourceName, Snippet: strings.Join(b.Authors, ", "), Score: 0.7})
			}
		}
	}
	for _, cmd := range []struct{ id, title string }{{"import", "Import book"}, {"paper", "Change paper"}, {"export", "Export notes"}, {"studio", "Open Studio"}} {
		if strings.Contains(strings.ToLower(cmd.title), strings.ToLower(query)) {
			hits = append(hits, model.OmniSearchHit{Kind: "command", ID: cmd.id, Title: cmd.title, Score: 0.6})
		}
	}
	if activeBookID != "" {
		hits = append(hits, model.OmniSearchHit{Kind: "ai_ask", ID: "ask", BookID: activeBookID, Title: "Ask this book", Subtitle: query, Score: 0.5})
	}
	return hits, ctx.Err()
}
