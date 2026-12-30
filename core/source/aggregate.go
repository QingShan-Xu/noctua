package source

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/purify"
	"golang.org/x/text/width"
)

// DefaultPerSourceTimeout bounds each provider call inside cross-source
// aggregation and search so one slow source cannot stall other sources.
const DefaultPerSourceTimeout = 4 * time.Second

type authRequiredError interface {
	error
	AuthRequired() bool
}

func isAuthRequired(err error) bool {
	var ae authRequiredError
	return errors.As(err, &ae) && ae.AuthRequired()
}

// SourceSwimlane holds one source's books and status inside an aggregated view.
type SourceSwimlane struct {
	SourceID   string             `json:"source_id"`
	SourceName string             `json:"source_name"`
	Kind       model.SourceKind   `json:"kind"`
	Books      []model.SourceBook `json:"books"`
	NeedsAuth  bool               `json:"needs_auth,omitempty"`
	Error      string             `json:"error,omitempty"`
}

// AggregateResult combines per-source swimlanes with a cross-source deduplicated feed.
type AggregateResult struct {
	Category  string             `json:"category,omitempty"`
	Query     string             `json:"query,omitempty"`
	Page      int                `json:"page"`
	Merged    []model.MergedBook `json:"merged"`
	Swimlanes []SourceSwimlane   `json:"swimlanes"`
	Errors    map[string]string  `json:"errors,omitempty"`
}

func normalizeISBN(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	upper := strings.ToUpper(s)
	for _, prefix := range []string{"ISBN-13", "ISBN13", "ISBN-10", "ISBN10", "ISBN"} {
		if strings.HasPrefix(upper, prefix) {
			s = strings.TrimLeft(s[len(prefix):], ":- ")
			break
		}
	}
	var b strings.Builder
	b.Grow(13)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			b.WriteByte(c)
		case (c == 'x' || c == 'X') && b.Len() == 9:
			b.WriteByte('X')
		}
	}
	out := b.String()
	switch len(out) {
	case 13:
		return out
	case 10:
		if isbn13, ok := isbn10To13(out); ok {
			return isbn13
		}
		return out
	default:
		return ""
	}
}

func isbn10To13(isbn10 string) (string, bool) {
	if len(isbn10) != 10 {
		return "", false
	}
	sum := 0
	for i := 0; i < 9; i++ {
		c := isbn10[i]
		if c < '0' || c > '9' {
			return "", false
		}
		sum += int(c-'0') * (10 - i)
	}
	last := isbn10[9]
	switch {
	case last >= '0' && last <= '9':
		sum += int(last - '0')
	case last == 'X':
		sum += 10
	default:
		return "", false
	}
	if sum%11 != 0 {
		return "", false
	}
	core := "978" + isbn10[:9]
	s13 := 0
	for i := 0; i < 12; i++ {
		d := int(core[i] - '0')
		if i%2 == 1 {
			d *= 3
		}
		s13 += d
	}
	check := (10 - s13%10) % 10
	return core + string(byte('0'+check)), true
}

func normalizeBookText(s string) string {
	if len(s) > 2048 {
		s = s[:2048]
	}
	s = strings.ToLower(width.Fold.String(strings.TrimSpace(s)))
	s = titleCleaner.Apply(s, purify.ApplyOptions{Options: purify.Options{Conversion: "t2s", StripInvisible: true}}).Text
	var text []rune
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			text = append(text, r)
		}
		if len(text) >= 128 {
			break
		}
	}
	return string(text)
}

func firstNormalizedAuthor(authors []string) string {
	for _, a := range authors {
		if norm := normalizeBookText(a); norm != "" {
			return norm
		}
	}
	return ""
}

// CanonicalBookKey computes a cross-source deduplication key for a SourceBook:
// normalized digits-only ISBN-13/ISBN-10 when present, otherwise normalized
// simplified lowercase title + "|" + normalized first author.
func CanonicalBookKey(b model.SourceBook) string {
	if isbn := normalizeISBN(b.ISBN); isbn != "" {
		return isbn
	}
	title := normalizeBookText(b.Title)
	author := firstNormalizedAuthor(b.Authors)
	if title == "" && author == "" {
		return b.SourceID + "|" + b.BookURL
	}
	return title + "|" + author
}

func bookRichnessScore(b model.SourceBook) int {
	score := 0
	if strings.TrimSpace(b.CoverURL) != "" {
		score += 4
	}
	if strings.TrimSpace(b.Description) != "" {
		score += 3
	}
	if strings.Contains(strings.ToLower(strings.TrimSpace(b.Format)), "epub") {
		score += 2
	}
	if normalizeISBN(b.ISBN) != "" {
		score++
	}
	if strings.TrimSpace(b.DownloadURL) != "" {
		score++
	}
	if len(b.Authors) > 0 {
		score++
	}
	return score
}

// DeduplicateBooks merges identical books across multiple sources while
// preserving stable first-seen order and promoting the richest edition as Primary.
func DeduplicateBooks(books []model.SourceBook) []model.MergedBook {
	merged := make([]model.MergedBook, 0, len(books))
	indexByKey := make(map[string]int, len(books))
	seenEditions := make([]map[string]int, 0, len(books))

	for _, b := range books {
		key := CanonicalBookKey(b)
		editionKey := b.SourceID + "\x00" + b.BookURL
		idx, ok := indexByKey[key]
		if !ok {
			idx = len(merged)
			indexByKey[key] = idx
			merged = append(merged, model.MergedBook{
				Key:     key,
				Primary: b,
				Sources: []model.SourceBook{b},
			})
			seenEditions = append(seenEditions, map[string]int{editionKey: 0})
			continue
		}

		entry := &merged[idx]
		editions := seenEditions[idx]
		if pos, dup := editions[editionKey]; dup {
			if bookRichnessScore(b) > bookRichnessScore(entry.Sources[pos]) {
				entry.Sources[pos] = b
			}
		} else {
			editions[editionKey] = len(entry.Sources)
			entry.Sources = append(entry.Sources, b)
		}
		if bookRichnessScore(b) > bookRichnessScore(entry.Primary) {
			entry.Primary = b
		}
	}
	return merged
}

// DiscoverCategory resolves standard category names to native URLs for OPDS
// and Rule providers, and invokes Discover directly on all other providers.
func DiscoverCategory(ctx context.Context, p Provider, category string, page int) ([]model.SourceBook, error) {
	page = max(1, page)
	if category == "" {
		return p.Discover(ctx, "", page)
	}
	switch rp := p.(type) {
	case *RuleProvider:
		if cats, err := rp.Categories(ctx); err == nil {
			for _, c := range cats {
				if c.URL == category || c.Standard == category || c.Name == category {
					return rp.Discover(ctx, c.URL, page)
				}
			}
		}
		if strings.HasPrefix(category, "http://") || strings.HasPrefix(category, "https://") || strings.HasPrefix(category, "/") {
			return rp.Discover(ctx, category, page)
		}
		return []model.SourceBook{}, nil
	case *OPDSProvider:
		if strings.HasPrefix(category, "http://") || strings.HasPrefix(category, "https://") || strings.HasPrefix(category, "/") {
			return rp.Discover(ctx, category, page)
		}
		if cats, err := rp.Categories(ctx); err == nil {
			for _, c := range cats {
				if c.Standard == category || c.Name == category || c.URL == category {
					return rp.Discover(ctx, c.URL, page)
				}
			}
		}
		books, err := rp.Search(ctx, category, page)
		if errors.Is(err, ErrNoSearch) {
			return []model.SourceBook{}, nil
		}
		return books, err
	default:
		return p.Discover(ctx, category, page)
	}
}

func runWithTimeout(ctx context.Context, timeout time.Duration, fn func(context.Context) ([]model.SourceBook, error)) ([]model.SourceBook, error) {
	pctx, cancel := context.WithTimeout(ctx, timeout)
	type callResult struct {
		books []model.SourceBook
		err   error
	}
	ch := make(chan callResult, 1)
	go func() {
		books, err := fn(pctx)
		ch <- callResult{books, err}
	}()
	select {
	case r := <-ch:
		cancel()
		return r.books, r.err
	case <-pctx.Done():
		cancel()
		return nil, pctx.Err()
	}
}

func (m *Manager) selectProviders(sourceIDs []string) []Provider {
	if sourceIDs == nil {
		return m.Providers(true)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Provider, 0, len(sourceIDs))
	seen := make(map[string]bool, len(sourceIDs))
	for _, id := range sourceIDs {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if s := m.sources[id]; s != nil && s.enabled {
			out = append(out, s.provider)
		}
	}
	return out
}

func (m *Manager) runAggregated(
	ctx context.Context,
	providers []Provider,
	perSourceTimeout time.Duration,
	call func(context.Context, Provider) ([]model.SourceBook, error),
) ([]SourceSwimlane, []model.MergedBook, map[string]string) {
	if perSourceTimeout <= 0 {
		perSourceTimeout = DefaultPerSourceTimeout
	}
	swimlanes := make([]SourceSwimlane, len(providers))
	var wg sync.WaitGroup
	for i, p := range providers {
		wg.Go(func() {
			lane := SourceSwimlane{
				SourceID:   p.ID(),
				SourceName: p.Name(),
				Kind:       p.Kind(),
				Books:      []model.SourceBook{},
			}
			books, err := runWithTimeout(ctx, perSourceTimeout, func(pctx context.Context) ([]model.SourceBook, error) {
				return call(pctx, p)
			})
			if err != nil {
				if !errors.Is(err, ErrNoSearch) {
					lane.Error = err.Error()
					lane.NeedsAuth = isAuthRequired(err)
				}
			} else {
				for j := range books {
					if books[j].SourceID == "" {
						books[j].SourceID = p.ID()
					}
					if books[j].SourceName == "" {
						books[j].SourceName = p.Name()
					}
				}
				if len(books) > 0 {
					lane.Books = books
				}
			}
			swimlanes[i] = lane
		})
	}
	wg.Wait()

	var allBooks []model.SourceBook
	var errs map[string]string
	for _, lane := range swimlanes {
		if lane.Error != "" {
			if errs == nil {
				errs = make(map[string]string)
			}
			errs[lane.SourceID] = lane.Error
		}
		allBooks = append(allBooks, lane.Books...)
	}
	return swimlanes, DeduplicateBooks(allBooks), errs
}

// DiscoverAggregated queries the selected enabled sources concurrently with
// per-source timeout isolation. Pass nil sourceIDs to query all enabled sources,
// or an explicit slice (including empty) to restrict to those IDs in order.
func (m *Manager) DiscoverAggregated(ctx context.Context, sourceIDs []string, category string, page int, perSourceTimeout time.Duration) AggregateResult {
	return m.DiscoverAggregatedWeighted(ctx, sourceIDs, nil, category, page, perSourceTimeout)
}

// DiscoverAggregatedWeighted behaves like DiscoverAggregated and ranks the
// merged catalog using weighted chart fusion when weights are provided.
func (m *Manager) DiscoverAggregatedWeighted(ctx context.Context, sourceIDs []string, weights map[string]float64, category string, page int, perSourceTimeout time.Duration) AggregateResult {
	page = max(1, page)
	providers := m.selectProviders(sourceIDs)
	swimlanes, merged, errs := m.runAggregated(ctx, providers, perSourceTimeout, func(pctx context.Context, p Provider) ([]model.SourceBook, error) {
		return DiscoverCategory(pctx, p, category, page)
	})
	if len(weights) > 0 {
		merged = FuseSwimlanes(swimlanes, weights)
	}
	return AggregateResult{
		Category:  category,
		Page:      page,
		Merged:    merged,
		Swimlanes: swimlanes,
		Errors:    errs,
	}
}

// SearchMerged queries all enabled sources concurrently with per-source timeout
// isolation and returns both per-source swimlanes and deduplicated MergedBooks.
func (m *Manager) SearchMerged(ctx context.Context, query string, page int, perSourceTimeout time.Duration) AggregateResult {
	page = max(1, page)
	query = strings.TrimSpace(query)
	if query == "" {
		return AggregateResult{
			Page:      page,
			Merged:    []model.MergedBook{},
			Swimlanes: []SourceSwimlane{},
		}
	}
	providers := m.Providers(true)
	swimlanes, merged, errs := m.runAggregated(ctx, providers, perSourceTimeout, func(pctx context.Context, p Provider) ([]model.SourceBook, error) {
		return p.Search(pctx, query, page)
	})
	return AggregateResult{
		Query:     query,
		Page:      page,
		Merged:    merged,
		Swimlanes: swimlanes,
		Errors:    errs,
	}
}
