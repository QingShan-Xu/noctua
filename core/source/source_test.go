package source

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/heartleo/zlib/core/model"
)

func localClient() *SafeHTTPClient { return &SafeHTTPClient{AllowLoopbackForTests: true} }

func TestLegadoImport(t *testing.T) {
	def := `{"bookSourceUrl":"https://reader.example","bookSourceName":"Shelf","enabled":false,"bookSourceGroup":"Stories","customOrder":7,"header":"fixture","loginUrl":"fixture","ruleContent":{"content":"tag.p@text"}}`
	one, err := ImportLegado([]byte(def))
	if err != nil || len(one) != 1 {
		t.Fatal(one, err)
	}
	c := one[0]
	if c.Name != "Shelf" || c.Kind != model.SourceKindRule || c.Group != "Stories" || c.ID == "" || c.Enabled || c.Priority != 7 || strings.Contains(c.ConfigJSON, "fixture") || !strings.Contains(c.ConfigJSON, "tag.p") {
		t.Fatal(c)
	}
	many, err := ImportLegado([]byte("[" + def + `,{"bookSourceUrl":"https://books.test","bookSourceName":"Second"}]`))
	if err != nil || len(many) != 2 || many[0].ID != c.ID || !many[1].Enabled || many[1].ID == c.ID {
		t.Fatal(many, err)
	}
	for _, bad := range []string{"", "[", "null", "[]", "{}", `{"bookSourceUrl":"file:fixture","bookSourceName":"Bad"}`} {
		if _, err := ImportLegado([]byte(bad)); err == nil {
			t.Fatal("accepted invalid import")
		}
	}
}

func TestRuleChains(t *testing.T) {
	e := RuleEngine{}
	html := `<div class="foo"><a href="/one">Title 1</a><p>hello <b>there</b></p><a href="two">Title 2</a><img src="a.jpg"></div>`
	json := `{"data":{"list":[{"title":"One"},{"title":"Two"}]}}`
	for _, tc := range []struct {
		input, rule string
		want        []string
	}{
		{html, "class.foo@tag.a@text", []string{"Title 1", "Title 2"}},
		{html, "tag.p@html", []string{"hello <b>there</b>"}},
		{html, "@css:div.foo > a@href", []string{"https://books.test/one", "https://books.test/shelf/two"}},
		{html, "tag.img@src", []string{"https://books.test/shelf/a.jpg"}},
		{html, `class.foo@tag.a.1@text##Title (\d)##part-$1@js:result.toUpperCase()`, []string{"PART-2"}},
		{json, "$.data.list[*].title", []string{"One", "Two"}},
		{json, `$.data['list'][1].title@js:java.base64Decode(java.base64Encode(result))`, []string{"Two"}},
		{"One Two", "##One ##", []string{"Two"}},
		{"empty", "@css:.missing@text", []string{}},
	} {
		got, err := e.Extract(t.Context(), tc.input, tc.rule, "https://books.test/shelf/")
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("%s: %v %v", tc.rule, got, err)
		}
	}
	for _, bad := range []string{"@css:div[", "##[##", "$.data.list[-1]", "##broken"} {
		if _, err := e.Extract(t.Context(), json, bad, ""); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestRuleProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			if r.URL.Query().Get("q") != "A & B" || r.URL.Query().Get("page") != "2" {
				t.Error("incorrect template substitution")
			}
			fmt.Fprint(w, `<div class="book"><a href="/detail">Story</a><span>Author</span></div>`)
		case "/hot":
			fmt.Fprint(w, `<div class="book"><a href="/detail">New</a></div>`)
		case "/detail":
			fmt.Fprint(w, `<h1>Story</h1><a href="/toc">Read</a>`)
		case "/toc":
			fmt.Fprint(w, `{"chapters":[{"title":"Start","url":"read/1"}]}`)
		case "/read/1":
			fmt.Fprint(w, `<p>first</p><p>second [ad]</p>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	cfg, err := ImportLegado([]byte(fmt.Sprintf(`{
 "bookSourceUrl":%q,"bookSourceName":"Local","searchUrl":"/search?q={{key}}&page={{page}}","exploreUrl":"New::/hot",
 "ruleSearch":{"bookList":"class.book","name":"tag.a@text","bookUrl":"tag.a@href","author":"tag.span@text"},
 "ruleBookInfo":{"name":"tag.h1@text","tocUrl":"tag.a@href"},
 "ruleToc":{"chapterList":"$.chapters[*]","chapterName":"$.title","chapterUrl":"$.url"},
 "ruleContent":{"content":"tag.p@text","replaceRegex":"## \\[ad\\]##"}
 }`, srv.URL)))
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewRuleProvider(cfg[0], localClient())
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	hits, err := p.Search(ctx, "A & B", 2)
	if err != nil || len(hits) != 1 || hits[0].Title != "Story" || hits[0].SourceID != p.ID() || !slices.Equal(hits[0].Authors, []string{"Author"}) {
		t.Fatal(hits, err)
	}
	hot, err := p.Discover(ctx, "", 1)
	if err != nil || len(hot) != 1 || hot[0].Title != "New" {
		t.Fatal(hot, err)
	}
	detail, err := p.GetDetail(ctx, hits[0].BookURL)
	if err != nil || detail.TOCURL != srv.URL+"/toc" {
		t.Fatal(detail, err)
	}
	chapters, err := p.GetTOC(ctx, detail.TOCURL)
	if err != nil || len(chapters) != 1 || chapters[0].Title != "Start" {
		t.Fatal(chapters, err)
	}
	text, err := p.GetContent(ctx, chapters[0].Href)
	if err != nil || text != "first\nsecond" {
		t.Fatal(text, err)
	}
}

func TestJSSandbox(t *testing.T) {
	s := JSSandbox{}
	ctx := t.Context()
	for _, tc := range []struct{ script, want string }{
		{`result + baseUrl`, "abchttps://reader.example"},
		{`java.base64Decode(java.base64Encode("文字"))`, "文字"},
		{`result.split("").reverse().join("-")`, "c-b-a"},
		{`java.md5(result)`, "900150983cd24fb0d6963f7d28e17f72"},
		{`java.encodeURI("a & b")`, "a%20%26%20b"},
		{`typeof require + typeof process + typeof fetch + typeof os + typeof java.io + typeof exec`, strings.Repeat("undefined", 6)},
		{`globalThis.persist = "no"`, "no"},
		{`typeof persist`, "undefined"},
	} {
		got, err := s.Run(ctx, tc.script, "abc", "https://reader.example")
		if err != nil || got != tc.want {
			t.Fatalf("%s: %q %v", tc.script, got, err)
		}
	}
	for _, unsafe := range []string{`java.base64Decode("!")`, `require("fs")`, `function f(){f()} f()`, `({toString(){while(true){}}})`, `throw "fixture"`, `"x".repeat(1e9)`, `Array(270000).join(" ")`} {
		if _, err := s.Run(ctx, unsafe, "", ""); !errors.Is(err, ErrJSExecution) {
			t.Errorf("unexpected error for %q: %v", unsafe, err)
		}
	}
	s.MaxOutputBytes = 4
	if _, err := s.Run(ctx, `"文字"`, "", ""); !errors.Is(err, ErrJSLimit) {
		t.Fatal(err)
	}
}

func TestJSInterrupt(t *testing.T) {
	s := JSSandbox{Timeout: 25 * time.Millisecond}
	for range cap(jsSlots) + 1 {
		start := time.Now()
		_, err := s.Run(t.Context(), "while(true){}", "", "")
		elapsed := time.Since(start)
		if !errors.Is(err, ErrJSTimeout) || elapsed < s.Timeout || elapsed > 500*time.Millisecond {
			t.Fatalf("infinite loop: %v after %v", err, elapsed)
		}
	}
	// Leaking timed-out executions would exhaust all VM slots.
	if got, err := (JSSandbox{Timeout: time.Second}).Run(t.Context(), "1+1", "", ""); err != nil || got != "2" {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Run(ctx, "while(true){}", "", ""); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestSSRFGuard(t *testing.T) {
	c := &SafeHTTPClient{}
	for _, ip := range []string{"10.0.0.1", "172.16.0.1", "172.31.255.255", "192.168.0.1", "127.0.0.1", "169.254.169.254", "100.100.100.200", "0.0.0.0", "224.0.0.1", "::", "::1", "fc00::1", "fd00::1", "fe80::1", "::ffff:127.0.0.1", "64:ff9b::7f00:1"} {
		addr := netip.MustParseAddr(ip)
		if c.allowed(addr) || localClient().allowed(addr) != addr.Unmap().IsLoopback() {
			t.Errorf("wrong address policy for %s", ip)
		}
	}
	for _, bad := range []string{"file:fixture", "https://user@books.test", "http://[::1]", "http://[::ffff:127.0.0.1]", "http://127.0.0.1"} {
		if _, err := c.Get(t.Context(), bad); !errors.Is(err, ErrUnsafeURL) {
			t.Errorf("unexpected result for %q: %v", bad, err)
		}
	}
}

func TestHTTPBoundaries(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, h := range []string{"Referer", "Authorization", "Cookie"} {
			if r.Header.Get(h) != "" {
				t.Errorf("forwarded %s", h)
			}
		}
		fmt.Fprint(w, "safe")
	}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jump":
			http.Redirect(w, r, other.URL, http.StatusFound)
		case "/again":
			http.Redirect(w, r, "/jump", http.StatusFound)
		case "/bad":
			http.Redirect(w, r, "http://[::ffff:0.0.0.0]/", http.StatusFound)
		case "/chunked":
			w.(http.Flusher).Flush()
			fmt.Fprint(w, "large")
		case "/large":
			fmt.Fprint(w, "large")
		case "/gzip":
			w.Header().Set("Content-Encoding", "gzip")
			z := gzip.NewWriter(w)
			fmt.Fprint(z, strings.Repeat("x", 2048))
			z.Close()
		case "/slow":
			<-r.Context().Done()
		default:
			http.Error(w, "fixture", 404)
		}
	}))
	defer srv.Close()
	c := &SafeHTTPClient{MaxResponseBytes: 4, MaxRedirects: 1, AllowLoopbackForTests: true}
	if body, err := c.Get(t.Context(), srv.URL+"/jump?q=fixture"); err != nil || string(body) != "safe" {
		t.Fatal(string(body), err)
	}
	for path, want := range map[string]error{"/again": ErrRedirectLimit, "/bad": ErrUnsafeURL, "/large": ErrResponseTooLarge, "/chunked": ErrResponseTooLarge, "/gzip": ErrResponseTooLarge} {
		if _, err := c.Get(t.Context(), srv.URL+path); !errors.Is(err, want) {
			t.Errorf("%s: %v", path, err)
		}
	}
	if _, err := c.Get(t.Context(), srv.URL+"/missing?q=fixture"); err == nil || strings.Contains(err.Error(), "fixture") {
		t.Fatal(err)
	}
	timed := &SafeHTTPClient{Timeout: 40 * time.Millisecond, AllowLoopbackForTests: true}
	if _, err := timed.Get(t.Context(), srv.URL+"/slow"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestOPDSAtom(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<feed xmlns="https://atom.example"><title>Root</title><link rel="search" href="search.xml"/><entry><title>Fiction</title><link href="shelf" type="application/atom+xml"/></entry></feed>`)
		case "/search.xml":
			fmt.Fprint(w, `<OpenSearchDescription><Url type="text/html" template="unused"/><Url type="application/atom+xml" template="/shelf?q={searchTerms}&amp;p={startPage?}"/></OpenSearchDescription>`)
		case "/shelf":
			if r.URL.RawQuery != "" && (r.URL.Query().Get("q") != "A + B" || r.URL.Query().Get("p") != "2") {
				t.Errorf("incorrect search parameters")
			}
			fmt.Fprint(w, `<feed><entry><title>Story</title><author><name>Writer</name></author><link rel="alternate" href="entry" type="application/atom+xml"/><link rel="https://opds.example/acquisition" href="story.epub" type="application/epub+zip"/></entry></feed>`)
		case "/entry":
			fmt.Fprint(w, `<entry><title>Story</title><summary>Full</summary><link rel="https://opds.example/image" href="cover.jpg"/><link rel="https://opds.example/acquisition/open-access" href="story.epub" type="application/epub+zip"/></entry>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	p := NewOPDSProvider(model.SourceConfig{BaseURL: srv.URL, ID: "opds"}, localClient())
	ctx := t.Context()
	cats, err := p.Categories(ctx)
	if err != nil || len(cats) != 1 || cats[0].Name != "Fiction" || cats[0].URL != srv.URL+"/shelf" {
		t.Fatal(cats, err)
	}
	hits, err := p.Search(ctx, "A + B", 2)
	if err != nil || len(hits) != 1 || hits[0].BookURL != srv.URL+"/entry" || !slices.Equal(hits[0].Authors, []string{"Writer"}) {
		t.Fatal(hits, err)
	}
	detail, err := p.GetDetail(ctx, hits[0].BookURL)
	if err != nil || detail.Description != "Full" || detail.CoverURL != srv.URL+"/cover.jpg" || detail.DownloadURL != srv.URL+"/story.epub" || detail.Format != "application/epub+zip" {
		t.Fatal(detail, err)
	}
	if _, err := p.GetTOC(ctx, detail.BookURL); !errors.Is(err, ErrAcquisitionOnly) {
		t.Fatal(err)
	}
}

func TestOPDSReadium(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `{"metadata":{"title":"Root"},"links":[{"rel":"search","href":"find{?query}"},{"rel":"next","href":"find"}],"navigation":[{"title":"Shelf","href":"find"}],"publications":[{"metadata":{"title":"Inline"},"links":[{"href":"book.txt","rel":"acquisition","type":"text/plain"}]}]}`)
		case "/find":
			if r.URL.RawQuery != "" && r.URL.Query().Get("query") != "a & b" {
				t.Error("wrong query")
			}
			fmt.Fprint(w, `{"publications":[{"metadata":{"title":{"en":"Book"},"author":[{"name":"Writer"},"Editor"]},"links":[{"rel":["self"],"href":"manifest"},{"rel":"https://opds.example/acquisition","type":"application/pdf","href":"book.pdf"},{"rel":"https://opds.example/acquisition/open-access","href":"book.epub","type":"application/epub+zip"}],"images":[{"href":"cover.png"}]}]}`)
		case "/manifest":
			fmt.Fprint(w, `{"metadata":{"title":"Book","description":"About","author":"Writer"},"readingOrder":[{"title":"Intro","href":"ch.html"},{"href":"book.txt"}]}`)
		case "/ch.html":
			fmt.Fprint(w, "<article><p>Body</p></article>")
		case "/book.txt":
			fmt.Fprint(w, "Plain")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := t.Context()
	p := NewOPDSProvider(model.SourceConfig{BaseURL: srv.URL}, localClient())
	root, err := p.Browse(ctx, "")
	if err != nil || len(root.Navigation) != 1 || len(root.Publications) != 1 {
		t.Fatal(root, err)
	}
	inline, err := p.GetTOC(ctx, root.Publications[0].BookURL)
	if err != nil || len(inline) != 1 || inline[0].Href != srv.URL+"/book.txt" {
		t.Fatal(inline, err)
	}
	next, err := p.Discover(ctx, "", 2)
	if err != nil || len(next) != 1 || next[0].Title != "Book" {
		t.Fatal(next, err)
	}
	cat, err := p.Browse(ctx, root.Navigation[0].URL)
	if err != nil || len(cat.Publications) != 1 || len(cat.Publications[0].Acquisitions) != 2 {
		t.Fatal(cat, err)
	}
	found, err := p.Search(ctx, "a & b", 1)
	if err != nil || len(found) != 1 || found[0].CoverURL != srv.URL+"/cover.png" || found[0].DownloadURL != srv.URL+"/book.epub" || !slices.Equal(found[0].Authors, []string{"Writer", "Editor"}) {
		t.Fatal(found, err)
	}
	b, err := p.GetDetail(ctx, found[0].BookURL)
	if err != nil || b.Description != "About" {
		t.Fatal(b, err)
	}
	chapters, err := p.GetTOC(ctx, b.TOCURL)
	if err != nil || len(chapters) != 2 || chapters[0].Title != "Intro" {
		t.Fatal(chapters, err)
	}
	for i, want := range []string{"Body", "Plain"} {
		if got, err := p.GetContent(ctx, chapters[i].Href); err != nil || got != want {
			t.Fatal(got, err)
		}
	}
}

func TestRSSAtomAndReadability(t *testing.T) {
	const page = `<html><head><title>Site</title><link rel="canonical" href="/post"></head><body>
 <nav>menu</nav><div>Other text</div><article><h1>Heading</h1><p>First <b>line</b>.</p>
 <aside>sidebar</aside><div class="ad-box">advert</div><div style="display: none">hidden</div>
 <p>Second<br>third</p><script>bad()</script></article><footer>contact</footer></body></html>`
	const want = "First line.\nSecond\nthird"
	article, err := ExtractArticle(page, "https://reader.example/list/")
	if err != nil || article.Text != want || article.Title != "Heading" || article.URL != "https://reader.example/post" {
		t.Fatal(article, err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rss":
			fmt.Fprint(w, `<rss version="2.0"><channel><item><title>Entry</title><link>/post</link><author>Writer</author><category>Science</category></item></channel></rss>`)
		case "/atom":
			fmt.Fprint(w, `<feed xmlns="https://atom.example"><entry><title>Entry</title><link rel="alternate" href="/post"/><author><name>Writer</name></author><category term="Science"/></entry><entry><title>Inline</title><content type="html">&lt;p&gt;Full text&lt;/p&gt;</content></entry></feed>`)
		case "/post":
			fmt.Fprint(w, page)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := t.Context()
	for _, path := range []string{"/rss", "/atom"} {
		p := NewRSSProvider(model.SourceConfig{BaseURL: srv.URL + path}, localClient())
		cats, err := p.Categories(ctx)
		if err != nil || len(cats) != 1 || cats[0].Name != "Science" {
			t.Fatal(cats, err)
		}
		hits, err := p.Search(ctx, "writer", 1)
		if err != nil || len(hits) != 1 || hits[0].BookURL != srv.URL+"/post" {
			t.Fatal(hits, err)
		}
		detail, err := p.GetDetail(ctx, hits[0].BookURL)
		if err != nil || detail.Title != "Entry" {
			t.Fatal(detail, err)
		}
		toc, err := p.GetTOC(ctx, detail.BookURL)
		if err != nil || len(toc) != 1 {
			t.Fatal(toc, err)
		}
		text, err := p.GetContent(ctx, toc[0].Href)
		if err != nil || text != want {
			t.Fatal(text, err)
		}
		if path == "/atom" {
			books, err := p.Discover(ctx, "", 1)
			if err != nil || len(books) != 2 {
				t.Fatal(books, err)
			}
			if text, err := p.GetContent(ctx, books[1].BookURL); err != nil || text != "Full text" {
				t.Fatal(text, err)
			}
		}
	}
}

func TestChapterAlignment(t *testing.T) {
	chapters := []model.Chapter{{Title: "第十一章 暗夜"}, {Title: "第１２章　風雲再起！"}, {Title: "Chapter 13"}, {Title: "第十六章 归途"}}
	for title, want := range map[string]int{"第十二章 风云再起": 1, "第十二章 风云又起": 1, "第十三章": 2, "【第十三章】": 2, "012": 1, "归途": 3, "Chapter 11 暗夜": 0, "完全不同": -1, "": -1} {
		if got := MatchChapterIndex(title, chapters); got != want {
			t.Errorf("%s: got %d, want %d", title, got, want)
		}
	}
}

type countingSource struct {
	*RSSProvider
	calls   atomic.Int32
	started chan string
	release chan struct{}
}

func fixtureProvider(id string) *countingSource {
	return &countingSource{RSSProvider: NewRSSProvider(model.SourceConfig{ID: id}, nil)}
}
func (p *countingSource) Search(ctx context.Context, _ string, _ int) ([]model.SourceBook, error) {
	select {
	case p.started <- p.ID():
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case <-p.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if p.ID() == "error" {
		return nil, ErrNoSearch
	}
	return []model.SourceBook{p.book()}, nil
}
func (p *countingSource) GetContent(ctx context.Context, href string) (string, error) {
	n := p.calls.Add(1)
	if p.started != nil {
		select {
		case p.started <- href:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		select {
		case <-p.release:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return fmt.Sprintf("%s/%d", href, n), nil
}

func TestConcurrentSearch(t *testing.T) {
	m := NewManager()
	started, release := make(chan string, 4), make(chan struct{})
	for _, id := range []string{"b", "disabled", "error", "a"} {
		p := fixtureProvider(id)
		p.started, p.release = started, release
		if err := m.Register(p, id != "disabled"); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		books, err := m.Search(ctx, "", 1)
		if !errors.Is(err, ErrNoSearch) || len(books) != 2 || books[0].SourceID != "a" || books[1].SourceID != "b" {
			t.Errorf("%v %v", books, err)
		}
	}()
	for range 3 {
		select {
		case id := <-started:
			if id == "disabled" {
				t.Fatal(id)
			}
		case <-ctx.Done():
			t.Fatal("search providers did not overlap")
		}
	}
	close(release)
	<-done
	if len(started) > 0 {
		t.Fatal("additional provider called")
	}
}

func TestPrefetchAndReplacement(t *testing.T) {
	var m Manager
	p := fixtureProvider("a")
	if err := m.Register(p, true); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := m.Prefetch(ctx, "a", []model.Chapter{{Href: "ch"}, {Href: "ch"}, {Href: "ch"}}); err != nil {
		t.Fatal(err)
	}
	if got, err := m.GetContent(ctx, "a", "ch"); err != nil || got != "ch/1" || p.calls.Load() != 1 {
		t.Fatal(got, err)
	}
	p.started, p.release = make(chan string, 1), make(chan struct{})
	done := make(chan error, 1)
	go func() { _, err := m.GetContent(ctx, "a", "next"); done <- err }()
	select {
	case <-p.started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	replacement := fixtureProvider("a")
	if err := m.Register(replacement, true); err != nil {
		t.Fatal(err)
	}
	close(p.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got, err := m.GetContent(ctx, "a", "next"); err != nil || got != "next/1" || replacement.calls.Load() != 1 {
		t.Fatal(got, err)
	}
	if err := m.SetEnabled("a", false); err != nil {
		t.Fatal(err)
	}
	if _, err := m.GetContent(ctx, "a", "next"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	m.Unregister("a")
	if _, ok := m.Provider("a"); ok {
		t.Fatal("unregister failed")
	}
}

func TestRuleEdgeCases(t *testing.T) {
	e := RuleEngine{}
	for _, tc := range []struct{ input, rule, want string }{
		{`<a href="next">Intro</a>`, "text", "Intro"},
		{`<a href="next">Intro</a>`, "href", "next"},
		{"A--B", "##--## ", "A B"},
	} {
		got, err := e.Extract(t.Context(), tc.input, tc.rule, "")
		if err != nil || !slices.Equal(got, []string{tc.want}) {
			t.Errorf("%s got %q %v", tc.rule, got, err)
		}
	}
	if _, err := e.Extract(t.Context(), `{"title":"A"}]`, "$.title", ""); err == nil {
		t.Error("accepted trailing JSON")
	}
}

func TestAtomBaseAndInlineDetail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/feed" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `<feed xml:base="/files/"><link rel="search" href="find?q={searchTerms}"/><entry><title>Inline</title><link rel="acquisition" href="story.txt" type="text/plain"/></entry></feed>`)
	}))
	defer srv.Close()
	p := NewOPDSProvider(model.SourceConfig{BaseURL: srv.URL + "/feed"}, localClient())
	books, err := p.Discover(t.Context(), "", 1)
	if err != nil || len(books) != 1 || books[0].DownloadURL != srv.URL+"/files/story.txt" {
		t.Fatal(books, err)
	}
	b, err := p.GetDetail(t.Context(), books[0].BookURL)
	if err != nil || b.Title != "Inline" {
		t.Fatal(b, err)
	}
}

// The model holds only the titles in order of use. Exhaustively compare
// registry transitions, then walk past capacity and touch an older key.
func TestCacheModel(t *testing.T) {
	ctx := t.Context()
	check := func(actions []string) {
		t.Helper()
		m := NewManager()
		var p *countingSource
		enabled := false
		var recent []string
		var reads int32
		for _, action := range actions {
			switch action {
			case "register":
				p = fixtureProvider("s")
				if err := m.Register(p, true); err != nil {
					t.Fatal(err)
				}
				enabled, recent, reads = true, nil, 0
			case "remove":
				m.Unregister("s")
				p, enabled, recent = nil, false, nil
			case "off", "on":
				err := m.SetEnabled("s", action == "on")
				if (err == nil) != (p != nil) {
					t.Fatalf("%q: %v", actions, err)
				}
				enabled = p != nil && action == "on"
			default:
				_, err := m.GetContent(ctx, "s", action)
				if !enabled {
					if !errors.Is(err, ErrNotFound) {
						t.Fatalf("%q: %v", actions, err)
					}
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				if i := slices.Index(recent, action); i >= 0 {
					recent = slices.Delete(recent, i, i+1)
				} else {
					reads++
				}
				recent = append(recent, action)
				if len(recent) > 64 {
					recent = recent[1:]
				}
				if p.calls.Load() != reads {
					t.Fatalf("unexpected read count after %q: %d, want %d", actions, p.calls.Load(), reads)
				}
			}
		}
	}
	var enumerate func([]string)
	enumerate = func(seq []string) {
		if len(seq) == 5 {
			check(seq)
			return
		}
		for _, action := range []string{"register", "on", "off", "remove", "a", "b"} {
			enumerate(append(seq, action))
		}
	}
	enumerate(nil)
	seq := []string{"register"}
	for i := range 64 {
		seq = append(seq, fmt.Sprint(i))
	}
	check(append(seq, "0", "new", "1", "0"))
}

func TestCacheCancellation(t *testing.T) {
	p := fixtureProvider("test")
	p.started, p.release = make(chan string, 1), make(chan struct{})
	m := NewManager()
	if err := m.Register(p, true); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := m.GetContent(ctx, p.ID(), "x"); done <- err }()
	select {
	case <-p.started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	waiter, stop := context.WithTimeout(ctx, 20*time.Millisecond)
	defer stop()
	if _, err := m.GetContent(waiter, p.ID(), "x"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	close(p.release)
	if got, err := m.GetContent(t.Context(), p.ID(), "x"); err != nil || got != "x/2" {
		t.Fatal(got, err)
	}
}
