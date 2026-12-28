package format

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"github.com/heartleo/zlib/core/model"
	node "golang.org/x/net/html"
)

func parseMarkup(ir *model.BookIR, r io.Reader, md bool) error {
	data, err := limited(r, maxPart)
	if err != nil {
		return err
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return fmt.Errorf("invalid markup encoding")
	}
	if md {
		data, err = markdown(data)
		if err != nil {
			return err
		}
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	ir.Title = strings.TrimSpace(doc.Find("head title").First().Text())
	ir.Language = doc.Find("html").AttrOr("lang", "")
	doc.Find("meta[name]").Each(func(_ int, s *goquery.Selection) {
		v := s.AttrOr("content", "")
		switch strings.ToLower(s.AttrOr("name", "")) {
		case "author", "dc.creator":
			ir.Authors = append(ir.Authors, v)
		case "description":
			ir.Description = v
		case "isbn":
			ir.ISBN = v
		}
	})
	if err = htmlChapters(ir, doc, "", nil); err != nil {
		return err
	}
	if ir.Title == "" && len(ir.Chapters) > 0 {
		ir.Title = ir.Chapters[0].Title
	}
	return nil
}

type label struct {
	title string
	level int
}

var layoutCSS = regexp.MustCompile(`(?i)(position\s*:\s*(?:absolute|fixed)|(?:-webkit-)?transform\s*:|display\s*:\s*(?:grid|flex)|grid-template|(?:width|height)\s*:\s*\d{3,}px|float\s*:\s*(?:left|right))`)

func complexCSS(css string) bool { return len(layoutCSS.FindAllStringIndex(css, 3)) >= 3 }

func htmlChapters(ir *model.BookIR, doc *goquery.Document, base string, toc map[string]label) error {
	css := doc.Find("style").Text()
	if complexCSS(css) || doc.Find("svg,canvas,iframe,video").Length() > 0 {
		ir.ComplexLayout = true
	}
	doc.Find("script,style,template,noscript,nav,[hidden]").Remove()
	body := doc.Find("body").First()
	if len(body.Nodes) == 0 {
		return fmt.Errorf("missing document body")
	}
	first := len(ir.Chapters)
	start := func(href string, l label) {
		ir.Chapters = append(ir.Chapters, model.IRChapter{Href: href, Title: l.title, Level: l.level, RawCSS: css})
	}
	if base != "" {
		start(base, toc[base])
	}
	var text strings.Builder
	kind, level := model.IRBlockParagraph, 0
	flush := func() {
		s := text.String()
		text.Reset()
		if kind == model.IRBlockCode || kind == model.IRBlockVerse {
			s = strings.Trim(s, "\r\n")
		} else {
			s = strings.Join(strings.Fields(s), " ")
		}
		if s == "" {
			return
		}
		if kind == model.IRBlockHeading && base != "" {
			c := &ir.Chapters[len(ir.Chapters)-1]
			if c.Title == "" {
				c.Title = s
				c.Level = level
			}
		}
		addBlock(ir, model.IRBlock{Kind: kind, Text: s, Level: level}, base == "" && level > 0 && level <= 2)
	}
	var inlineCSS strings.Builder
	var walk func(*node.Node) error
	walk = func(n *node.Node) error {
		if n.Type == node.TextNode {
			text.WriteString(n.Data)
			return nil
		}
		if n.Type != node.ElementNode {
			return nil
		}
		attrs := map[string]string{}
		for _, a := range n.Attr {
			attrs[a.Key] = a.Val
		}
		if style := attrs["style"]; style != "" {
			inlineCSS.WriteString(style)
			inlineCSS.WriteByte(';')
		}
		if id := attrs["id"]; id != "" && base != "" {
			href := base + "#" + id
			if l, ok := toc[href]; ok {
				flush()
				c := &ir.Chapters[len(ir.Chapters)-1]
				if len(c.Blocks) == 0 {
					c.Href = href
					c.Title = l.title
					c.Level = l.level
				} else {
					start(href, l)
				}
			}
		}
		old, oldLevel := kind, level
		next, nextLevel, block := kind, level, true
		switch n.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			next = model.IRBlockHeading
			nextLevel = int(n.Data[1] - '0')
		case "blockquote":
			next = model.IRBlockQuote
		case "pre":
			next = model.IRBlockCode
		case "img", "image":
			flush()
			ref := attrs["src"]
			if ref == "" {
				ref = attrs["href"]
			}
			if ref == "" {
				ref = attrs["xlink:href"]
			}
			if ref == "" {
				return nil
			}
			if strings.HasPrefix(ref, "data:image/") {
				head, encoded, ok := strings.Cut(ref, ",")
				if !ok || !strings.HasSuffix(head, ";base64") {
					return fmt.Errorf("invalid inline image")
				}
				data, err := base64.StdEncoding.DecodeString(encoded)
				if err != nil {
					return err
				}
				ref = fmt.Sprintf("inline-%d", len(ir.Resources))
				ir.Resources[ref] = model.IRResource{Path: ref, MediaType: strings.TrimSuffix(head[5:], ";base64"), Data: data}
			} else if resolved := resolve(base, ref); resolved != "" {
				ref = resolved
			}
			addBlock(ir, model.IRBlock{Kind: model.IRBlockImage, ImageRef: ref, Alt: attrs["alt"]}, false)
			return nil
		case "hr":
			flush()
			addBlock(ir, model.IRBlock{Kind: model.IRBlockDivider}, false)
			return nil
		case "br":
			if kind == model.IRBlockCode || kind == model.IRBlockVerse {
				text.WriteByte('\n')
			} else {
				flush()
			}
			return nil
		case "p", "div", "section", "article", "li", "aside", "figure", "figcaption", "tr", "dt", "dd", "header", "footer", "address", "main":
		case "td", "th":
			text.WriteByte(' ')
			block = false
		default:
			block = false
		}
		roles := strings.Fields(strings.ToLower(attrs["class"] + " " + attrs["epub:type"] + " " + attrs["role"]))
		for _, role := range roles {
			switch role {
			case "footnote", "doc-footnote", "endnote", "doc-endnote":
				next = model.IRBlockFootnote
				block = true
			case "verse", "poem", "poetry", "stanza":
				next = model.IRBlockVerse
				block = true
			}
		}
		if block {
			flush()
			kind, level = next, nextLevel
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			if err := walk(ch); err != nil {
				return err
			}
		}
		if block {
			flush()
			kind, level = old, oldLevel
		}
		return nil
	}
	if err := walk(body.Nodes[0]); err != nil {
		return err
	}
	flush()
	if complexCSS(inlineCSS.String()) {
		ir.ComplexLayout = true
	}
	if base != "" && len(ir.Chapters) > first {
		c := &ir.Chapters[first]
		if c.Title == "" {
			c.Title = strings.TrimSpace(doc.Find("title").First().Text())
		}
		if len(c.Blocks) == 0 && len(ir.Chapters) == first+1 {
			ir.Chapters = ir.Chapters[:first]
		}
	}
	return nil
}

var (
	atx        = regexp.MustCompile(`^(#{1,6})\s+(.+)$`)
	mdLink     = regexp.MustCompile(`(!?)\[([^\]]*)\]\(([^)]+)\)`)
	mdList     = regexp.MustCompile(`^(?:[-+*]|\d+\.)\s+`)
	mdEmphasis = regexp.MustCompile("(?:`([^`]+)`" + `|\*\*(.+?)\*\*|__(.+?)__|\*([^*]+)\*)`)
)

func inline(s string) string {
	s = mdEmphasis.ReplaceAllString(html.EscapeString(s), "$1$2$3$4")
	return mdLink.ReplaceAllStringFunc(s, func(m string) string {
		g := mdLink.FindStringSubmatch(m)
		if g[1] == "!" {
			return `<img alt="` + g[2] + `" src="` + g[3] + `"/>`
		}
		return g[2]
	})
}

// markdown translates block syntax into the same safe semantic subset as HTML.
// Escaping first prevents literal markup in code and prose from becoming nodes.
func markdown(data []byte) ([]byte, error) {
	sc := lines(bytes.NewReader(data))
	var out bytes.Buffer
	var para []string
	var fence string
	emit := func(tag, s string) { fmt.Fprintf(&out, "<%s>%s</%s>\n", tag, inline(s), tag) }
	flush := func() {
		if len(para) > 0 {
			emit("p", strings.Join(para, " "))
			para = nil
		}
	}
	for sc.Scan() {
		raw := sc.Text()
		s := strings.TrimSpace(raw)
		if fence != "" {
			if strings.HasPrefix(s, fence) {
				out.WriteString("</code></pre>")
				fence = ""
			} else {
				out.WriteString(html.EscapeString(raw))
				out.WriteByte('\n')
			}
			continue
		}
		switch {
		case s == "":
			flush()
		case strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~"):
			flush()
			fence = s[:3]
			out.WriteString("<pre><code>")
		case atx.MatchString(s):
			flush()
			h := atx.FindStringSubmatch(s)
			emit(fmt.Sprintf("h%d", len(h[1])), strings.TrimSuffix(h[2], " #"))
		case len(para) == 1 && len(s) >= 2 && (strings.Trim(s, "=") == "" || strings.Trim(s, "-") == ""):
			tag := "h1"
			if s[0] == '-' {
				tag = "h2"
			}
			emit(tag, para[0])
			para = nil
		case s == "***" || s == "___" || (len(s) >= 3 && strings.Trim(s, "-") == ""):
			flush()
			out.WriteString("<hr/>")
		case strings.HasPrefix(s, ">"):
			flush()
			emit("blockquote", strings.TrimSpace(s[1:]))
		case mdList.MatchString(s):
			flush()
			emit("p", mdList.ReplaceAllString(s, ""))
		default:
			para = append(para, s)
		}
	}
	if fence != "" {
		out.WriteString("</code></pre>")
	}
	flush()
	return out.Bytes(), sc.Err()
}
