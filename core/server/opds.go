package server

import (
	"cmp"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/heartleo/zlib/core/library"
	"github.com/heartleo/zlib/core/model"
)

const (
	atom        = "application/atom+xml;profile=opds-catalog;kind="
	navigation  = atom + "navigation"
	acquisition = atom + "acquisition"
	openSearch  = "application/opensearchdescription+xml"
	opdsJSON    = "application/opds+json"
)

type link struct {
	Rel       string `xml:"rel,attr,omitempty" json:"rel,omitempty"`
	Type      string `xml:"type,attr" json:"type"`
	Href      string `xml:"href,attr" json:"href"`
	Title     string `xml:"title,attr,omitempty" json:"title,omitempty"`
	Templated bool   `xml:"-" json:"templated,omitempty"`
}

type author struct {
	Name string `xml:"name" json:"name"`
}

type atomEntry struct {
	Title   string   `xml:"title"`
	ID      string   `xml:"id"`
	Updated string   `xml:"updated"`
	Authors []author `xml:"author"`
	Summary string   `xml:"summary,omitempty"`
	Links   []link   `xml:"link"`
}
type atomFeed struct {
	XMLName xml.Name `xml:"http://www.w3.org/2005/Atom feed"`
	OPDS    string   `xml:"xmlns:opds,attr"`
	atomEntry
	Entries []atomEntry `xml:"entry"`
}

func (s *api) opdsRoutes(m *http.ServeMux) {
	for _, path := range []string{"/opds", "/opds/all", "/opds/recent", "/opds/search", "/api/v1/opds"} {
		m.HandleFunc("GET "+path, s.feed)
	}
	m.HandleFunc("GET /opds/opensearch.xml", descriptor)
	m.HandleFunc("GET /opds/v2", s.catalog)
}

func xmlOut(w http.ResponseWriter, mt string, v any) {
	data, err := xml.Marshal(v)
	if err != nil {
		problem(w, 500, "cannot encode catalog")
		return
	}
	w.Header().Set("Content-Type", mt+"; charset=utf-8")
	w.Write([]byte(xml.Header))
	w.Write(data)
}

func descriptor(w http.ResponseWriter, r *http.Request) {
	type searchURL struct {
		Type     string `xml:"type,attr"`
		Template string `xml:"template,attr"`
	}
	type description struct {
		XMLName                xml.Name `xml:"http://a9.com/-/spec/opensearch/1.1/ OpenSearchDescription"`
		ShortName, Description string
		URL                    searchURL `xml:"Url"`
	}
	base := "http://" + r.Host
	if r.TLS != nil {
		base = "https://" + r.Host
	}
	xmlOut(w, openSearch, description{ShortName: "Noctua", Description: "Search the Noctua library", URL: searchURL{acquisition, base + "/opds/search?q={searchTerms}"}})
}

func timestamp(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.RFC3339) }
func authors(b model.Book) []author {
	out := make([]author, len(b.Authors))
	for i, name := range b.Authors {
		out[i] = author{name}
	}
	return out
}

func (s *api) links(b model.Book) ([]link, []link) {
	base := "/api/v1/books/" + url.PathEscape(b.ID)
	var images []link
	if mt := s.coverType(b); mt != "" {
		images = []link{{Type: mt, Href: base + "/cover"}}
	}
	files := make([]link, 0, len(b.Files))
	for _, f := range b.Files {
		if f.LocalPath == "" {
			continue
		}
		q := url.Values{"format": {strings.ToLower(f.Format)}, "file_id": {f.ID}}
		l := link{Rel: "http://opds-spec.org/acquisition", Type: bookType(f.Format), Href: base + "/download?" + q.Encode(), Title: f.Format}
		// E-readers commonly pick the first acquisition without prompting.
		if f.Format == "EPUB" {
			files = slices.Insert(files, 0, l)
		} else {
			files = append(files, l)
		}
	}
	return files, images
}

func (s *api) feed(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if path == "/api/v1/opds" {
		path = "/opds"
	}
	title, kind, query := "Noctua", navigation, ""
	switch path {
	case "/opds/all":
		title, kind = "All books", acquisition
	case "/opds/recent":
		title, kind = "Recently added", acquisition
	case "/opds/search":
		title, kind, query = "Search results", acquisition, r.URL.Query().Get("q")
	}
	self := path
	if query != "" {
		self += "?q=" + url.QueryEscape(query)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	feed := atomFeed{OPDS: "http://opds-spec.org/2010/catalog", atomEntry: atomEntry{
		ID: "urn:noctua:catalog:" + url.PathEscape(self), Title: title, Updated: now, Authors: []author{{"Noctua"}},
		Links: []link{{Rel: "self", Href: self, Type: kind}, {Rel: "start", Href: "/opds", Type: navigation}, {Rel: "search", Href: "/opds/opensearch.xml", Type: openSearch}, {Rel: "alternate", Href: "/opds/v2", Type: opdsJSON}},
	}}
	if kind == navigation {
		for _, item := range []link{{Rel: "subsection", Href: "/opds/all", Title: "All books", Type: acquisition}, {Rel: "http://opds-spec.org/sort/new", Href: "/opds/recent", Title: "Recently added", Type: acquisition}} {
			feed.Entries = append(feed.Entries, atomEntry{Title: item.Title, ID: "urn:noctua:catalog:" + url.PathEscape(item.Href), Updated: now, Summary: item.Title, Links: []link{item}})
		}
	} else {
		books, err := s.Store.ListBooks(library.BookFilter{Query: query})
		if err != nil {
			fail(w, err)
			return
		}
		if path == "/opds/recent" {
			slices.SortStableFunc(books, func(a, b model.Book) int { return cmp.Compare(b.CreatedAt, a.CreatedAt) })
			books = books[:min(50, len(books))]
		}
		for _, b := range books {
			files, images := s.links(b)
			if len(files) == 0 {
				continue
			}
			for _, img := range images {
				img.Rel = "http://opds-spec.org/image"
				files = append(files, img)
				img.Rel += "/thumbnail"
				files = append(files, img)
			}
			summary := b.Description
			if summary == "" {
				summary = b.Title
			}
			feed.Entries = append(feed.Entries, atomEntry{ID: "urn:noctua:book:" + b.ID, Title: b.Title, Updated: timestamp(b.UpdatedAt), Authors: authors(b), Summary: summary, Links: files})
		}
	}
	xmlOut(w, kind, feed)
}

func (s *api) catalog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	books, err := s.Store.ListBooks(library.BookFilter{Query: q})
	if err != nil {
		fail(w, err)
		return
	}
	type metadata struct {
		Identifier  string   `json:"identifier"`
		Title       string   `json:"title"`
		Modified    string   `json:"modified"`
		Author      []author `json:"author,omitempty"`
		Language    []string `json:"language,omitempty"`
		Description string   `json:"description,omitempty"`
		Subject     []string `json:"subject,omitempty"`
	}
	type publication struct {
		Metadata metadata `json:"metadata"`
		Links    []link   `json:"links"`
		Images   []link   `json:"images,omitempty"`
	}
	publications := []publication{}
	for _, b := range books {
		files, images := s.links(b)
		if len(files) == 0 {
			continue
		}
		meta := metadata{"urn:noctua:book:" + b.ID, b.Title, timestamp(b.UpdatedAt), authors(b), b.Languages, b.Description, b.Tags}
		publications = append(publications, publication{meta, files, images})
	}
	self := "/opds/v2"
	if q != "" {
		self += "?q=" + url.QueryEscape(q)
	}
	w.Header().Set("Content-Type", opdsJSON+"; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"metadata":     map[string]any{"title": "Noctua", "numberOfItems": len(publications)},
		"links":        []link{{Rel: "self", Href: self, Type: opdsJSON}, {Rel: "start", Href: "/opds/v2", Type: opdsJSON}, {Rel: "search", Type: opdsJSON, Href: "/opds/v2{?q}", Templated: true}},
		"publications": publications,
	})
}
