package source

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/heartleo/zlib/core/model"
	"github.com/yosida95/uritemplate/v3"
)

type OPDSProvider struct{ webProvider }

func NewOPDSProvider(cfg model.SourceConfig, c *SafeHTTPClient) *OPDSProvider {
	return &OPDSProvider{web(cfg, model.SourceKindOPDS, c)}
}

type Acquisition struct{ URL, MediaType, Rel string }
type Publication struct {
	model.SourceBook
	Acquisitions []Acquisition
	Chapters     []model.Chapter
}
type Catalog struct {
	Title                    string
	Publications             []Publication
	Navigation               []model.SourceCategory
	NextURL                  string
	search, searchBase, base string
}

// OPDS 2 permits a string, a language map, a named contributor or a list.
type names []string

func (n *names) UnmarshalJSON(data []byte) error {
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	var walk func(any)
	walk = func(v any) {
		switch val := v.(type) {
		case string:
			if val != "" {
				*n = append(*n, val)
			}
		case []any:
			for _, item := range val {
				walk(item)
			}
		case map[string]any:
			if name, ok := val["name"]; ok {
				walk(name)
				return
			}
			var keys []string
			for k := range val {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			for _, k := range keys {
				if text, ok := val[k].(string); ok && text != "" {
					walk(text)
					return
				}
			}
		}
	}
	walk(raw)
	return nil
}
func (n names) first() string { return nonempty(n...) }

type opdsLink struct {
	Href, Type string
	Title, Rel names
	Children   []opdsLink
}
type manifest struct {
	Metadata                                     struct{ Title, Description, Author, Subject names }
	Links, Images, ReadingOrder, TOC, Navigation []opdsLink
	Publications, Groups                         []manifest
}

func (c *Catalog) catalogLink(base, rel, ref string) {
	switch rel {
	case "next":
		c.NextURL = resolve(base, ref)
	case "search":
		c.search, c.searchBase = ref, base
	}
}

func (c *Catalog) add(pub Publication, base string, links []opdsLink) {
	var alternate, nav string
	for _, l := range links {
		target := resolve(base, l.Href)
		if target == "" {
			continue
		}
		for _, rel := range l.Rel {
			switch {
			case rel == "self":
				pub.BookURL = target
			case rel == "alternate":
				alternate = target
			case rel == "cover" || strings.HasSuffix(rel, "/image") || strings.HasSuffix(rel, "/cover"):
				pub.CoverURL = target
			case strings.HasSuffix(rel, "/thumbnail"):
				pub.CoverURL = nonempty(pub.CoverURL, target)
			case rel == "acquisition" || strings.HasSuffix(rel, "/acquisition") || strings.Contains(rel, "/acquisition/"):
				pub.Acquisitions = append(pub.Acquisitions, Acquisition{target, l.Type, rel})
				if pub.DownloadURL == "" || strings.HasSuffix(rel, "/open-access") {
					pub.DownloadURL, pub.Format = target, l.Type
				}
			}
		}
		if strings.Contains(l.Type, "atom+xml") || strings.Contains(l.Type, "opds+json") {
			nav = target
		}
	}
	if nav != "" && len(pub.Acquisitions) == 0 && len(pub.Chapters) == 0 && pub.BookURL == "" {
		c.Navigation = append(c.Navigation, model.SourceCategory{Name: pub.Title, URL: nav})
		return
	}
	// An inline entry may have no separate detail endpoint. Keep a stable
	// feed-local reference instead of attempting to parse a binary acquisition.
	if pub.BookURL == "" {
		pub.BookURL = nonempty(alternate, c.base+"#publication-"+strconv.Itoa(len(c.Publications)))
	}
	pub.TOCURL = pub.BookURL
	c.Publications = append(c.Publications, pub)
}

func (p *OPDSProvider) atom(data []byte, c *Catalog) error {
	var doc struct {
		XMLName xml.Name
		atomEntry
		Entries []atomEntry `xml:"entry"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return err
	}
	if doc.XMLName.Local != "feed" && doc.XMLName.Local != "entry" {
		return errors.New("source: expected Atom feed or entry")
	}
	base := c.base
	c.Title = doc.Title
	if doc.XMLName.Local == "entry" {
		doc.Entries = []atomEntry{doc.atomEntry}
	} else {
		base = nonempty(resolve(base, doc.Base), base)
		for _, l := range doc.Links {
			c.catalogLink(base, l.Rel, l.Href)
		}
	}
	for _, e := range doc.Entries {
		pub := Publication{SourceBook: p.book()}
		e.metadata(&pub.SourceBook)
		var links []opdsLink
		for _, l := range e.Links {
			links = append(links, opdsLink{Href: l.Href, Rel: strings.Fields(l.Rel), Type: l.Type})
		}
		c.add(pub, nonempty(resolve(base, e.Base), base), links)
	}
	return nil
}

func (p *OPDSProvider) readium(data []byte, c *Catalog) error {
	var doc manifest
	if err := json.Unmarshal(data, &doc); err != nil {
		return err
	}
	c.Title = doc.Metadata.Title.first()
	for _, l := range doc.Links {
		for _, rel := range l.Rel {
			c.catalogLink(c.base, rel, l.Href)
		}
	}
	for _, group := range append([]manifest{doc}, doc.Groups...) {
		for _, l := range group.Navigation {
			if href := resolve(c.base, l.Href); href != "" {
				c.Navigation = append(c.Navigation, model.SourceCategory{Name: l.Title.first(), URL: href})
			}
		}
		for _, m := range group.Publications {
			p.addManifest(c, m)
		}
	}
	if doc.Publications == nil && doc.Groups == nil && doc.Navigation == nil && c.search == "" {
		if c.Title == "" {
			return errors.New("source: missing publication metadata")
		}
		p.addManifest(c, doc)
	}
	return nil
}

func (p *OPDSProvider) addManifest(c *Catalog, m manifest) {
	pub := Publication{SourceBook: p.book()}
	pub.Title, pub.Authors, pub.Description, pub.Tags = m.Metadata.Title.first(), m.Metadata.Author, m.Metadata.Description.first(), m.Metadata.Subject
	for _, img := range m.Images {
		if pub.CoverURL = resolve(c.base, img.Href); pub.CoverURL != "" {
			break
		}
	}
	var chapters func([]opdsLink, int)
	chapters = func(links []opdsLink, level int) {
		for _, l := range links {
			if href := resolve(c.base, l.Href); href != "" {
				pub.Chapters = append(pub.Chapters, model.Chapter{ChapterIndex: len(pub.Chapters), Title: nonempty(l.Title.first(), l.Href), Href: href, Level: level})
			}
			chapters(l.Children, level+1)
		}
	}
	if len(m.TOC) > 0 {
		chapters(m.TOC, 0)
	} else {
		chapters(m.ReadingOrder, 0)
	}
	c.add(pub, c.base, m.Links)
}

// Browse handles an Atom feed, an Atom entry, a JSON catalog or a standalone
// Readium publication. Empty ref selects the configured catalog.
func (p *OPDSProvider) Browse(ctx context.Context, ref string) (Catalog, error) {
	data, base, err := p.fetch(ctx, ref)
	if err != nil {
		return Catalog{}, err
	}
	base, _, _ = strings.Cut(base, "#")
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	c := Catalog{base: base}
	if bytes.HasPrefix(data, []byte("{")) {
		err = p.readium(data, &c)
	} else {
		err = p.atom(data, &c)
	}
	return c, err
}

func (p *OPDSProvider) Categories(ctx context.Context) ([]model.SourceCategory, error) {
	c, err := p.Browse(ctx, "")
	return c.Navigation, err
}

func (p *OPDSProvider) Discover(ctx context.Context, category string, page int) ([]model.SourceBook, error) {
	if page > 64 {
		return nil, errors.New("source: catalog page limit exceeded")
	}
	var c Catalog
	var err error
	for i := 1; i <= max(1, page); i++ {
		c, err = p.Browse(ctx, category)
		if err != nil {
			return nil, err
		}
		if i < page && c.NextURL == "" {
			return nil, nil
		}
		category = c.NextURL
	}
	out := make([]model.SourceBook, 0, len(c.Publications))
	for _, pub := range c.Publications {
		out = append(out, pub.SourceBook)
	}
	return out, nil
}

var optionalParam = regexp.MustCompile(`\{([a-zA-Z][a-zA-Z0-9]*)\?\}`)

func (p *OPDSProvider) Search(ctx context.Context, query string, page int) ([]model.SourceBook, error) {
	c, err := p.Browse(ctx, "")
	if err != nil {
		return nil, err
	}
	if c.search == "" {
		return nil, ErrNoSearch
	}
	template, base := c.search, c.searchBase
	if !strings.Contains(template, "{") {
		data, final, err := p.client.fetch(ctx, resolve(base, template))
		if err != nil {
			return nil, err
		}
		var descriptor struct {
			URLs []struct {
				Template string `xml:"template,attr"`
				Type     string `xml:"type,attr"`
			} `xml:"Url"`
		}
		if err := xml.Unmarshal(data, &descriptor); err != nil {
			return nil, err
		}
		template, base = "", final
		for _, u := range descriptor.URLs {
			if u.Type == "" || strings.Contains(u.Type, "atom+xml") || strings.Contains(u.Type, "opds+json") {
				template = u.Template
				break
			}
		}
	}
	if template == "" {
		return nil, ErrNoSearch
	}
	tpl, err := uritemplate.New(optionalParam.ReplaceAllString(template, "{$1}"))
	if err != nil {
		return nil, ErrNoSearch
	}
	target, err := tpl.Expand(uritemplate.Values{
		"searchTerms": uritemplate.String(query), "query": uritemplate.String(query), "q": uritemplate.String(query),
		"startPage": uritemplate.String(strconv.Itoa(max(1, page))),
	})
	if err != nil {
		return nil, ErrNoSearch
	}
	if slices.Contains(tpl.Varnames(), "startPage") {
		page = 1
	}
	href := resolve(base, target)
	if href == "" {
		return nil, ErrUnsafeURL
	}
	return p.Discover(ctx, href, page)
}

func (p *OPDSProvider) publication(ctx context.Context, ref string) (Publication, error) {
	u, err := url.Parse(ref)
	if err != nil {
		return Publication{}, ErrUnsafeURL
	}
	index := 0
	if suffix, ok := strings.CutPrefix(u.Fragment, "publication-"); ok {
		index, err = strconv.Atoi(suffix)
		if err != nil || index < 0 {
			return Publication{}, ErrNotFound
		}
	}
	c, err := p.Browse(ctx, ref)
	if err != nil {
		return Publication{}, err
	}
	if index >= len(c.Publications) {
		return Publication{}, ErrNotFound
	}
	return c.Publications[index], nil
}

func (p *OPDSProvider) GetDetail(ctx context.Context, ref string) (model.SourceBook, error) {
	pub, err := p.publication(ctx, ref)
	return pub.SourceBook, err
}

func (p *OPDSProvider) GetTOC(ctx context.Context, ref string) ([]model.Chapter, error) {
	pub, err := p.publication(ctx, ref)
	if err != nil {
		return nil, err
	}
	if len(pub.Chapters) == 0 {
		for _, a := range pub.Acquisitions {
			if strings.HasPrefix(a.MediaType, "text/") || a.MediaType == "application/xhtml+xml" {
				return []model.Chapter{{Title: pub.Title, Href: a.URL}}, nil
			}
		}
		return nil, ErrAcquisitionOnly
	}
	return pub.Chapters, nil
}

func (p *OPDSProvider) GetContent(ctx context.Context, href string) (string, error) {
	data, base, err := p.fetch(ctx, href)
	if err != nil {
		return "", err
	}
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("<")) {
		article, err := ExtractArticle(string(data), base)
		return article.Text, err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", ErrAcquisitionOnly
	}
	return string(data), nil
}
