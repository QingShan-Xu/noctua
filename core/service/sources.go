package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/heartleo/zlib/core/library"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/purify"
	"github.com/heartleo/zlib/core/reader"
	"github.com/heartleo/zlib/core/source"
)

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
	return nil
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
