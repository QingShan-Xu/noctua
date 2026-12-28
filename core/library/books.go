package library

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/internal/metasource"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

type BookFilter struct {
	Status                                   model.BookStatus
	CollectionID, Format, Author, Tag, Query string
	Limit, Offset                            int
}

func normalize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			return -1
		}
		return r
	}, cases.Fold().String(norm.NFKC.String(s)))
}
func keys(b *model.Book) (isbn, title, author string) {
	isbn = metasource.NormalizeISBN(b.ISBN)
	if isbn == "" {
		isbn = normalize(b.ISBN)
	}
	title = normalize(b.Title)
	var names []string
	for _, s := range b.Authors {
		if n := normalize(s); n != "" {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return isbn, title, strings.Join(slices.Compact(names), "\n")
}

// Correlated aggregates keep a page of books and its relations in one snapshot,
// without a files × collections cross product or follow-up queries per book.
const selectBook = `SELECT b.id,b.title,b.sort_title,b.authors_json,b.publisher,b.published_at,
 b.languages_json,b.tags_json,b.series,b.series_index,b.isbn,b.description,b.rating,b.status,
 b.cover_hash,b.ambient_color,b.custom_meta_json,b.created_at,b.updated_at,b.deleted_at,
 (SELECT json_group_array(json_object('id',f.id,'book_id',f.book_id,'format',f.format,
 'sha256',f.sha256,'file_size',f.file_size,'local_path',f.local_path,'remote_key',f.remote_key,
 'source_id',coalesce(f.source_id,''),'source_book_url',f.source_book_url,
 'is_primary',json(iif(f.is_primary,'true','false')),'added_at',f.added_at)
 ORDER BY f.is_primary DESC,f.added_at,f.id) FROM book_files f WHERE f.book_id=b.id),
 (SELECT json_group_array(collection_id ORDER BY collection_id) FROM book_collections WHERE book_id=b.id),
 coalesce((SELECT json_object('book_id',book_id,'device_id',device_id,'locator',json(locator_json),
 'percent',percent,'updated_at',updated_at) FROM reading_progress WHERE book_id=b.id),'null')
 FROM books b `

func scanBook(r scanner) (model.Book, error) {
	var b model.Book
	err := r.Scan(&b.ID, &b.Title, &b.SortTitle, jsonField{&b.Authors}, &b.Publisher, &b.PublishedAt,
		jsonField{&b.Languages}, jsonField{&b.Tags}, &b.Series, &b.SeriesIndex, &b.ISBN, &b.Description, &b.Rating, &b.Status,
		&b.CoverHash, &b.AmbientColor, jsonField{&b.CustomMeta}, &b.CreatedAt, &b.UpdatedAt, &b.DeletedAt,
		jsonField{&b.Files}, jsonField{&b.Collections}, jsonField{&b.Progress})
	return b, err
}

func getBook(db queryer, id string) (*model.Book, error) {
	return one(db, scanBook, selectBook+"WHERE b.id=? AND b.deleted_at=0", id)
}
func (s *Store) GetBook(id string) (*model.Book, error) { return getBook(s.db, id) }

func (s *Store) ListBooks(filter BookFilter) ([]model.Book, error) {
	q := selectBook + "WHERE b.deleted_at=0"
	args := []any{}
	add := func(cond string, val string) {
		if val != "" {
			q += " AND " + cond
			args = append(args, val)
		}
	}
	add("b.status=?", string(filter.Status))
	add("b.id IN (SELECT book_id FROM book_collections WHERE collection_id=?)", filter.CollectionID)
	add("b.id IN (SELECT book_id FROM book_files WHERE format=?)", strings.ToUpper(strings.TrimPrefix(filter.Format, ".")))
	add("EXISTS(SELECT 1 FROM json_each(b.authors_json) WHERE value=? COLLATE NOCASE)", filter.Author)
	add("EXISTS(SELECT 1 FROM json_each(b.tags_json) WHERE value=? COLLATE NOCASE)", filter.Tag)
	if filter.Query != "" {
		cond, v := match("books_fts", "title,authors,tags,series,isbn,publisher,description", filter.Query)
		add("b.rowid IN (SELECT rowid FROM books_fts WHERE "+cond+")", v)
	}
	q += " ORDER BY coalesce(nullif(b.sort_title,''),b.title) COLLATE NOCASE,b.id LIMIT ? OFFSET ?"
	return list(s.db, scanBook, q, append(args, bound(filter.Limit), max(0, filter.Offset))...)
}
func (s *Store) ListReadingNow(limit int) ([]model.Book, error) {
	return list(s.db, scanBook, selectBook+`LEFT JOIN reading_progress p ON p.book_id=b.id
 WHERE b.status='reading' AND b.deleted_at=0 ORDER BY coalesce(p.updated_at,b.updated_at) DESC,b.id LIMIT ?`, bound(limit))
}

// SaveBook writes metadata only. Files, collections and progress have their own mutations.
func (s *Store) SaveBook(b *model.Book) error {
	if b == nil {
		return errors.New("nil book")
	}
	return s.write(context.Background(), func(tx *sql.Tx) error {
		if b.ID != "" {
			before, err := getBook(tx, b.ID)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if before != nil {
				if err := rememberClears(tx, before, b); err != nil {
					return err
				}
			}
		}
		return s.saveBook(tx, b)
	})
}

// Empty fields can mean either missing metadata or an explicit user edit.
// Remember only transitions from a known value to an empty one.
type clearedFields struct {
	Publisher, PublishedAt, Description, ISBN, Authors, Languages, Tags, Series, Cover bool
}

func cleared(tx *sql.Tx, id string) (clearedFields, error) {
	var fields clearedFields
	err := tx.QueryRow("SELECT cleared_json FROM books WHERE id=?", id).Scan(jsonField{&fields})
	return fields, err
}

func rememberClears(tx *sql.Tx, old, b *model.Book) error {
	c, err := cleared(tx, b.ID)
	if err != nil {
		return err
	}
	prev := c
	c.Publisher = (c.Publisher || old.Publisher != "") && b.Publisher == ""
	c.PublishedAt = (c.PublishedAt || old.PublishedAt != "") && b.PublishedAt == ""
	c.Description = (c.Description || old.Description != "") && b.Description == ""
	c.ISBN = (c.ISBN || old.ISBN != "") && b.ISBN == ""
	c.Authors = (c.Authors || len(old.Authors) > 0) && len(b.Authors) == 0
	c.Languages = (c.Languages || len(old.Languages) > 0) && len(b.Languages) == 0
	c.Tags = (c.Tags || len(old.Tags) > 0) && len(b.Tags) == 0
	c.Series = (c.Series || old.Series != "") && b.Series == ""
	c.Cover = (c.Cover || old.CoverHash != "") && b.CoverHash == ""
	if c != prev {
		_, err = tx.Exec("UPDATE books SET cleared_json=? WHERE id=?", jsonField{c}, b.ID)
	}
	return err
}

func (s *Store) saveBook(tx *sql.Tx, b *model.Book) error {
	defaults(&b.ID, &b.CreatedAt)
	b.Title = strings.TrimSpace(b.Title)
	if b.Status == "" {
		b.Status = model.BookStatusUnread
	}
	b.UpdatedAt = now()
	if b.DeletedAt != 0 {
		return errors.New("cannot save a deleted book")
	}
	isbn, title, author := keys(b)
	err := tx.QueryRow(`INSERT INTO books(id,title,sort_title,authors_json,publisher,published_at,languages_json,tags_json,
 series,series_index,isbn,description,rating,status,cover_hash,ambient_color,custom_meta_json,created_at,updated_at,deleted_at,
 isbn_key,title_key,author_key) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,0,?,?,?)
 ON CONFLICT(id) DO UPDATE SET title=excluded.title,sort_title=excluded.sort_title,authors_json=excluded.authors_json,
 publisher=excluded.publisher,published_at=excluded.published_at,languages_json=excluded.languages_json,tags_json=excluded.tags_json,
 series=excluded.series,series_index=excluded.series_index,isbn=excluded.isbn,description=excluded.description,rating=excluded.rating,
 status=excluded.status,cover_hash=excluded.cover_hash,ambient_color=excluded.ambient_color,custom_meta_json=excluded.custom_meta_json,
 updated_at=excluded.updated_at,isbn_key=excluded.isbn_key,title_key=excluded.title_key,author_key=excluded.author_key
 WHERE books.deleted_at=0 RETURNING created_at`,
		b.ID, b.Title, b.SortTitle, jsonField{b.Authors}, b.Publisher, b.PublishedAt, jsonField{b.Languages}, jsonField{b.Tags}, b.Series,
		b.SeriesIndex, b.ISBN, b.Description, b.Rating, b.Status, b.CoverHash, b.AmbientColor, jsonField{b.CustomMeta}, b.CreatedAt, b.UpdatedAt,
		isbn, title, author).Scan(&b.CreatedAt)
	if err != nil {
		return err
	}
	clean := *b
	clean.Files = nil
	clean.Progress = nil
	clean.Collections = nil
	return s.record(tx, "book", b.ID, clean)
}

func (s *Store) DeleteBook(id string) error {
	return s.write(context.Background(), func(tx *sql.Tx) error {
		if err := changed(tx.Exec("DELETE FROM books WHERE id=?", id)); err != nil {
			return err
		}
		return s.record(tx, "book", id, nil)
	})
}

// match always treats input as text, never as user-supplied FTS syntax.
func match(table, columns, query string) (string, string) {
	q := strings.TrimSpace(query)
	if utf8.RuneCountInString(q) < 3 {
		fields := table + "." + strings.ReplaceAll(columns, ",", "||char(10)||"+table+".")
		return "instr(lower(" + fields + "),lower(?))>0", q
	}
	return table + " MATCH ?", `"` + strings.ReplaceAll(q, `"`, `""`) + `"`
}

func (s *Store) SearchBooks(query string, limit int) ([]model.Book, error) {
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	cond, v := match("books_fts", "title,authors,tags,series,isbn,publisher,description", query)
	return list(s.db, scanBook, selectBook+"JOIN books_fts ON books_fts.rowid=b.rowid WHERE "+cond+" ORDER BY books_fts.rank,b.title,b.id LIMIT ?", v, bound(limit))
}
