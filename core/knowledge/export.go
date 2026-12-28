// Package knowledge turns reading annotations into portable documents and cards.
package knowledge

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"slices"
	"strings"
	"text/template"

	"github.com/heartleo/zlib/core/model"
)

// Thoughts selects live notes across books for a newest-first timeline.
func Thoughts(all []model.Annotation, query, tag string) []model.Annotation {
	query = strings.ToLower(strings.TrimSpace(query))
	var out []model.Annotation
	for _, a := range all {
		if a.DeletedAt != 0 || tag != "" && !slices.Contains(a.Tags, tag) {
			continue
		}
		fields := []string{a.BookTitle, strings.Join(a.BookAuthors, " "), a.SelectedText, a.NoteMarkdown, strings.Join(a.Tags, " ")}
		if strings.Contains(strings.ToLower(strings.Join(fields, "\n")), query) {
			out = append(out, a)
		}
	}
	slices.SortStableFunc(out, func(a, b model.Annotation) int {
		return cmp.Or(cmp.Compare(b.CreatedAt, a.CreatedAt), cmp.Compare(b.ID, a.ID))
	})
	return out
}

type Document struct {
	Book          model.Book         `json:"book"`
	ChapterTitles map[int]string     `json:"chapter_titles,omitempty"`
	Annotations   []model.Annotation `json:"annotations"`
}

type ChapterNotes struct {
	Index int
	Title string
	Notes []model.Annotation
}

func (d Document) notes() []model.Annotation {
	notes := make([]model.Annotation, 0, len(d.Annotations))
	for _, a := range d.Annotations {
		if a.DeletedAt == 0 && (d.Book.ID == "" || a.BookID == "" || a.BookID == d.Book.ID) {
			notes = append(notes, a)
		}
	}
	slices.SortStableFunc(notes, func(a, b model.Annotation) int {
		return cmp.Or(cmp.Compare(a.Locator.ChapterIndex, b.Locator.ChapterIndex), cmp.Compare(a.Locator.CharOffset, b.Locator.CharOffset), cmp.Compare(a.CreatedAt, b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	return notes
}

func (d Document) Chapters() []ChapterNotes {
	var groups []ChapterNotes
	for _, a := range d.notes() {
		idx := a.Locator.ChapterIndex
		if len(groups) == 0 || groups[len(groups)-1].Index != idx {
			title := d.ChapterTitles[idx]
			if title == "" {
				title = fmt.Sprintf("Chapter %d", idx+1)
			}
			groups = append(groups, ChapterNotes{Index: idx, Title: title})
		}
		group := &groups[len(groups)-1]
		group.Notes = append(group.Notes, a)
	}
	return groups
}

const DefaultMarkdown = `---
title: {{json .Book.Title}}
authors: {{json .Book.Authors}}
tags: {{json .Book.Tags}}
---

# {{.Book.Title}}
{{range .Chapters}}
## {{.Title}}
{{range .Notes}}
{{if .SelectedText}}{{quote .SelectedText}}
{{end}}{{if .NoteMarkdown}}
{{.NoteMarkdown}}
{{end}}{{if .Tags}}
{{tags .Tags}}
{{end}}{{end}}{{end}}`

// ExportMarkdown exposes .Book and .Chapters to a caller-supplied template.
// JSON strings and arrays are also valid YAML flow values.
func ExportMarkdown(d Document, custom string) ([]byte, error) {
	if custom == "" {
		custom = DefaultMarkdown
	}
	funcs := template.FuncMap{
		"json": func(v any) (string, error) { data, err := json.Marshal(v); return string(data), err },
		"quote": func(s string) string {
			return "> " + strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\n> ")
		},
		"tags": hashtags,
		"join": strings.Join,
	}
	tmpl, err := template.New("notes").Funcs(funcs).Option("missingkey=error").Parse(custom)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = tmpl.Execute(&out, struct {
		Book     model.Book
		Chapters []ChapterNotes
	}{d.Book, d.Chapters()})
	return out.Bytes(), err
}

func ExportHTML(d Document) []byte {
	var b strings.Builder
	esc := html.EscapeString
	fmt.Fprintf(&b, `<!doctype html><html><head><meta charset="utf-8"><title>%s</title></head><body><h1>%s</h1><p>%s</p>`, esc(d.Book.Title), esc(d.Book.Title), esc(strings.Join(d.Book.Authors, ", ")))
	for _, ch := range d.Chapters() {
		fmt.Fprintf(&b, "<section><h2>%s</h2>", esc(ch.Title))
		for _, a := range ch.Notes {
			fmt.Fprintf(&b, `<article><blockquote style="white-space:pre-wrap">%s</blockquote><p style="white-space:pre-wrap">%s</p><small>%s</small></article>`, esc(a.SelectedText), esc(a.NoteMarkdown), esc(hashtags(a.Tags)))
		}
		b.WriteString("</section>")
	}
	b.WriteString("</body></html>")
	return []byte(b.String())
}

func ExportCSV(d Document) ([]byte, error) {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	if err := w.Write([]string{"id", "book", "authors", "chapter", "quote", "note", "tags", "locator"}); err != nil {
		return nil, err
	}
	for _, ch := range d.Chapters() {
		for _, a := range ch.Notes {
			loc, err := json.Marshal(a.Locator)
			if err != nil {
				return nil, err
			}
			if err = w.Write([]string{a.ID, d.Book.Title, strings.Join(d.Book.Authors, ", "), ch.Title, a.SelectedText, a.NoteMarkdown, strings.Join(a.Tags, ","), string(loc)}); err != nil {
				return nil, err
			}
		}
	}
	w.Flush()
	return b.Bytes(), w.Error()
}

func ExportJSON(d Document) ([]byte, error) {
	d.Annotations = d.notes()
	// Local paths, source bindings and custom library data are not part of a note export.
	d.Book.Files = nil
	d.Book.CustomMeta = nil
	d.Book.Progress = nil
	return json.MarshalIndent(d, "", "  ")
}

func ExportTXT(d Document) []byte {
	var b strings.Builder
	fmt.Fprintln(&b, d.Book.Title)
	fmt.Fprintln(&b, strings.Join(d.Book.Authors, ", "))
	for _, ch := range d.Chapters() {
		fmt.Fprintf(&b, "\n%s\n", ch.Title)
		for _, a := range ch.Notes {
			for _, line := range []string{a.SelectedText, a.NoteMarkdown, hashtags(a.Tags)} {
				if line != "" {
					fmt.Fprintln(&b, line)
				}
			}
			b.WriteString("\n")
		}
	}
	return []byte(b.String())
}
