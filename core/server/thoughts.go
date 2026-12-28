package server

import (
	"mime"
	"net/http"
	"strings"

	"github.com/heartleo/zlib/core/knowledge"
	"github.com/heartleo/zlib/core/library"
	"github.com/heartleo/zlib/core/model"
)

func (s *api) thoughtRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/v1/annotations", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		notes, err := s.Store.ListAnnotations(library.AnnotationFilter{BookID: q.Get("book_id"), Query: q.Get("q"), Tag: q.Get("tag"), Kind: model.AnnotationKind(q.Get("kind"))})
		list(w, notes, err)
	})
	m.HandleFunc("POST /api/v1/annotations", func(w http.ResponseWriter, r *http.Request) {
		var n model.Annotation
		if !decode(w, r, &n) {
			return
		}
		if err := s.CreateAnnotation(&n); err != nil {
			fail(w, err)
			return
		}
		jsonOut(w, 201, n)
	})
	m.HandleFunc("PATCH /api/v1/annotations/{id}", func(w http.ResponseWriter, r *http.Request) {
		n, err := s.Store.GetAnnotation(r.PathValue("id"))
		if err != nil {
			fail(w, err)
			return
		}
		updated := *n
		if !decode(w, r, &updated) {
			return
		}
		updated.ID, updated.BookID = n.ID, n.BookID
		updated.BookTitle, updated.BookAuthors = n.BookTitle, n.BookAuthors
		if err = s.UpdateAnnotation(&updated); err != nil {
			fail(w, err)
			return
		}
		jsonOut(w, 200, updated)
	})
	m.HandleFunc("DELETE /api/v1/annotations/{id}", func(w http.ResponseWriter, r *http.Request) { deleted(w, s.DeleteAnnotation(r.PathValue("id"))) })
	m.HandleFunc("GET /api/v1/thoughts/export", s.export)
	m.HandleFunc("POST /api/v1/thoughts/card", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			knowledge.QuoteCard
			AnnotationID string `json:"annotation_id"`
			SelectedText string `json:"selected_text"`
		}
		if !decode(w, r, &in) {
			return
		}
		if in.Quote == "" {
			in.Quote = in.SelectedText
		}
		data, err := s.QuoteCard(in.AnnotationID, in.QuoteCard)
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		w.Write(data)
	})
}

func (s *api) export(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	format := strings.ToLower(q.Get("format"))
	if format == "" || format == "markdown" {
		format = "md"
	}
	mt := map[string]string{"md": "text/markdown", "html": "text/html", "csv": "text/csv", "json": "application/json", "txt": "text/plain", "anki": "text/tab-separated-values"}[format]
	if mt == "" {
		problem(w, 400, "unsupported export format")
		return
	}
	data, err := s.ExportThoughts(q.Get("book_id"), format)
	if err != nil {
		fail(w, err)
		return
	}
	if format == "anki" {
		format = "tsv"
	}
	w.Header().Set("Content-Type", mt+"; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "thoughts." + format}))
	w.Write(data)
}
