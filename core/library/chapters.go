package library

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/heartleo/zlib/core/model"
)

const chapterSelect = `SELECT book_id,chapter_index,title,href,word_count,cached_hash,level,updated_at FROM chapters `

func scanChapter(r scanner) (model.Chapter, error) {
	var c model.Chapter
	err := r.Scan(&c.BookID, &c.ChapterIndex, &c.Title, &c.Href, &c.WordCount, &c.CachedHash, &c.Level, &c.UpdatedAt)
	return c, err
}
func (s *Store) GetChapter(bookID string, index int) (*model.Chapter, error) {
	return one(s.db, scanChapter, chapterSelect+"WHERE book_id=? AND chapter_index=?", bookID, index)
}
func (s *Store) ListChapters(bookID string) ([]model.Chapter, error) {
	return list(s.db, scanChapter, chapterSelect+"WHERE book_id=? ORDER BY chapter_index", bookID)
}
func putChapter(tx *sql.Tx, c *model.Chapter) error {
	c.UpdatedAt = now()
	_, err := tx.Exec(`INSERT INTO chapters(book_id,chapter_index,title,href,word_count,cached_hash,level,updated_at)
 VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(book_id,chapter_index) DO UPDATE SET title=excluded.title,href=excluded.href,
 word_count=excluded.word_count,cached_hash=excluded.cached_hash,level=excluded.level,updated_at=excluded.updated_at`,
		c.BookID, c.ChapterIndex, c.Title, c.Href, c.WordCount, c.CachedHash, c.Level, c.UpdatedAt)
	return err
}
func (s *Store) SaveChapter(c *model.Chapter) error {
	if c == nil {
		return errors.New("nil chapter")
	}
	return s.write(context.Background(), func(tx *sql.Tx) error {
		return putChapter(tx, c)
	})
}
func (s *Store) DeleteChapter(bookID string, index int) error {
	return changed(s.db.Exec("DELETE FROM chapters WHERE book_id=? AND chapter_index=?", bookID, index))
}

func wordCount(s string) int {
	count := 0
	word := false
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r):
			count++
			word = false
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			if !word {
				count++
			}
			word = true
		default:
			word = false
		}
	}
	return count
}

// IndexBookContent replaces the table of contents and searchable text together.
// Chapter indices are taken from the IR, including non-contiguous source indices.
func (s *Store) IndexBookContent(bookID string, ir *model.BookIR) error {
	if ir == nil || len(ir.Chapters) == 0 {
		return errors.New("no chapters to index")
	}
	return s.write(context.Background(), func(tx *sql.Tx) error { return indexChapters(tx, bookID, ir, true) })
}
func indexChapters(tx *sql.Tx, id string, ir *model.BookIR, full bool) error {
	if _, err := tx.Exec("DELETE FROM chapters WHERE book_id=?", id); err != nil {
		return err
	}
	seen := map[int]bool{}
	for _, c := range ir.Chapters {
		if seen[c.Index] {
			return errors.New("duplicate chapter index")
		}
		seen[c.Index] = true
		var text strings.Builder
		for i, b := range c.Blocks {
			if i != 0 {
				text.WriteByte('\n')
			}
			text.WriteString(b.Text)
		}
		ch := model.Chapter{BookID: id, ChapterIndex: c.Index, Title: c.Title, Href: c.Href, Level: c.Level, WordCount: wordCount(text.String())}
		if err := putChapter(tx, &ch); err != nil {
			return err
		}
		if full && text.Len() > 0 {
			if _, err := tx.Exec(`INSERT INTO content_fts(rowid,book_id,chapter_index,title,href,body)
 SELECT id,book_id,chapter_index,title,href,? FROM chapters WHERE book_id=? AND chapter_index=?`,
				text.String(), id, c.Index); err != nil {
				return err
			}
		}
	}
	return nil
}

type PassageHit struct {
	BookID       string        `json:"book_id"`
	ChapterIndex int           `json:"chapter_index"`
	ChapterTitle string        `json:"chapter_title"`
	Snippet      string        `json:"snippet"`
	Locator      model.Locator `json:"locator"`
}

func (s *Store) SearchPassages(query, bookID string, limit int) ([]PassageHit, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	cond, v := match("content_fts", "body", query)
	q := "SELECT book_id,chapter_index,title,href,body FROM content_fts WHERE " + cond
	args := []any{v}
	if bookID != "" {
		q += " AND book_id=?"
		args = append(args, bookID)
	}
	return list(s.db, func(r scanner) (PassageHit, error) {
		var h PassageHit
		var text string
		if err := r.Scan(&h.BookID, &h.ChapterIndex, &h.ChapterTitle, &h.Locator.ChapterHref, &text); err != nil {
			return h, err
		}
		h.Locator.ChapterIndex = h.ChapterIndex
		folded := strings.ToLower(text)
		i := strings.Index(folded, strings.ToLower(query))
		if i >= 0 {
			h.Locator.CharOffset = utf8.RuneCountInString(folded[:i])
		}
		runes := []rune(text)
		offset := min(len(runes), h.Locator.CharOffset)
		end := min(len(runes), offset+utf8.RuneCountInString(query))
		lo, hi := max(0, offset-36), min(len(runes), end+36)
		h.Snippet = string(runes[lo:hi])
		if lo > 0 {
			h.Snippet = "…" + h.Snippet
		}
		if hi < len(runes) {
			h.Snippet += "…"
		}
		h.Locator.Quote = &model.QuoteAnchor{Exact: string(runes[offset:end]), Prefix: string(runes[max(0, offset-16):offset]), Suffix: string(runes[end:min(len(runes), end+16)])}
		if len(runes) > 0 {
			h.Locator.Progression = float64(offset) / float64(len(runes))
		}
		return h, nil
	}, q+" ORDER BY rank,chapter_index LIMIT ?", append(args, bound(limit))...)
}
