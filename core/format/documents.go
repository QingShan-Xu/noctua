package format

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/heartleo/zlib/core/model"
)

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func parseFB2(ir *model.BookIR, r io.Reader) error {
	data, err := limited(r, maxExpanded)
	if err != nil {
		return err
	}
	d := decoder(bytes.NewReader(data))
	var cover string
	var stack []string
	var buf strings.Builder
	var authors []string
	var notes, root bool
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch e := tok.(type) {
		case xml.StartElement:
			name := e.Name.Local
			if len(stack) == 0 {
				if name != "FictionBook" || root {
					return errors.New("expected FictionBook")
				}
				root = true
			}
			if len(stack) > 128 {
				return errors.New("FB2 nesting too deep")
			}
			stack = append(stack, name)
			switch name {
			case "body":
				notes = attr(e, "name") == "notes"
			case "author":
				authors = nil
			case "image":
				ref := strings.TrimPrefix(attr(e, "href"), "#")
				if slices.Contains(stack, "coverpage") {
					cover = ref
				} else if slices.Contains(stack, "body") && ref != "" {
					addBlock(ir, model.IRBlock{Kind: model.IRBlockImage, ImageRef: ref, Alt: attr(e, "alt")}, false)
				}
			case "binary":
				var encoded string
				if err = d.DecodeElement(&encoded, &e); err != nil {
					return err
				}
				stack = stack[:len(stack)-1]
				img, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(encoded), ""))
				if err != nil {
					return err
				}
				id := attr(e, "id")
				ir.Resources[id] = model.IRResource{Path: id, MediaType: attr(e, "content-type"), Data: img}
			case "p", "v", "subtitle", "book-title", "first-name", "middle-name", "last-name", "nickname", "lang", "publisher", "isbn":
				buf.Reset()
			}
		case xml.CharData:
			buf.Write(e)
		case xml.EndElement:
			name := e.Name.Local
			s := strings.TrimSpace(buf.String())
			switch name {
			case "book-title":
				if slices.Contains(stack, "title-info") {
					ir.Title = s
				}
			case "first-name", "middle-name", "last-name", "nickname":
				if s != "" {
					authors = append(authors, s)
				}
			case "author":
				if len(authors) > 0 && slices.Contains(stack, "title-info") {
					ir.Authors = append(ir.Authors, strings.Join(authors, " "))
				}
			case "lang":
				if slices.Contains(stack, "title-info") {
					ir.Language = s
				}
			case "publisher":
				ir.Publisher = s
			case "isbn":
				ir.ISBN = s
			case "p", "v", "subtitle":
				if slices.Contains(stack, "annotation") {
					ir.Description = strings.TrimSpace(ir.Description + "\n" + s)
				} else if slices.Contains(stack, "body") && s != "" {
					b := model.IRBlock{Kind: model.IRBlockParagraph, Text: s}
					switch {
					case notes:
						b.Kind = model.IRBlockFootnote
					case slices.Contains(stack, "title") || name == "subtitle":
						b.Kind = model.IRBlockHeading
						for _, v := range stack {
							if v == "section" {
								b.Level++
							}
						}
						b.Level = max(1, b.Level)
					case name == "v":
						b.Kind = model.IRBlockVerse
					case slices.Contains(stack, "cite") || slices.Contains(stack, "epigraph"):
						b.Kind = model.IRBlockQuote
					}
					addBlock(ir, b, b.Kind == model.IRBlockHeading && name != "subtitle")
				}
			}
			stack = stack[:len(stack)-1]
		}
	}
	if c, ok := ir.Resources[cover]; ok {
		ir.CoverData = c.Data
		ir.CoverMediaType = c.MediaType
	}
	return nil
}

var wordHeading = regexp.MustCompile(`(?i)^(?:heading|标题)\s*([1-6])$`)

func parseDOCX(ir *model.BookIR, a *archive) error {
	if a.files["docProps/core.xml"] != nil {
		var props struct {
			Title       string `xml:"title"`
			Author      string `xml:"creator"`
			Description string `xml:"description"`
			Language    string `xml:"language"`
		}
		if err := a.xml("docProps/core.xml", &props); err != nil {
			return err
		}
		ir.Title = props.Title
		ir.Description = props.Description
		ir.Language = props.Language
		if props.Author != "" {
			ir.Authors = []string{props.Author}
		}
	}
	const name = "word/document.xml"
	refs := map[string]string{}
	const rels = "word/_rels/document.xml.rels"
	if a.files[rels] != nil {
		var relationships struct {
			Links []struct {
				ID     string `xml:"Id,attr"`
				Target string `xml:"Target,attr"`
			} `xml:"Relationship"`
		}
		if err := a.xml(rels, &relationships); err != nil {
			return err
		}
		for _, l := range relationships.Links {
			refs[l.ID] = resolve(name, l.Target)
		}
	}
	for p := range a.files {
		if strings.HasPrefix(p, "word/media/") || strings.HasPrefix(p, "docProps/thumbnail.") {
			data, err := a.read(p)
			if err != nil {
				return err
			}
			if mt := imageType(p, data); mt != "" {
				ir.Resources[p] = model.IRResource{Path: p, MediaType: mt, Data: data}
				if strings.HasPrefix(p, "docProps/") {
					ir.CoverData = data
					ir.CoverMediaType = mt
				}
			}
		}
	}
	data, err := a.read(name)
	if err != nil {
		return err
	}
	d := decoder(bytes.NewReader(data))
	var buf strings.Builder
	var style string
	var body, inP, document bool
	flush := func() {
		s := strings.TrimSpace(buf.String())
		buf.Reset()
		if s == "" {
			return
		}
		b := model.IRBlock{Kind: model.IRBlockParagraph, Text: s}
		if m := wordHeading.FindStringSubmatch(style); m != nil {
			b.Kind = model.IRBlockHeading
			b.Level = int(m[1][0] - '0')
		} else if strings.EqualFold(style, "Title") {
			b.Kind = model.IRBlockHeading
			b.Level = 1
			if ir.Title == "" {
				ir.Title = s
			}
		} else if strings.Contains(strings.ToLower(style), "quote") {
			b.Kind = model.IRBlockQuote
		}
		addBlock(ir, b, b.Level > 0 && b.Level <= 2)
	}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch e := tok.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "document":
				document = true
			case "body":
				body = document
			case "p":
				inP = body
				style = ""
			case "pStyle":
				style = attr(e, "val")
			case "t":
				if inP {
					var s string
					if err := d.DecodeElement(&s, &e); err != nil {
						return err
					}
					buf.WriteString(s)
				}
			case "br", "cr":
				if inP {
					buf.WriteByte('\n')
				}
			case "tab":
				if inP {
					buf.WriteByte('\t')
				}
			case "blip", "imagedata":
				ref := refs[attr(e, "embed")]
				if ref == "" {
					ref = refs[attr(e, "id")]
				}
				if inP && ref != "" {
					flush()
					addBlock(ir, model.IRBlock{Kind: model.IRBlockImage, ImageRef: ref}, false)
				}
			}
		case xml.EndElement:
			switch e.Name.Local {
			case "p":
				flush()
				inP = false
			case "body":
				body = false
			}
		}
	}
	return nil
}

var numbers = regexp.MustCompile(`\d+|\D+`)

func naturalCompare(x, y string) int {
	a, b := numbers.FindAllString(strings.ToLower(x), -1), numbers.FindAllString(strings.ToLower(y), -1)
	for i := 0; i < min(len(a), len(b)); i++ {
		u, v := a[i], b[i]
		if u[0] >= '0' && u[0] <= '9' && v[0] >= '0' && v[0] <= '9' {
			u = strings.TrimLeft(u, "0")
			v = strings.TrimLeft(v, "0")
			if len(u) != len(v) {
				return len(u) - len(v)
			}
		}
		if u != v {
			return strings.Compare(u, v)
		}
	}
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(x, y)
}
func parseCBZ(ir *model.BookIR, a *archive) error {
	var names []string
	for n := range a.files {
		if strings.HasPrefix(n, "__MACOSX/") || strings.HasPrefix(path.Base(n), ".") {
			continue
		}
		switch strings.ToLower(path.Ext(n)) {
		case ".jpg", ".jpeg", ".png", ".gif", ".webp":
			names = append(names, n)
		}
	}
	slices.SortFunc(names, naturalCompare)
	ir.ComplexLayout = true
	for i, n := range names {
		data, err := a.read(n)
		if err != nil {
			return err
		}
		mt := imageType(n, data)
		if mt == "" {
			return fmt.Errorf("invalid comic image %q", n)
		}
		if i == 0 {
			ir.CoverData = data
			ir.CoverMediaType = mt
		}
		ir.Resources[n] = model.IRResource{Path: n, Data: data, MediaType: mt}
		ir.Chapters = append(ir.Chapters, model.IRChapter{Href: n, Title: "Page " + strconv.Itoa(i+1), Blocks: []model.IRBlock{{Kind: model.IRBlockImage, ImageRef: n, Alt: path.Base(n)}}})
	}
	return nil
}
