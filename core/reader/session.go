package reader

import (
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/heartleo/zlib/core/model"
)

// Session belongs to the UI thread. The book and returned page slices are
// read-only. Keep only the current chapter and its immediate neighbors cached.
type Session struct {
	book                  *model.BookIR
	prefs                 model.ReaderPreferences
	width, height         float64
	measurer              Measurer
	cache                 map[int][]Page
	before                []int
	chapter, page, offset int
	hud                   bool
}

func NewSession(book *model.BookIR, prefs model.ReaderPreferences, width, height float64, m Measurer) *Session {
	if book == nil {
		book = &model.BookIR{}
	}
	s := &Session{book: book, measurer: m, before: make([]int, len(book.Chapters)+1)}
	for i := range book.Chapters {
		s.before[i+1] = s.before[i] + chapterLength(&book.Chapters[i])
	}
	s.Reflow(prefs, width, height)
	return s
}

func (s *Session) Preferences() model.ReaderPreferences { return s.prefs }
func (s *Session) HUDVisible() bool                     { return s.hud }
func (s *Session) ToggleHUD()                           { s.hud = !s.hud }

func (s *Session) pages(ch int) []Page {
	if ch < 0 || ch >= len(s.book.Chapters) {
		return nil
	}
	if pages, ok := s.cache[ch]; ok {
		return pages
	}
	pages := LayoutChapter(&s.book.Chapters[ch], s.prefs, s.width, s.height, s.measurer)
	s.cache[ch] = pages
	return pages
}

func (s *Session) CurrentPage() (Page, bool) {
	pages := s.pages(s.chapter)
	if len(pages) == 0 {
		return Page{}, false
	}
	return pages[s.page], true
}

// PageCount reports the number of screens in the current chapter.
func (s *Session) PageCount() int { return len(s.pages(s.chapter)) }

// Reflow preserves the reading point, including a point inside a paragraph.
func (s *Session) Reflow(prefs model.ReaderPreferences, width, height float64) {
	s.prefs, s.width, s.height = preferences(prefs), width, height
	s.cache = make(map[int][]Page)
	s.Seek(s.chapter, s.offset)
}

// Seek accepts a chapter slice index and chapter-relative rune offset. In
// scroll mode callers can record the top visible rune with HitTest and Seek.
func (s *Session) Seek(ch, offset int) bool {
	pages := s.pages(ch)
	if len(pages) == 0 {
		return false
	}
	for key := range s.cache {
		if key < ch-1 || key > ch+1 {
			delete(s.cache, key)
		}
	}
	s.chapter, s.hud = ch, false
	s.offset = min(s.before[ch+1]-s.before[ch], max(0, offset))
	s.page = max(0, sort.Search(len(pages), func(i int) bool { return pages[i].StartRune > s.offset })-1)
	return true
}

func (s *Session) turn(delta int) bool {
	ch, index := s.chapter, s.page+delta
	pages := s.pages(ch)
	if len(pages) == 0 {
		return false
	}
	if index < 0 || index >= len(pages) {
		ch += delta
		pages = s.pages(ch)
		if len(pages) == 0 {
			return false
		}
		index = 0
		if delta < 0 {
			index = len(pages) - 1
		}
	}
	return s.Seek(ch, pages[index].StartRune)
}

func (s *Session) NextPage() bool     { return s.turn(1) }
func (s *Session) PreviousPage() bool { return s.turn(-1) }

func (s *Session) locator(start, end int) model.Locator {
	if len(s.book.Chapters) == 0 {
		return model.Locator{}
	}
	return CreateLocator(&s.book.Chapters[s.chapter], start, end, s.before[s.chapter], s.before[len(s.book.Chapters)])
}

func (s *Session) Locator() model.Locator { return s.locator(s.offset, s.offset) }

// Restore moves to a saved locator and reports the resolver's confidence.
func (s *Session) Restore(loc model.Locator) float64 {
	ch, offset, confidence := ResolveLocator(s.book.Chapters, loc)
	if !s.Seek(ch, offset) {
		return 0
	}
	return confidence
}

// Annotate creates a highlight, or a note when markdown is nonempty. The
// caller owns persistence and supplies the logical book ID shared by formats.
func (s *Session) Annotate(bookID string, start, end int, color, markdown string) (model.Annotation, error) {
	if len(s.book.Chapters) == 0 {
		return model.Annotation{}, errors.New("no chapter selected")
	}
	if _, ok := SurfaceFor(s.prefs.Surface).Multiply[color]; !ok {
		return model.Annotation{}, errors.New("unknown highlight color")
	}
	start, end = SnapSelection(ChapterText(&s.book.Chapters[s.chapter]), start, end)
	if start == end {
		return model.Annotation{}, errors.New("empty selection")
	}
	loc, finish := s.locator(start, end), s.locator(end, end)
	kind := model.AnnotationHighlight
	if strings.TrimSpace(markdown) != "" {
		kind = model.AnnotationNote
	}
	now := time.Now()
	mode := "multiply"
	if s.prefs.Surface == model.SurfaceEInk {
		mode = "underline"
	}
	return model.Annotation{ID: model.NewIDAt(now), BookID: bookID, BookTitle: s.book.Title,
		BookAuthors: append([]string(nil), s.book.Authors...), Kind: kind,
		Locator: loc, EndLocator: &finish, SelectedText: loc.Quote.Exact,
		StyleColor: color, StyleMode: mode, NoteMarkdown: markdown,
		CreatedAt: now.UnixMilli(), UpdatedAt: now.UnixMilli()}, nil
}
