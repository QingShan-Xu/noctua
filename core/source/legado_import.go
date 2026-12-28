package source

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/heartleo/zlib/core/model"
)

// The import allowlist deliberately excludes login scripts, cookies, request
// headers, and executable initialization hooks. Import never runs a rule.
type legadoSource struct {
	URL        string    `json:"bookSourceUrl"`
	Name       string    `json:"bookSourceName"`
	Group      string    `json:"bookSourceGroup,omitempty"`
	Enabled    *bool     `json:"enabled,omitempty"`
	Order      int       `json:"customOrder,omitempty"`
	SearchURL  string    `json:"searchUrl,omitempty"`
	ExploreURL string    `json:"exploreUrl,omitempty"`
	Search     bookRules `json:"ruleSearch"`
	Explore    bookRules `json:"ruleExplore"`
	Detail     bookRules `json:"ruleBookInfo"`
	TOC        struct {
		List string `json:"chapterList"`
		Name string `json:"chapterName"`
		URL  string `json:"chapterUrl"`
	} `json:"ruleToc"`
	Content struct {
		Text    string `json:"content"`
		Replace string `json:"replaceRegex,omitempty"`
	} `json:"ruleContent"`
}

type bookRules struct {
	List        string `json:"bookList,omitempty"`
	Title       string `json:"name,omitempty"`
	Author      string `json:"author,omitempty"`
	URL         string `json:"bookUrl,omitempty"`
	Cover       string `json:"coverUrl,omitempty"`
	Description string `json:"intro,omitempty"`
	TOC         string `json:"tocUrl,omitempty"`
	Latest      string `json:"lastChapter,omitempty"`
	Words       string `json:"wordCount,omitempty"`
	Kind        string `json:"kind,omitempty"`
}

// ImportLegado accepts a v3 source or array. Source identity follows the
// base URL so reimporting edited rules can replace the same registration.
func ImportLegado(data []byte) ([]model.SourceConfig, error) {
	if len(data) > maxExtractBytes {
		return nil, errRuleLimit
	}
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if !json.Valid(data) || (data[0] != '[' && data[0] != '{') {
		return nil, errors.New("source: expected a Legado object or nonempty array")
	}
	if data[0] == '{' {
		data = append(append([]byte{'['}, data...), ']')
	}
	// Decode one definition at a time. An array of tiny invalid objects
	// must not allocate a whole slice of large rule structures.
	dec := json.NewDecoder(bytes.NewReader(data))
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	var out []model.SourceConfig
	for i := 0; dec.More(); i++ {
		if i >= maxRows {
			return nil, errRuleLimit
		}
		var d legadoSource
		if err := dec.Decode(&d); err != nil {
			return nil, fmt.Errorf("source: invalid Legado definition at index %d", i)
		}
		d.URL = resolve("", d.URL)
		d.Name = strings.TrimSpace(d.Name)
		if d.URL == "" || d.Name == "" {
			return nil, fmt.Errorf("source: invalid Legado name or URL at index %d", i)
		}
		raw, err := json.Marshal(d)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256([]byte(d.URL))
		out = append(out, model.SourceConfig{
			ID: fmt.Sprintf("legado-%x", sum[:16]), Kind: model.SourceKindRule,
			BaseURL: d.URL, Name: d.Name, Group: d.Group, ConfigJSON: string(raw),
			Enabled: d.Enabled == nil || *d.Enabled, Priority: d.Order,
		})
	}
	if len(out) == 0 {
		return nil, errors.New("source: empty Legado array")
	}
	return out, nil
}

type RuleProvider struct {
	webProvider
	def    legadoSource
	engine RuleEngine
}

func NewRuleProvider(config model.SourceConfig, client *SafeHTTPClient) (*RuleProvider, error) {
	p := &RuleProvider{webProvider: web(config, model.SourceKindRule, client)}
	if len(config.ConfigJSON) > maxExtractBytes {
		return nil, errRuleLimit
	}
	if err := json.Unmarshal([]byte(config.ConfigJSON), &p.def); err != nil || p.def.Name == "" || resolve("", config.BaseURL) == "" {
		return nil, errors.New("source: invalid rule configuration")
	}
	return p, nil
}

var exploreSeparator = regexp.MustCompile(`\s*(?:&&|\r?\n)\s*`)

func (p *RuleProvider) Categories(ctx context.Context) ([]model.SourceCategory, error) {
	var out []model.SourceCategory
	for _, row := range exploreSeparator.Split(p.def.ExploreURL, -1) {
		if row == "" {
			continue
		}
		name, target, ok := strings.Cut(row, "::")
		if !ok {
			name, target = p.Name(), row
		}
		out = append(out, model.SourceCategory{Name: strings.TrimSpace(name), URL: strings.TrimSpace(target)})
	}
	return out, ctx.Err()
}

func (p *RuleProvider) Discover(ctx context.Context, category string, page int) ([]model.SourceBook, error) {
	if category == "" {
		cats, err := p.Categories(ctx)
		if err != nil {
			return nil, err
		}
		if len(cats) == 0 {
			return nil, ErrNotFound
		}
		category = cats[0].URL
	}
	rules := p.def.Explore
	if rules.List == "" {
		rules = p.def.Search
	}
	return p.books(ctx, category, "", page, rules)
}

func (p *RuleProvider) Search(ctx context.Context, query string, page int) ([]model.SourceBook, error) {
	if p.def.SearchURL == "" {
		return nil, ErrNoSearch
	}
	return p.books(ctx, p.def.SearchURL, query, page, p.def.Search)
}

func (p *RuleProvider) books(ctx context.Context, template, key string, page int, r bookRules) ([]model.SourceBook, error) {
	if r.Title == "" || r.URL == "" {
		return nil, errors.New("source: incomplete book rules")
	}
	if strings.Contains(template, ",{") || strings.HasPrefix(template, "@js:") {
		return nil, errors.New("source: only declarative GET templates are supported")
	}
	target := strings.NewReplacer("{{key}}", url.QueryEscape(key), "{{page}}", strconv.Itoa(max(1, page))).Replace(template)
	data, base, err := p.fetch(ctx, target)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	rows, err := p.engine.extract(ctx, string(data), r.List, base, true)
	if err != nil {
		return nil, err
	}
	var out []model.SourceBook
	for _, row := range rows {
		b, err := p.parseBook(ctx, row, base, r)
		if err != nil {
			return nil, err
		}
		if b.Title != "" && b.BookURL != "" {
			out = append(out, b)
		}
	}
	return out, nil
}

func (p *RuleProvider) parseBook(ctx context.Context, row, base string, r bookRules) (model.SourceBook, error) {
	b := p.book()
	var author, kind string
	for _, field := range []struct {
		rule string
		dest *string
	}{
		{r.Title, &b.Title}, {r.Author, &author}, {r.URL, &b.BookURL}, {r.Cover, &b.CoverURL}, {r.Description, &b.Description},
		{r.TOC, &b.TOCURL}, {r.Latest, &b.LatestChapter}, {r.Words, &b.WordCount}, {r.Kind, &kind},
	} {
		if field.rule == "" {
			continue
		}
		values, err := p.engine.Extract(ctx, row, field.rule, base)
		if err != nil {
			return b, err
		}
		if len(values) > 0 {
			*field.dest = values[0]
		}
	}
	if author != "" {
		b.Authors = []string{author}
	}
	if kind != "" {
		b.Tags = strings.FieldsFunc(kind, func(r rune) bool { return strings.ContainsRune(",，、|", r) })
	}
	b.BookURL = resolve(base, b.BookURL)
	b.CoverURL = resolve(base, b.CoverURL)
	b.TOCURL = resolve(base, b.TOCURL)
	return b, nil
}

func (p *RuleProvider) GetDetail(ctx context.Context, bookURL string) (model.SourceBook, error) {
	data, base, err := p.fetch(ctx, bookURL)
	if err != nil {
		return model.SourceBook{}, err
	}
	b, err := p.parseBook(ctx, string(data), base, p.def.Detail)
	b.BookURL = nonempty(b.BookURL, base)
	b.TOCURL = nonempty(b.TOCURL, b.BookURL)
	return b, err
}

func (p *RuleProvider) GetTOC(ctx context.Context, tocURL string) ([]model.Chapter, error) {
	data, base, err := p.fetch(ctx, tocURL)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r := p.def.TOC
	if r.List == "" || r.Name == "" || r.URL == "" {
		return nil, errors.New("source: incomplete chapter rules")
	}
	rows, err := p.engine.extract(ctx, string(data), r.List, base, true)
	if err != nil {
		return nil, err
	}
	var out []model.Chapter
	for _, row := range rows {
		titles, err := p.engine.Extract(ctx, row, r.Name, base)
		if err != nil {
			return nil, err
		}
		links, err := p.engine.Extract(ctx, row, r.URL, base)
		if err != nil {
			return nil, err
		}
		if len(titles) > 0 && len(links) > 0 {
			if href := resolve(base, links[0]); href != "" {
				out = append(out, model.Chapter{ChapterIndex: len(out), Title: titles[0], Href: href})
			}
		}
	}
	return out, nil
}

func (p *RuleProvider) GetContent(ctx context.Context, href string) (string, error) {
	rule := p.def.Content.Text
	if rule == "" {
		return "", errors.New("source: missing content rule")
	}
	data, base, err := p.fetch(ctx, href)
	if err != nil {
		return "", err
	}
	values, err := p.engine.Extract(ctx, string(data), rule, base)
	if err != nil {
		return "", err
	}
	if len(values) == 0 {
		return "", ErrNotFound
	}
	text := strings.Join(values, "\n")
	if r := p.def.Content.Replace; r != "" {
		values, err = p.engine.Extract(ctx, text, "##"+strings.TrimPrefix(r, "##"), base)
		if err != nil {
			return "", err
		}
		text = strings.Join(values, "\n")
	}
	return text, nil
}
