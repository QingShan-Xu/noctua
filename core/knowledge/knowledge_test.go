package knowledge

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/heartleo/zlib/core/model"
)

func document() Document {
	return Document{Book: model.Book{ID: "book", Title: "Book: A & B", Authors: []string{"A | B"}, Tags: []string{"Deep work"}},
		ChapterTitles: map[int]string{0: "First", 1: "Second"},
		Annotations: []model.Annotation{
			{ID: "b", BookID: "book", Locator: model.Locator{ChapterIndex: 1}, SelectedText: "<later>", NoteMarkdown: "notes", CreatedAt: 2},
			{ID: "a", BookID: "book", SelectedText: "a, quote\ncontinued", NoteMarkdown: "**note**", Tags: []string{"tag name", "tag name"}, CreatedAt: 1},
			{ID: "c", DeletedAt: 1, SelectedText: "deleted"},
			{ID: "d", BookID: "other", SelectedText: "other-book"},
		}}
}

func TestThoughtsAndExports(t *testing.T) {
	d := document()
	found := Thoughts(d.Annotations, "NOTE", "tag name")
	if len(found) != 1 || found[0].ID != "a" {
		t.Fatal(found)
	}
	md, err := ExportMarkdown(d, "")
	if err != nil {
		t.Fatal(err)
	}
	s := string(md)
	if !strings.HasPrefix(s, "---\ntitle: \"Book: A") || !strings.Contains(s, "\n> continued") || !strings.Contains(s, "## First") || strings.Index(s, "## Second") < strings.Index(s, "## First") {
		t.Fatal(s)
	}
	custom, err := ExportMarkdown(d, `{{range .Chapters}}{{.Title}}:{{len .Notes}} {{end}}`)
	if err != nil || string(custom) != "First:1 Second:1 " {
		t.Fatal(string(custom), err)
	}
	if _, err := ExportMarkdown(d, "{{"); err == nil {
		t.Fatal("bad template accepted")
	}
	html := ExportHTML(d)
	if !bytes.Contains(html, []byte("&lt;later&gt;")) {
		t.Fatal(string(html))
	}
	raw, err := ExportCSV(d)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil || len(rows) != 3 || rows[1][4] != "a, quote\ncontinued" {
		t.Fatal(rows, err)
	}
	js, err := ExportJSON(d)
	if err != nil || !json.Valid(js) {
		t.Fatal(err)
	}
	for _, data := range [][]byte{md, html, raw, js, ExportTXT(d)} {
		if bytes.Contains(data, []byte("deleted")) || bytes.Contains(data, []byte("other-book")) {
			t.Fatal(string(data))
		}
	}
}

func TestVaultPreservesCustomSections(t *testing.T) {
	v := Vault{Dir: t.TempDir()}
	d := document()
	path, err := v.Sync(d)
	if err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	before, after := "---\r\ncustom: true\r\n---\r\n", "\n## Handwritten\nunchanged\n"
	if err = os.WriteFile(path, []byte(before+string(old)+after), 0600); err != nil {
		t.Fatal(err)
	}
	d.Book.Title = "Renamed"
	d.Annotations[0].NoteMarkdown = "fresh " + endMarker
	for range 2 {
		p, err := v.Sync(d)
		if err != nil || p != path {
			t.Fatal(p, err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.HasPrefix(s, before) || !strings.HasSuffix(s, after) || strings.Count(s, endMarker) != 1 || strings.Count(s, "#tag-name") != 1 || !strings.Contains(s, "[[A B]]") || !strings.Contains(s, "fresh") || strings.Contains(s, "Book: A") {
		t.Fatal(s)
	}
	if err = os.WriteFile(path, []byte(before+startMarker+after), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = v.Sync(d); err == nil {
		t.Fatal("overwrote broken markers")
	}
}

func TestPushAdapters(t *testing.T) {
	d := document()
	cards := Flashcards(d)
	tsv := ExportAnkiTSV(cards)
	if !bytes.Contains(tsv, []byte("a, quote<br>continued\t**note**\ttag-name")) {
		t.Fatal(string(tsv))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil || !json.Valid(raw) || bytes.Contains(raw, []byte("deleted")) {
			t.Error("bad request")
		}
		switch r.URL.Path {
		case "/":
			if r.Method != "POST" || !bytes.Contains(raw, []byte(`"action":"addNotes"`)) || !bytes.Contains(raw, []byte(`"deckName":"Books"`)) {
				t.Error(string(raw))
			}
			fmt.Fprint(w, `{"result":[1,2],"error":null}`)
		case "/api/v2/highlights/":
			var p ReadwisePayload
			if json.Unmarshal(raw, &p) != nil || r.Method != "POST" || r.Header.Get("Authorization") != "Token fixture" || len(p.Highlights) != 2 || p.Highlights[0].Note != "**note**" {
				t.Error(string(raw))
			}
		case "/v1/blocks/book/children":
			var p NotionPayload
			if json.Unmarshal(raw, &p) != nil || r.Method != "PATCH" || r.Header.Get("Authorization") != "Bearer fixture" || r.Header.Get("Notion-Version") == "" || len(p.Children) != 7 || p.Children[2]["type"] != "quote" {
				t.Error(string(raw))
			}
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer srv.Close()
	e := Endpoint{URL: srv.URL, APIKey: "fixture"}
	if err := e.PushReadwise(t.Context(), d); err != nil {
		t.Fatal(err)
	}
	if err := e.PushNotion(t.Context(), "book", d); err != nil {
		t.Fatal(err)
	}
	ids, err := e.PushAnki(t.Context(), "Books", cards)
	if err != nil || len(ids) != 2 || ids[1] != 2 {
		t.Fatal(ids, err)
	}
}

func TestEditorialSurfacesAndWrapping(t *testing.T) {
	phrase := "雨停以后，整座城安静下来。只有屋檐还记得，刚才那场雨的节奏。"
	lines := wrap(phrase, 66)
	if len(lines) != 3 || strings.Join(lines, "") != phrase || !strings.HasSuffix(lines[0], "。") || !strings.HasSuffix(lines[1], "，") {
		t.Fatal(lines)
	}
	for surface, colors := range surfaces {
		data, err := RenderQuoteCard(QuoteCard{Quote: phrase, Title: "A < B", Author: "A & B", Surface: surface})
		if err != nil {
			t.Fatal(err)
		}
		var svg struct {
			XMLName xml.Name `xml:"svg"`
		}
		if err = xml.Unmarshal(data, &svg); err != nil {
			t.Fatal(err)
		}
		s := string(data)
		if !strings.Contains(s, colors[0]) || !strings.Contains(s, colors[1]) || strings.Contains(s, "dasharray") || !strings.Contains(s, "A &amp; B") {
			t.Fatal(s)
		}
	}
	if _, err := RenderQuoteCard(QuoteCard{Quote: strings.Repeat("word ", 900)}); err == nil {
		t.Fatal("overset card")
	}
}
