package format

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/internal/ebookmeta"
	"golang.org/x/net/html/charset"
)

type item struct {
	ID         string `xml:"id,attr"`
	Href       string `xml:"href,attr"`
	Type       string `xml:"media-type,attr"`
	Properties string `xml:"properties,attr"`
}
type opf struct {
	XMLName xml.Name `xml:"package"`
	Items   []item   `xml:"manifest>item"`
	Spine   struct {
		TOC  string `xml:"toc,attr"`
		Refs []struct {
			ID         string `xml:"idref,attr"`
			Properties string `xml:"properties,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
	Meta []struct {
		Name     string `xml:"name,attr"`
		Content  string `xml:"content,attr"`
		Property string `xml:"property,attr"`
		Text     string `xml:",chardata"`
	} `xml:"metadata>meta"`
	Identifiers []string `xml:"metadata>identifier"`
	Guide       []struct {
		Type string `xml:"type,attr"`
		Href string `xml:"href,attr"`
	} `xml:"guide>reference"`
}

func decoder(r io.Reader) *xml.Decoder {
	d := xml.NewDecoder(r)
	d.CharsetReader = charset.NewReaderLabel
	d.Entity = xml.HTMLEntity
	return d
}

func (a *archive) xml(name string, v any) error {
	data, err := a.read(name)
	if err != nil {
		return err
	}
	if err = decoder(bytes.NewReader(data)).Decode(v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}
func hasToken(s, v string) bool {
	for part := range strings.FieldsSeq(s) {
		if part == v {
			return true
		}
	}
	return false
}

func parseEPUB(ir *model.BookIR, a *archive) error {
	var root struct {
		Files []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := a.xml("META-INF/container.xml", &root); err != nil {
		return err
	}
	if len(root.Files) == 0 {
		return errors.New("missing package path")
	}
	opfname := root.Files[0].Path
	data, err := a.read(opfname)
	if err != nil {
		return err
	}
	var pkg opf
	if err = decoder(bytes.NewReader(data)).Decode(&pkg); err != nil {
		return err
	}
	m, err := ebookmeta.UnmarshalOPF(data)
	if err != nil {
		return err
	}
	metadata(ir, m)
	for _, id := range pkg.Identifiers {
		if ir.ISBN == "" && strings.HasPrefix(strings.ToLower(id), "urn:isbn:") {
			ir.ISBN = id[9:]
		}
	}
	var coverID, coverPath, nav, ncx string
	for _, m := range pkg.Meta {
		if m.Name == "cover" {
			coverID = m.Content
		}
		if (m.Property == "rendition:layout" && strings.TrimSpace(m.Text) == "pre-paginated") || (m.Name == "fixed-layout" && m.Content == "true") {
			ir.ComplexLayout = true
		}
	}
	items := map[string]item{}
	for _, it := range pkg.Items {
		if it.ID == "" || items[it.ID].ID != "" {
			return errors.New("missing or duplicate manifest id")
		}
		it.Href = resolve(opfname, it.Href)
		items[it.ID] = it
		switch {
		case it.Href == "":
			continue
		case hasToken(it.Properties, "nav"):
			nav = it.Href
		case it.Type == "application/x-dtbncx+xml":
			if ncx == "" || it.ID == pkg.Spine.TOC {
				ncx = it.Href
			}
		case it.Type == "application/xhtml+xml" || it.Type == "text/html":
			continue
		default:
			if _, ok := ir.Resources[it.Href]; ok {
				continue
			}
			data, err := a.read(it.Href)
			if err != nil {
				return err
			}
			ir.Resources[it.Href] = model.IRResource{Path: it.Href, MediaType: it.Type, Data: data}
			if it.Type == "text/css" && complexCSS(string(data)) {
				ir.ComplexLayout = true
			}
			if hasToken(it.Properties, "cover-image") || it.ID == coverID {
				coverPath = it.Href
			}
		}
	}
	for _, ref := range pkg.Guide {
		if ref.Type == "cover" && coverPath == "" {
			name := resolve(opfname, ref.Href)
			if _, ok := ir.Resources[name]; ok {
				coverPath = name
			} else if a.files[name] != nil {
				d, err := a.document(name)
				if err != nil {
					return err
				}
				img := d.Find("img,image").First()
				coverPath = resolve(name, img.AttrOr("src", img.AttrOr("xlink:href", "")))
			}
		}
	}
	if coverPath == "" {
		for _, it := range pkg.Items {
			if strings.HasPrefix(it.Type, "image/") && strings.HasPrefix(strings.ToLower(path.Base(it.Href)), "cover.") {
				coverPath = it.Href
				break
			}
		}
	}
	if cover, ok := ir.Resources[coverPath]; ok {
		ir.CoverData = cover.Data
		ir.CoverMediaType = cover.MediaType
	}
	toc := map[string]label{}
	if ncx != "" && nav == "" {
		var tree struct {
			Points []navPoint `xml:"navMap>navPoint"`
		}
		if err := a.xml(ncx, &tree); err != nil {
			return err
		}
		addPoints(toc, ncx, tree.Points, 1)
	}
	if nav != "" {
		d, err := a.document(nav)
		if err != nil {
			return err
		}
		root := d.Find("nav").FilterFunction(func(_ int, s *goquery.Selection) bool {
			return hasToken(s.AttrOr("epub:type", ""), "toc") || s.AttrOr("role", "") == "doc-toc"
		}).First()
		if root.Length() == 0 {
			root = d.Find("nav").First()
		}
		root.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
			key := link(nav, s.AttrOr("href", ""))
			toc[key] = label{strings.TrimSpace(s.Text()), max(1, s.ParentsFiltered("ol").Length())}
		})
	}
	for _, ref := range pkg.Spine.Refs {
		it, ok := items[ref.ID]
		if !ok || it.Href == "" {
			return fmt.Errorf("unresolved spine item %q", ref.ID)
		}
		if it.Href == nav {
			continue
		}
		if hasToken(ref.Properties, "rendition:layout-pre-paginated") {
			ir.ComplexLayout = true
		}
		if strings.HasPrefix(it.Type, "image/") {
			ir.ComplexLayout = true
			ir.Chapters = append(ir.Chapters, model.IRChapter{Href: it.Href, Title: toc[it.Href].title, Blocks: []model.IRBlock{{Kind: model.IRBlockImage, ImageRef: it.Href}}})
			continue
		}
		doc, err := a.document(it.Href)
		if err != nil {
			return err
		}
		if err = htmlChapters(ir, doc, it.Href, toc); err != nil {
			return err
		}
	}
	return nil
}

func (a *archive) document(name string) (*goquery.Document, error) {
	data, err := a.read(name)
	if err != nil {
		return nil, err
	}
	return goquery.NewDocumentFromReader(bytes.NewReader(data))
}

func link(base, href string) string {
	p := resolve(base, href)
	if _, frag, ok := strings.Cut(href, "#"); ok && frag != "" {
		p += "#" + frag
	}
	return p
}

type navPoint struct {
	Text    string `xml:"navLabel>text"`
	Content struct {
		Src string `xml:"src,attr"`
	} `xml:"content"`
	Points []navPoint `xml:"navPoint"`
}

func addPoints(toc map[string]label, base string, points []navPoint, level int) {
	for _, p := range points {
		toc[link(base, p.Content.Src)] = label{strings.TrimSpace(p.Text), level}
		addPoints(toc, base, p.Points, level+1)
	}
}
