package source

import (
	"context"
	"encoding/xml"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
	"github.com/heartleo/zlib/core/model"
	"golang.org/x/net/html"
)

type Article struct{ Title, Byline, Text, URL string }

var debris = regexp.MustCompile(`(?i)(^|[-_\s])(ad|ads|adslot|advert|advertisement|advertising|banner|sponsor|sponsored|sidebar|share|social|related|comments?|cookie|promo|newsletter|navigation|menu|footer)([-_\s]|$)`)

// ExtractArticle returns plain text only. It scores text containers by prose
// length, paragraph count, link density and explicit author markup.
func ExtractArticle(htmlStr, baseURL string) (Article, error) {
	if len(htmlStr) > maxExtractBytes {
		return Article{}, errRuleLimit
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlStr))
	if err != nil {
		return Article{}, err
	}
	doc.Find("script,style,noscript,iframe,object,embed,svg,canvas,template,nav,footer,aside,form,button,[hidden],[aria-hidden='true'],[role='navigation'],[role='banner'],[role='contentinfo'],[role='complementary']").Remove()
	doc.Find("[id],[class],[style]").Each(func(_ int, s *goquery.Selection) {
		style := strings.ToLower(strings.ReplaceAll(s.AttrOr("style", ""), " ", ""))
		if debris.MatchString(s.AttrOr("id", "")+" "+s.AttrOr("class", "")) || strings.Contains(style, "display:none") || strings.Contains(style, "visibility:hidden") {
			s.Remove()
		}
	})
	article := Article{
		Title:  nonempty(doc.Find("meta[property='og:title']").AttrOr("content", ""), doc.Find("article h1,main h1").First().Text(), doc.Find("h1").First().Text(), doc.Find("title").First().Text()),
		Byline: nonempty(doc.Find("meta[name=author]").AttrOr("content", ""), doc.Find("[rel=author],.byline").First().Text()),
		URL:    nonempty(resolve(baseURL, doc.Find("link[rel=canonical]").AttrOr("href", "")), baseURL),
	}
	doc.Find("header,h1,.byline").Remove()
	var best *html.Node
	bestScore := 0
	// One post-order pass avoids rescanning deeply nested subtrees.
	var score func(*html.Node, bool) (int, int)
	score = func(n *html.Node, linked bool) (int, int) {
		if n.Type == html.TextNode {
			length := utf8.RuneCountInString(strings.TrimSpace(n.Data))
			if linked {
				return -length, 0
			}
			return length, 0
		}
		if n.Type != html.ElementNode {
			return 0, 0
		}
		length, paras := 0, 0
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			l, p := score(child, linked || n.Data == "a")
			length += l
			paras += p
		}
		if n.Data == "p" && length > 0 {
			paras++
		}
		weight := length + 24*paras
		switch n.Data {
		case "article":
			weight = weight*3 + 50
		case "main":
			weight = weight*2 + 30
		case "body":
			weight /= 2
		case "section", "div", "td":
		default:
			return length, paras
		}
		if weight > bestScore && length > 0 {
			best, bestScore = n, weight
		}
		return length, paras
	}
	body := doc.Find("body").Get(0)
	if body == nil {
		return article, ErrNotFound
	}
	score(body, false)
	if best == nil {
		best = body
	}
	var line strings.Builder
	var lines []string
	flush := func() {
		if s := strings.Join(strings.Fields(line.String()), " "); s != "" {
			lines = append(lines, s)
		}
		line.Reset()
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			line.WriteString(n.Data)
			return
		}
		switch n.Data {
		case "p", "div", "section", "blockquote", "pre", "li", "br", "h2", "h3", "h4", "h5", "h6", "tr", "article":
			flush()
			defer flush()
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(best)
	flush()
	article.Text = strings.Join(lines, "\n")
	if article.Text == "" {
		return article, ErrNotFound
	}
	return article, nil
}

type atomLink struct {
	Rel   string `xml:"rel,attr"`
	Href  string `xml:"href,attr"`
	Type  string `xml:"type,attr"`
	Title string `xml:"title,attr"`
	Text  string `xml:",chardata"`
}

type atomEntry struct {
	Base        string     `xml:"base,attr"`
	Title       string     `xml:"title"`
	Summary     string     `xml:"summary"`
	Description string     `xml:"description"`
	Content     string     `xml:"content"`
	Encoded     string     `xml:"encoded"`
	Links       []atomLink `xml:"link"`
	Authors     []struct {
		Name string `xml:"name"`
		Text string `xml:",chardata"`
	} `xml:"author"`
	Creator    string `xml:"creator"`
	Categories []struct {
		Term string `xml:"term,attr"`
		Text string `xml:",chardata"`
	} `xml:"category"`
}

func (e atomEntry) metadata(b *model.SourceBook) {
	b.Title = strings.TrimSpace(e.Title)
	b.Description = nonempty(e.Summary, e.Description, e.Content, e.Encoded)
	for _, a := range e.Authors {
		if name := nonempty(a.Name, a.Text); name != "" {
			b.Authors = append(b.Authors, name)
		}
	}
	if len(b.Authors) == 0 && e.Creator != "" {
		b.Authors = []string{e.Creator}
	}
	for _, c := range e.Categories {
		if v := nonempty(c.Term, c.Text); v != "" {
			b.Tags = append(b.Tags, v)
		}
	}
}

type RSSProvider struct{ webProvider }

func NewRSSProvider(cfg model.SourceConfig, c *SafeHTTPClient) *RSSProvider {
	return &RSSProvider{web(cfg, model.SourceKindRSS, c)}
}

func (p *RSSProvider) feed(ctx context.Context, ref string) ([]model.SourceBook, error) {
	data, base, err := p.fetch(ctx, ref)
	if err != nil {
		return nil, err
	}
	var f struct {
		XMLName xml.Name
		Base    string      `xml:"base,attr"`
		Entries []atomEntry `xml:"entry"`
		Items   []atomEntry `xml:"channel>item"`
	}
	if err = xml.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	entries := f.Entries
	switch f.XMLName.Local {
	case "rss":
		entries = f.Items
	case "feed":
	default:
		return nil, errors.New("source: expected an RSS or Atom feed")
	}
	if len(entries) > maxRows {
		return nil, errRuleLimit
	}
	out := make([]model.SourceBook, 0, len(entries))
	for i, e := range entries {
		b := p.book()
		e.metadata(&b)
		origin := nonempty(resolve(base, f.Base), base)
		origin = nonempty(resolve(origin, e.Base), origin)
		for _, l := range e.Links {
			if l.Rel == "" || l.Rel == "alternate" {
				if href := resolve(origin, nonempty(l.Href, l.Text)); href != "" {
					b.BookURL = href
					break
				}
			}
		}
		if b.BookURL == "" {
			b.BookURL = base + "#item-" + strconv.Itoa(i)
		}
		if full := nonempty(e.Encoded, e.Content); full != "" {
			b.Description = full
		}
		b.TOCURL = b.BookURL
		out = append(out, b)
	}
	return out, nil
}

func (p *RSSProvider) Categories(ctx context.Context) ([]model.SourceCategory, error) {
	books, err := p.feed(ctx, "")
	if err != nil {
		return nil, err
	}
	var out []model.SourceCategory
	seen := make(map[string]bool)
	for _, b := range books {
		for _, tag := range b.Tags {
			if !seen[tag] {
				out = append(out, model.SourceCategory{Name: tag, URL: tag})
				seen[tag] = true
			}
		}
	}
	return out, nil
}

func (p *RSSProvider) filter(ctx context.Context, category, query string, page int) ([]model.SourceBook, error) {
	if page > 1 {
		return nil, nil
	}
	books, err := p.feed(ctx, "")
	if err != nil {
		return nil, err
	}
	out := books[:0]
	for _, b := range books {
		if category != "" && !slices.Contains(b.Tags, category) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(b.Title+" "+strings.Join(b.Authors, " ")+" "+b.Description), strings.ToLower(query)) {
			continue
		}
		out = append(out, b)
	}
	return out, nil
}

func (p *RSSProvider) Search(ctx context.Context, query string, page int) ([]model.SourceBook, error) {
	return p.filter(ctx, "", query, page)
}
func (p *RSSProvider) Discover(ctx context.Context, category string, page int) ([]model.SourceBook, error) {
	return p.filter(ctx, category, "", page)
}

func (p *RSSProvider) GetDetail(ctx context.Context, ref string) (model.SourceBook, error) {
	books, err := p.feed(ctx, "")
	if err != nil {
		return model.SourceBook{}, err
	}
	for _, b := range books {
		if b.BookURL == ref {
			return b, nil
		}
	}
	return model.SourceBook{}, ErrNotFound
}

func (p *RSSProvider) GetTOC(ctx context.Context, ref string) ([]model.Chapter, error) {
	books, err := p.feed(ctx, "")
	if err != nil {
		return nil, err
	}
	var out []model.Chapter
	for _, b := range books {
		if ref == "" || ref == p.config.BaseURL || ref == b.BookURL {
			out = append(out, model.Chapter{ChapterIndex: len(out), Title: b.Title, Href: b.BookURL})
		}
	}
	if len(out) == 0 && ref != "" && ref != p.config.BaseURL {
		return nil, ErrNotFound
	}
	return out, nil
}

func (p *RSSProvider) GetContent(ctx context.Context, href string) (string, error) {
	u, err := url.Parse(href)
	if err != nil {
		return "", ErrUnsafeURL
	}
	if strings.HasPrefix(u.Fragment, "item-") {
		b, err := p.GetDetail(ctx, href)
		if err != nil {
			return "", err
		}
		a, err := ExtractArticle(b.Description, b.BookURL)
		return a.Text, err
	}
	data, base, err := p.fetch(ctx, href)
	if err != nil {
		return "", err
	}
	a, err := ExtractArticle(string(data), base)
	return a.Text, err
}
