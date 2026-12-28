package server

import (
	"encoding/hex"
	"fmt"
	"html"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/heartleo/zlib/core/library"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/purify"
	"github.com/heartleo/zlib/core/reader"
	"github.com/heartleo/zlib/internal/ebookmeta"
)

func (s *api) bookRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/reading-now", func(w http.ResponseWriter, r *http.Request) {
		books, err := s.Store.ListReadingNow(30)
		booksOut(w, books, err)
	})
	m.HandleFunc("GET /api/v1/books", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		offset, _ := strconv.Atoi(q.Get("offset"))
		books, err := s.Store.ListBooks(library.BookFilter{Status: model.BookStatus(q.Get("status")), CollectionID: q.Get("collection_id"), Author: q.Get("author"), Query: q.Get("q"), Tag: q.Get("tag"), Format: q.Get("format"), Limit: limit, Offset: offset})
		booksOut(w, books, err)
	})
	m.HandleFunc("POST /api/v1/books/import", s.importBook)
	m.HandleFunc("GET /api/v1/books/{id}", s.book)
	m.HandleFunc("PATCH /api/v1/books/{id}", s.book)
	m.HandleFunc("DELETE /api/v1/books/{id}", func(w http.ResponseWriter, r *http.Request) { deleted(w, s.Store.DeleteBook(r.PathValue("id"))) })
	m.HandleFunc("GET /api/v1/books/{id}/cover", s.cover)
	m.HandleFunc("GET /api/v1/books/{id}/download", s.download)
	m.HandleFunc("GET /api/v1/books/{id}/chapters", s.chapters)
	m.HandleFunc("GET /api/v1/books/{id}/chapters/{idx}", s.chapter)
	m.HandleFunc("POST /api/v1/books/{id}/convert", func(w http.ResponseWriter, r *http.Request) {
		b, err := s.ConvertToEPUB(r.Context(), r.PathValue("id"))
		if err != nil {
			fail(w, err)
			return
		}
		jsonOut(w, 200, publicBook(b))
	})
	m.HandleFunc("PUT /api/v1/books/{id}/progress", func(w http.ResponseWriter, r *http.Request) {
		var p model.ReadingProgress
		if !decode(w, r, &p) {
			return
		}
		p.BookID = r.PathValue("id")
		err := s.SaveProgress(&p)
		respond(w, p, err)
	})
	m.HandleFunc("POST /api/v1/books/{id}/sessions", func(w http.ResponseWriter, r *http.Request) {
		var v model.ReadingSession
		if !decode(w, r, &v) {
			return
		}
		v.BookID = r.PathValue("id")
		if err := s.RecordReadingSession(&v); err != nil {
			fail(w, err)
			return
		}
		jsonOut(w, 201, v)
	})
	m.HandleFunc("GET /api/v1/stats", func(w http.ResponseWriter, r *http.Request) {
		stats, err := s.GetStats()
		respond(w, stats, err)
	})
	m.HandleFunc("GET /api/v1/search", s.search)
}

func publicBook(b *model.Book) *model.Book {
	for i := range b.Files {
		f := &b.Files[i]
		f.LocalPath, f.RemoteKey, f.SourceBookURL = "", "", ""
	}
	return b
}

func booksOut(w http.ResponseWriter, books []model.Book, err error) {
	for i := range books {
		publicBook(&books[i])
	}
	list(w, books, err)
}

func (s *api) book(w http.ResponseWriter, r *http.Request) {
	b, err := s.Store.GetBook(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	if r.Method == "PATCH" {
		updated := *b
		if !decode(w, r, &updated) {
			return
		}
		updated.ID, updated.CreatedAt, updated.DeletedAt = b.ID, b.CreatedAt, 0
		updated.CoverHash, updated.AmbientColor = b.CoverHash, b.AmbientColor
		if err = s.Store.SaveBook(&updated); err != nil {
			fail(w, err)
			return
		}
		b, err = s.Store.GetBook(b.ID)
		if err != nil {
			fail(w, err)
			return
		}
	}
	jsonOut(w, 200, publicBook(b))
}

func (s *api) importBook(w http.ResponseWriter, r *http.Request) {
	var b *model.Book
	var err error
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt == "multipart/form-data" {
		if err = r.ParseMultipartForm(4 << 20); err != nil {
			fail(w, err)
			return
		}
		defer r.MultipartForm.RemoveAll()
		file, h, errOpen := r.FormFile("file")
		if errOpen != nil {
			problem(w, 400, "missing file")
			return
		}
		defer file.Close()
		b, err = s.ImportReader(r.Context(), h.Filename, file)
	} else {
		var in struct{ Path, URL string }
		if !decode(w, r, &in) {
			return
		}
		switch {
		case (in.Path == "") == (in.URL == ""):
			problem(w, 400, "specify one path or URL")
			return
		case in.URL != "":
			b, err = s.ImportURL(r.Context(), in.URL)
		default:
			b, err = s.importPath(r, in.Path)
		}
	}
	if err != nil {
		fail(w, err)
		return
	}
	jsonOut(w, 201, publicBook(b))
}

func (s *api) importPath(r *http.Request, path string) (*model.Book, error) {
	var f *os.File
	var err error
	if s.cfg.ImportDir == "" {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !loopback(host) || !localHost(r.Host) || r.Header.Get("Origin") != "" || r.Header.Get("Forwarded") != "" || r.Header.Get("X-Forwarded-For") != "" {
			return nil, os.ErrPermission
		}
		f, err = os.Open(path)
	} else {
		root, openErr := os.OpenRoot(s.cfg.ImportDir)
		if openErr != nil {
			return nil, openErr
		}
		defer root.Close()
		if filepath.IsAbs(path) {
			base, err := filepath.Abs(s.cfg.ImportDir)
			if err != nil {
				return nil, err
			}
			path, err = filepath.Rel(base, path)
			if err != nil {
				return nil, os.ErrPermission
			}
		}
		if !filepath.IsLocal(path) {
			return nil, os.ErrPermission
		}
		f, err = root.Open(path)
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	if info.Size() > s.cfg.MaxRequestBytes {
		return nil, &http.MaxBytesError{Limit: s.cfg.MaxRequestBytes}
	}
	return s.ImportReader(r.Context(), filepath.Base(path), io.LimitReader(f, info.Size()))
}

func localHost(addr string) bool {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return loopback(h)
	}
	return loopback(addr)
}

type chapterContent struct {
	model.IRChapter
	ChapterIndex int    `json:"chapter_index"`
	Text         string `json:"text"`
}

func chapterOut(ch model.IRChapter) chapterContent {
	return chapterContent{ch, ch.Index, reader.ChapterText(&ch)}
}

func (s *api) chapters(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if r.URL.Query().Get("toc") == "true" {
		if _, err := s.Store.GetBook(id); err != nil {
			fail(w, err)
			return
		}
		toc, err := s.Store.ListChapters(id)
		list(w, toc, err)
		return
	}
	chapters, err := s.GetBookChapters(id)
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]chapterContent, len(chapters))
	for i, ch := range chapters {
		out[i] = chapterOut(ch)
	}
	jsonOut(w, 200, out)
}

func (s *api) chapter(w http.ResponseWriter, r *http.Request) {
	i, err := strconv.Atoi(r.PathValue("idx"))
	if err != nil || i < 0 {
		problem(w, 400, "invalid chapter index")
		return
	}
	q := r.URL.Query()
	opts := purify.ApplyOptions{SourceID: q.Get("source_id"), Options: purify.Options{
		Whitespace:           q.Get("whitespace") == "true",
		StripInvisible:       q.Get("strip_invisible") == "true",
		HealLineWraps:        q.Get("heal_line_wraps") == "true",
		NormalizeWidth:       q.Get("normalize_width") == "true",
		NormalizePunctuation: q.Get("normalize_punctuation") == "true",
		Conversion:           q.Get("conversion"),
	}}
	ch, err := s.GetChapterContent(r.PathValue("id"), i, opts)
	if err != nil {
		fail(w, err)
		return
	}
	jsonOut(w, 200, chapterOut(*ch))
}

func (s *api) search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	hits, err := s.OmniSearch(r.Context(), q.Get("q"), q.Get("book_id"))
	if err != nil {
		fail(w, err)
		return
	}
	type hit struct {
		model.OmniSearchHit
		ChapterIndex *int `json:"chapter_index,omitempty"`
	}
	out := make([]hit, len(hits))
	for i, h := range hits {
		out[i].OmniSearchHit = h
		if h.Locator != nil {
			out[i].ChapterIndex = &h.Locator.ChapterIndex
		}
	}
	jsonOut(w, 200, out)
}

func bookType(format string) string {
	switch format {
	case "EPUB":
		return "application/epub+zip"
	case "PDF":
		return "application/pdf"
	case "TXT":
		return "text/plain"
	case "MD":
		return "text/markdown"
	case "HTML":
		return "text/html"
	case "MOBI", "AZW", "AZW3":
		return "application/x-mobipocket-ebook"
	case "FB2":
		return "application/x-fictionbook+xml"
	case "DOCX":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case "CBZ":
		return "application/vnd.comicbook+zip"
	}
	return "application/octet-stream"
}

func (s *api) download(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	which := q.Get("format")
	if q.Get("file_id") != "" {
		which = q.Get("file_id")
	}
	f, err := s.BookFile(r.PathValue("id"), which)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", bookType(f.Format))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.BookID + "." + strings.ToLower(f.Format)}))
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("ETag", strconv.Quote(f.SHA256))
	http.ServeFile(w, r, f.LocalPath)
}

func (s *api) coverType(b model.Book) string {
	if b.CoverHash == "" {
		return "image/svg+xml"
	}
	f, err := os.Open(s.Store.CoverPath(b.CoverHash))
	if err != nil {
		return ""
	}
	defer f.Close()
	var data [512]byte
	n, _ := f.Read(data[:])
	return ebookmeta.SniffImage(data[:n])
}

func (s *api) cover(w http.ResponseWriter, r *http.Request) {
	b, err := s.Store.GetBook(r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	mt := s.coverType(*b)
	if mt == "" {
		problem(w, 404, "cover unavailable")
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Content-Type", mt)
	if b.CoverHash != "" {
		w.Header().Set("ETag", strconv.Quote(b.CoverHash))
		http.ServeFile(w, r, s.Store.CoverPath(b.CoverHash))
		return
	}
	color := b.AmbientColor
	if _, err = hex.DecodeString(strings.TrimPrefix(color, "#")); err != nil || len(color) != 7 {
		color = "#465B70"
	}
	title := []rune(b.Title)
	fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 300 450"><title>%s</title><rect width="300" height="450" fill="%s"/><g fill="white" font-family="serif"><path d="M25 56h48v2H25z"/>`, html.EscapeString(b.Title), color)
	for line := 0; line < 6 && len(title) > 0; line++ {
		end := min(12, len(title))
		if end < len(title) && title[end] != ' ' {
			for j := end - 1; j > 0; j-- {
				if title[j] == ' ' {
					end = j
					break
				}
			}
		}
		fmt.Fprintf(w, `<text x="25" y="%d" font-size="20">%s</text>`, 105+line*30, html.EscapeString(string(title[:end])))
		title = []rune(strings.TrimSpace(string(title[end:])))
	}
	fmt.Fprintf(w, `<text x="25" y="410" font-size="14">%s</text></g></svg>`, html.EscapeString(strings.Join(b.Authors, ", ")))
}
