package source

import (
	"cmp"
	"container/list"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/purify"
	"golang.org/x/text/width"
)

type registration struct {
	provider Provider
	enabled  bool
}

type chapterKey struct {
	source *registration
	href   string
}

type cacheEntry struct {
	key     chapterKey
	content string
	err     error
	ready   chan struct{}
	element *list.Element
}

// Manager's zero value is usable. Re-registering an ID invalidates both its
// cache and in-flight cache writes, even if chapter URLs remain identical.
type Manager struct {
	mu       sync.Mutex
	sources  map[string]*registration
	chapters map[chapterKey]*cacheEntry
	recent   list.List
	bytes    int
}

func NewManager() *Manager { return &Manager{} }

func (m *Manager) Register(p Provider, enabled bool) error {
	if p == nil || p.ID() == "" {
		return errors.New("source: missing provider ID")
	}
	id := p.ID()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sources == nil {
		m.sources = make(map[string]*registration)
	}
	m.remove(id)
	m.sources[id] = &registration{p, enabled}
	return nil
}

func (m *Manager) remove(id string) {
	old := m.sources[id]
	delete(m.sources, id)
	for k, v := range m.chapters {
		if k.source == old {
			m.evict(v)
		}
	}
}

func (m *Manager) Unregister(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.remove(id)
}

func (m *Manager) SetEnabled(id string, enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sources[id]
	if s == nil {
		return ErrNotFound
	}
	s.enabled = enabled
	return nil
}

func (m *Manager) Provider(id string) (Provider, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sources[id]
	if s == nil {
		return nil, false
	}
	return s.provider, true
}

// EnabledProvider returns the registered provider for id only if it is enabled.
func (m *Manager) EnabledProvider(id string) (Provider, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sources[id]
	if s == nil || !s.enabled {
		return nil, false
	}
	return s.provider, true
}

// Providers returns registered providers in stable ID order.
func (m *Manager) Providers(onlyEnabled bool) []Provider {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Provider, 0, len(m.sources))
	for _, s := range m.sources {
		if onlyEnabled && !s.enabled {
			continue
		}
		out = append(out, s.provider)
	}
	slices.SortFunc(out, func(a, b Provider) int { return cmp.Compare(a.ID(), b.ID()) })
	return out
}

func parallel(ctx context.Context, n int, work func(int) error) error {
	errs := make([]error, n)
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(n, 6) {
		wg.Go(func() {
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				errs[i] = work(i)
			}
		})
	}
queue:
	for i := range n {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break queue
		}
	}
	close(jobs)
	wg.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return errors.Join(errs...)
}

// Search returns successful results in stable source order alongside any
// errors. No provider code runs under the registry lock.
func (m *Manager) Search(ctx context.Context, q string, page int) ([]model.SourceBook, error) {
	providers := m.Providers(true)
	results := make([][]model.SourceBook, len(providers))
	err := parallel(ctx, len(providers), func(i int) error {
		books, err := providers[i].Search(ctx, q, page)
		if err != nil {
			return fmt.Errorf("source %s: %w", providers[i].ID(), err)
		}
		results[i] = books
		return nil
	})
	return slices.Concat(results...), err
}

func (m *Manager) evict(e *cacheEntry) {
	delete(m.chapters, e.key)
	if e.element != nil {
		m.recent.Remove(e.element)
		m.bytes -= len(e.content) + len(e.key.href)
	}
}

func (m *Manager) GetContent(ctx context.Context, sourceID, href string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	m.mu.Lock()
	s := m.sources[sourceID]
	if s == nil || !s.enabled {
		m.mu.Unlock()
		return "", ErrNotFound
	}
	key := chapterKey{s, href}
	if existing := m.chapters[key]; existing != nil {
		if existing.element != nil {
			m.recent.MoveToFront(existing.element)
		}
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-existing.ready:
			return existing.content, existing.err
		}
	}
	if m.chapters == nil {
		m.chapters = make(map[chapterKey]*cacheEntry)
	}
	entry := &cacheEntry{key: key, ready: make(chan struct{})}
	m.chapters[key] = entry
	m.mu.Unlock()
	content, err := s.provider.GetContent(ctx, href)
	m.mu.Lock()
	defer m.mu.Unlock()
	entry.content, entry.err = content, err
	close(entry.ready)
	if m.chapters[key] == entry {
		if err != nil {
			m.evict(entry)
		} else {
			entry.element = m.recent.PushFront(entry)
			m.bytes += len(content) + len(href)
			for m.recent.Len() > 64 || m.bytes > 16<<20 {
				m.evict(m.recent.Back().Value.(*cacheEntry))
			}
		}
	}
	return content, err
}

// Prefetch shares the same in-flight and bounded LRU cache as GetContent.
func (m *Manager) Prefetch(ctx context.Context, id string, chapters []model.Chapter) error {
	return parallel(ctx, len(chapters), func(i int) error {
		_, err := m.GetContent(ctx, id, chapters[i].Href)
		return err
	})
}

var chapterPrefix = regexp.MustCompile(`^(?:第\s*([0-9一二两三四五六七八九十百千万零〇]+)\s*[章回节卷篇]|(?:chapter|ch\.?)\s*([0-9]+)|([0-9]+)(?:[\s.:、-]+|$))`)
var titleCleaner = purify.NewEngine(nil)

func chapterNumber(raw string) string {
	if raw == "" || len(raw) > 48 {
		return ""
	}
	digits := map[rune]int{'〇': 0, '零': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4, '五': 5, '六': 6, '七': 7, '八': 8, '九': 9}
	units := map[rune]int{'十': 10, '百': 100, '千': 1000, '万': 10000}
	var total, part, n int64
	for _, r := range raw {
		switch {
		case r >= '0' && r <= '9':
			n = n*10 + int64(r-'0')
		case r == '万':
			total += (part + n) * 10000
			part, n = 0, 0
		case units[r] != 0:
			part += max(1, n) * int64(units[r])
			n = 0
		default:
			n = n*10 + int64(digits[r])
		}
		if n > 9999999 || part > 9999999 || total > 99999999 {
			return ""
		}
	}
	return strconv.FormatInt(total+part+n, 10)
}

func normalizeTitle(title string) (string, []rune) {
	if len(title) > 2048 {
		title = title[:2048]
	}
	title = strings.ToLower(width.Fold.String(strings.TrimSpace(title)))
	title = titleCleaner.Apply(title, purify.ApplyOptions{Options: purify.Options{Conversion: "t2s", StripInvisible: true}}).Text
	title = strings.TrimLeftFunc(title, func(r rune) bool { return unicode.IsPunct(r) || unicode.IsSpace(r) })
	var num string
	if m := chapterPrefix.FindStringSubmatch(title); m != nil {
		num = chapterNumber(nonempty(m[1:]...))
		title = title[len(m[0]):]
	}
	var text []rune
	for _, r := range title {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			text = append(text, r)
		}
		if len(text) >= 128 {
			break
		}
	}
	return num, text
}

func distance(a, b []rune) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i, x := range a {
		prev := row[0]
		row[0] = i + 1
		for j, y := range b {
			cost := 1
			if x == y {
				cost = 0
			}
			prev, row[j+1] = row[j+1], min(row[j]+1, row[j+1]+1, prev+cost)
		}
	}
	return row[len(b)]
}

// MatchChapterIndex returns a slice position, or -1 when there is no
// credible match. Titles can survive shifted numbering across editions.
func MatchChapterIndex(title string, chapters []model.Chapter) int {
	num, want := normalizeTitle(title)
	best, score := -1, 0.0
	for i, ch := range chapters {
		n, got := normalizeTitle(ch.Title)
		same := num != "" && num == n
		candidate := 0.0
		if len(want) == 0 || len(got) == 0 {
			if same {
				candidate = 0.6
			}
		} else {
			candidate = 1 - float64(distance(want, got))/float64(max(len(want), len(got)))
			if same {
				candidate += 0.2
			}
		}
		if candidate >= 0.6 && candidate > score {
			score, best = candidate, i
		}
	}
	return best
}
