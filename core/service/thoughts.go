package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/heartleo/zlib/core/knowledge"
	"github.com/heartleo/zlib/core/library"
	"github.com/heartleo/zlib/core/model"
)

func (a *App) Thoughts(query, tag string) ([]model.Annotation, error) {
	notes, err := a.Store.ListAnnotations(library.AnnotationFilter{Tag: tag})
	if err != nil {
		return nil, err
	}
	return knowledge.Thoughts(notes, query, tag), nil
}

func (a *App) document(id string) (knowledge.Document, error) {
	b, err := a.Store.GetBook(id)
	if err != nil {
		return knowledge.Document{}, err
	}
	toc, err := a.Store.ListChapters(id)
	if err != nil {
		return knowledge.Document{}, err
	}
	b.Files, b.CustomMeta, b.Progress = nil, nil, nil
	d := knowledge.Document{Book: *b, ChapterTitles: map[int]string{}}
	for _, c := range toc {
		d.ChapterTitles[c.ChapterIndex] = c.Title
	}
	d.Annotations, err = a.Store.ListAnnotations(library.AnnotationFilter{BookID: id})
	return d, err
}

func (a *App) SyncVault(bookID string) (string, error) {
	if a.vault == nil {
		return "", errors.New("vault not configured")
	}
	a.vaultMu.Lock()
	defer a.vaultMu.Unlock()
	d, err := a.document(bookID)
	if err != nil {
		return "", err
	}
	return a.vault.Sync(d)
}

// PushThoughts uses credentials only for the selected destination. Target
// is a Notion block ID or Anki deck name.
func (a *App) PushThoughts(ctx context.Context, bookID, kind, target string, endpoint knowledge.Endpoint) error {
	d, err := a.document(bookID)
	if err != nil {
		return err
	}
	switch kind {
	case "anki":
		_, err = endpoint.PushAnki(ctx, target, knowledge.Flashcards(d))
	case "readwise":
		err = endpoint.PushReadwise(ctx, d)
	case "notion":
		err = endpoint.PushNotion(ctx, target, d)
	default:
		return errors.New("unknown destination")
	}
	return err
}

func export(d knowledge.Document, format string) ([]byte, error) {
	switch format {
	case "markdown", "md", "":
		return knowledge.ExportMarkdown(d, "")
	case "html":
		return knowledge.ExportHTML(d), nil
	case "json":
		return knowledge.ExportJSON(d)
	case "csv":
		return knowledge.ExportCSV(d)
	case "txt":
		return knowledge.ExportTXT(d), nil
	case "anki":
		return knowledge.ExportAnkiTSV(knowledge.Flashcards(d)), nil
	default:
		return nil, errors.New("unknown export format")
	}
}

// ExportThoughts keeps chapters with their own book even when two books
// share the same chapter indices.
func (a *App) ExportThoughts(bookID, format string) ([]byte, error) {
	if bookID != "" {
		d, err := a.document(bookID)
		if err != nil {
			return nil, err
		}
		return export(d, format)
	}
	notes, err := a.Thoughts("", "")
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	seen := map[string]bool{}
	books := []json.RawMessage{}
	if format == "html" {
		buf.WriteString(`<!doctype html><meta charset="utf-8"><title>Thoughts</title>`)
	}
	for _, n := range notes {
		if seen[n.BookID] {
			continue
		}
		data, err := a.ExportThoughts(n.BookID, format)
		if err != nil {
			return nil, err
		}
		switch format {
		case "json":
			books = append(books, data)
			seen[n.BookID] = true
			continue
		case "csv":
			if len(seen) > 0 {
				_, data, _ = bytes.Cut(data, []byte("\n"))
			}
		case "html":
			_, data, _ = bytes.Cut(data, []byte("<body>"))
			data, _, _ = bytes.Cut(data, []byte("</body>"))
		default:
			if len(seen) > 0 {
				buf.WriteByte('\n')
			}
		}
		buf.Write(data)
		seen[n.BookID] = true
	}
	if format == "json" {
		return json.Marshal(books)
	}
	if len(seen) == 0 && format != "html" {
		return export(knowledge.Document{Book: model.Book{Title: "Thoughts"}}, format)
	}
	return buf.Bytes(), nil
}

func (a *App) QuoteCard(annotationID string, card knowledge.QuoteCard) ([]byte, error) {
	if annotationID != "" {
		n, err := a.Store.GetAnnotation(annotationID)
		if err != nil {
			return nil, err
		}
		card.Quote, card.Title, card.Author = n.SelectedText, n.BookTitle, strings.Join(n.BookAuthors, ", ")
	}
	return knowledge.RenderQuoteCard(card)
}
