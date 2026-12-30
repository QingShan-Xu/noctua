// Package data adapts the same operations to an in-process App or a Noctua server.
package data

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/heartleo/zlib/core/assist"
	"github.com/heartleo/zlib/core/format"
	"github.com/heartleo/zlib/core/knowledge"
	"github.com/heartleo/zlib/core/library"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/plugin"
	"github.com/heartleo/zlib/core/purify"
	"github.com/heartleo/zlib/core/service"
	"github.com/heartleo/zlib/core/source"
	"github.com/heartleo/zlib/internal/metasource"
)

type Client struct {
	Local     *service.App
	Dir, URL  string
	token     string
	http      http.Client
	coverHTTP source.SafeHTTPClient
}

func Remote(raw, token string) (*Client, error) {
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("invalid Noctua server URL")
	}
	if token != "" && u.Scheme != "https" && u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost" && u.Hostname() != "::1" {
		return nil, errors.New("remote authentication requires HTTPS")
	}
	return &Client{URL: strings.TrimRight(raw, "/"), token: token, http: http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (c *Client) request(ctx context.Context, method, path string, body io.Reader, kind string) (io.ReadCloser, error) {
	req, e := http.NewRequestWithContext(ctx, method, c.URL+"/api/v1/"+path, body)
	if e != nil {
		return nil, e
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	resp, e := c.http.Do(req)
	if e != nil {
		return nil, e
	}
	if resp.StatusCode/100 != 2 {
		resp.Body.Close()
		return nil, fmt.Errorf("Noctua Server %s", resp.Status)
	}
	return resp.Body, nil
}

func (c *Client) call(ctx context.Context, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	r, err := c.request(ctx, method, path, body, "application/json")
	if err != nil {
		return err
	}
	defer r.Close()
	if out == nil {
		return nil
	}
	if dst, ok := out.(*[]byte); ok {
		*dst, err = io.ReadAll(r)
		return err
	}
	return json.NewDecoder(r).Decode(out)
}

func (c *Client) Listen(ctx context.Context, notify func()) {
	for ctx.Err() == nil {
		if c.Local != nil {
			ch, off := c.Local.SubscribeEvents()
			for {
				select {
				case <-ctx.Done():
					off()
					return
				case _, ok := <-ch:
					if !ok {
						off()
						goto reconnect
					}
					notify()
				}
			}
		} else if body, err := c.request(ctx, "GET", "events", nil, ""); err == nil {
			notify()
			scanner := bufio.NewScanner(body)
			for scanner.Scan() {
				if strings.HasPrefix(scanner.Text(), "data:") {
					notify()
				}
			}
			body.Close()
		}
	reconnect:
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
			notify()
		}
	}
}

type Snapshot struct {
	Books       []model.Book
	Notes       []model.Annotation
	Collections []model.Collection
	Stats       model.ReadingStats
	Sources     []model.SourceConfig
	Plugins     []model.InstalledPlugin
}

func (c *Client) Load(ctx context.Context) (v Snapshot, err error) {
	if a := c.Local; a != nil {
		if v.Books, err = a.Store.ListBooks(library.BookFilter{}); err != nil {
			return
		}
		if v.Notes, err = a.Thoughts("", ""); err != nil {
			return
		}
		if v.Collections, err = a.Store.ListCollections(); err != nil {
			return
		}
		if v.Sources, err = a.Store.ListSources(); err != nil {
			return
		}
		v.Plugins = a.ListPlugins()
		stats, e := a.GetStats()
		if e != nil {
			return v, e
		}
		v.Stats = *stats
	} else {
		for path, dest := range map[string]any{"books": &v.Books, "annotations": &v.Notes, "stats": &v.Stats, "sources": &v.Sources, "plugins": &v.Plugins} {
			if err = c.call(ctx, "GET", path, nil, dest); err != nil {
				return
			}
		}
	}
	return
}

func (c *Client) FetchCoverURL(ctx context.Context, rawURL string) ([]byte, error) {
	rawURL = strings.TrimSpace(rawURL)
	if !strings.HasPrefix(rawURL, "https://") && !strings.HasPrefix(rawURL, "http://") {
		return nil, source.ErrUnsafeURL
	}
	if metasource.TrustedCoverURL(rawURL) {
		cov, err := metasource.FetchCover(ctx, nil, rawURL)
		if err == nil && cov != nil && len(cov.Data) > 0 {
			return cov.Data, nil
		}
	}
	if c.coverHTTP.Timeout == 0 {
		c.coverHTTP.Timeout = 10 * time.Second
		c.coverHTTP.MaxResponseBytes = 6 << 20
	}
	return c.coverHTTP.Get(ctx, rawURL)
}

// ResolveBookCover loads a real photographic book cover with a local disk cache.
// It checks the cache first, then fetches rawURL directly (handling Douban Referer
// and Open Library redirects via metasource), and otherwise resolves the best cover
// by ISBN/title across Open Library, Douban Books, and Google Books.
func (c *Client) ResolveBookCover(ctx context.Context, title, author, isbn, rawURL string) ([]byte, error) {
	keyInput := strings.TrimSpace(rawURL)
	if keyInput == "" {
		keyInput = strings.TrimSpace(isbn) + "|" + strings.TrimSpace(title) + "|" + strings.TrimSpace(author)
	}
	if keyInput == "||" {
		return nil, errors.New("empty cover lookup key")
	}
	sum := sha256.Sum256([]byte(keyInput))
	cacheName := hex.EncodeToString(sum[:16]) + ".img"
	var cachePath string
	if c.Dir != "" {
		cachePath = filepath.Join(c.Dir, "cover-cache", cacheName)
		if cached, err := os.ReadFile(cachePath); err == nil && len(cached) > 256 {
			return cached, nil
		}
	}
	if os.Getenv("NOCTUA_OFFLINE") == "1" {
		return nil, errors.New("offline cover resolution disabled")
	}

	saveCache := func(raw []byte) ([]byte, error) {
		if cachePath != "" && len(raw) > 256 {
			if err := os.MkdirAll(filepath.Dir(cachePath), 0700); err == nil {
				tmp := cachePath + ".tmp"
				if os.WriteFile(tmp, raw, 0600) == nil {
					_ = os.Rename(tmp, cachePath)
				}
			}
		}
		return raw, nil
	}

	// 1. Direct cover URL (Z-Library, Open Library, Douban, Google Books)
	if rawURL != "" {
		if raw, err := c.FetchCoverURL(ctx, rawURL); err == nil && len(raw) > 256 {
			return saveCache(raw)
		}
	}

	// 2. Direct ISBN lookup via Open Library Covers (fast, no API key needed)
	cleanISBN := metasource.NormalizeISBN(isbn)
	if cleanISBN != "" {
		olURL := "https://covers.openlibrary.org/b/isbn/" + cleanISBN + "-L.jpg?default=false"
		if cov, err := metasource.FetchCover(ctx, nil, olURL); err == nil && cov != nil && len(cov.Data) > 256 {
			return saveCache(cov.Data)
		}
	}

	// 3. Multi-source metadata lookup via Douban, Open Library, and Google Books
	q := metasource.Query{Title: strings.TrimSpace(title)}
	if strings.TrimSpace(author) != "" {
		q.Authors = []string{strings.TrimSpace(author)}
	}
	if cleanISBN != "" {
		q.ISBNs = []string{cleanISBN}
	}
	if q.Empty() {
		return nil, errors.New("no cover query")
	}
	srcs := []metasource.Source{
		metasource.NewDouban(nil),
		metasource.NewOpenLibrary(nil),
		metasource.NewGoogleBooks(nil, ""),
	}
	res, err := metasource.Lookup(ctx, srcs, q, metasource.Options{
		Timeout: 9 * time.Second,
		Grace:   2500 * time.Millisecond,
	})
	if err != nil && len(res.Candidates) == 0 {
		return nil, err
	}
	for _, cand := range res.Candidates {
		if cand.CoverURL == "" {
			continue
		}
		if cov, e := metasource.FetchCover(ctx, nil, cand.CoverURL); e == nil && cov != nil && len(cov.Data) > 256 {
			return saveCache(cov.Data)
		}
	}
	return nil, errors.New("no book cover found")
}

func (c *Client) SetPluginEnabled(ctx context.Context, id string, enabled bool) (v model.InstalledPlugin, err error) {
	if c.Local != nil {
		return c.Local.SetPluginEnabled(id, enabled)
	}
	err = c.call(ctx, "PATCH", "plugins/"+url.PathEscape(id), map[string]bool{"enabled": enabled}, &v)
	return
}

func (c *Client) InstallPlugin(ctx context.Context, req plugin.InstallRequest) (v model.InstalledPlugin, err error) {
	if c.Local != nil {
		return c.Local.InstallPlugin(ctx, req)
	}
	err = c.call(ctx, "POST", "plugins/install", req, &v)
	return
}

func (c *Client) UninstallPlugin(ctx context.Context, id string) error {
	if c.Local != nil {
		return c.Local.UninstallPlugin(id)
	}
	return c.call(ctx, "DELETE", "plugins/"+url.PathEscape(id), nil, nil)
}

func (c *Client) SetPluginShowOnHome(ctx context.Context, id string, show bool) (v model.InstalledPlugin, err error) {
	if c.Local != nil {
		return c.Local.SetPluginShowOnHome(id, show)
	}
	err = c.call(ctx, "PATCH", "plugins/"+url.PathEscape(id), map[string]bool{"show_on_home": show}, &v)
	return
}

func (c *Client) SetPluginChartWeight(ctx context.Context, id string, weight float64) (v model.InstalledPlugin, err error) {
	if c.Local != nil {
		return c.Local.SetPluginChartWeight(id, weight)
	}
	err = c.call(ctx, "PATCH", "plugins/"+url.PathEscape(id), map[string]float64{"chart_weight": weight}, &v)
	return
}

func (c *Client) SetSourceShowOnHome(ctx context.Context, id string, show bool) (v model.SourceConfig, err error) {
	if c.Local != nil {
		return c.Local.SetSourceShowOnHome(id, show)
	}
	err = c.call(ctx, "PATCH", "sources/"+url.PathEscape(id), map[string]bool{"show_on_home": show}, &v)
	return
}

func (c *Client) SetSourceChartWeight(ctx context.Context, id string, weight float64) (v model.SourceConfig, err error) {
	if c.Local != nil {
		return c.Local.SetSourceChartWeight(id, weight)
	}
	err = c.call(ctx, "PATCH", "sources/"+url.PathEscape(id), map[string]float64{"chart_weight": weight}, &v)
	return
}

func (c *Client) ListHomeSources(ctx context.Context) (v []model.HomeSourceInfo, err error) {
	if c.Local != nil {
		return c.Local.ListHomeSources(ctx), ctx.Err()
	}
	err = c.call(ctx, "GET", "sources/home", nil, &v)
	return
}

func (c *Client) DiscoverSourceChart(ctx context.Context, sourceID, chartID, category string, page int) (v []model.SourceBook, err error) {
	if c.Local != nil {
		return c.Local.DiscoverSourceChart(ctx, sourceID, chartID, category, max(1, page))
	}
	path := fmt.Sprintf("sources/%s/chart?chart=%s&category=%s&page=%d",
		url.PathEscape(sourceID), url.QueryEscape(chartID), url.QueryEscape(category), max(1, page))
	err = c.call(ctx, "GET", path, nil, &v)
	return
}

func (c *Client) DiscoverHomeAggregated(ctx context.Context, category string, page int) (v source.AggregateResult, err error) {
	if c.Local != nil {
		return c.Local.DiscoverHomeAggregated(ctx, category, max(1, page))
	}
	path := fmt.Sprintf("sources/discover?category=%s&page=%d", url.QueryEscape(category), max(1, page))
	err = c.call(ctx, "GET", path, nil, &v)
	return
}

func (c *Client) DiscoverUnifiedChart(ctx context.Context, chartID, category string, page int) (v source.AggregateResult, err error) {
	if c.Local != nil {
		return c.Local.DiscoverUnifiedChart(ctx, chartID, category, max(1, page))
	}
	path := fmt.Sprintf("sources/chart?chart=%s&category=%s&page=%d",
		url.QueryEscape(chartID), url.QueryEscape(category), max(1, page))
	err = c.call(ctx, "GET", path, nil, &v)
	return
}

func (c *Client) ResolveBookRoutes(ctx context.Context, title, author, isbn string) (v model.BookRoutesResult, err error) {
	if c.Local != nil {
		return c.Local.ResolveBookRoutes(ctx, title, author, isbn)
	}
	path := fmt.Sprintf("sources/routes?title=%s&author=%s&isbn=%s",
		url.QueryEscape(title), url.QueryEscape(author), url.QueryEscape(isbn))
	err = c.call(ctx, "GET", path, nil, &v)
	return
}

func (c *Client) SearchAllSources(ctx context.Context, query string, page int) (v []model.MergedBook, err error) {
	if c.Local != nil {
		return c.Local.SearchAllSources(ctx, query, max(1, page))
	}
	path := fmt.Sprintf("sources/search?q=%s&page=%d", url.QueryEscape(query), max(1, page))
	err = c.call(ctx, "GET", path, nil, &v)
	return
}

func (c *Client) CallPlugin(ctx context.Context, id, method string, args ...any) (v model.PluginCallResult, err error) {
	if c.Local != nil {
		return c.Local.CallPlugin(ctx, id, method, args...)
	}
	if args == nil {
		args = []any{}
	}
	err = c.call(ctx, "POST", "plugins/"+url.PathEscape(id)+"/call/"+url.PathEscape(method), map[string]any{"args": args}, &v)
	return
}

func (c *Client) PluginAuthStatus(ctx context.Context, id string) (v model.PluginAuthStatus, err error) {
	if c.Local != nil {
		return c.Local.PluginAuthStatus(ctx, id)
	}
	err = c.call(ctx, "GET", "plugins/"+url.PathEscape(id)+"/auth/status", nil, &v)
	return
}

func (c *Client) PluginAuthStep(ctx context.Context, id, stepID string, input map[string]any) (v model.PluginAuthStep, err error) {
	if c.Local != nil {
		return c.Local.PluginAuthStep(ctx, id, stepID, input)
	}
	if input == nil {
		input = map[string]any{}
	}
	err = c.call(ctx, "POST", "plugins/"+url.PathEscape(id)+"/auth/step", map[string]any{"step_id": stepID, "input": input}, &v)
	return
}

func (c *Client) PluginAuthPoll(ctx context.Context, id, pollToken string) (v model.PluginAuthStep, err error) {
	if c.Local != nil {
		return c.Local.PluginAuthPoll(ctx, id, pollToken)
	}
	err = c.call(ctx, "POST", "plugins/"+url.PathEscape(id)+"/auth/poll", map[string]string{"poll_token": pollToken}, &v)
	return
}

func (c *Client) PluginAuthLogout(ctx context.Context, id string) (v model.PluginAuthStatus, err error) {
	if c.Local != nil {
		return c.Local.PluginAuthLogout(ctx, id)
	}
	err = c.call(ctx, "POST", "plugins/"+url.PathEscape(id)+"/auth/logout", nil, &v)
	return
}

func (c *Client) PluginStartOAuth(ctx context.Context, id string, step model.PluginAuthStep, openBrowser func(string) error) (model.PluginAuthStep, error) {
	if c.Local != nil {
		return c.Local.PluginStartOAuth(ctx, id, step, openBrowser)
	}
	return model.PluginAuthStep{}, errors.New("system-browser loopback OAuth requires local desktop mode")
}

func (c *Client) DiscoverPlugin(ctx context.Context, id, category string, page int) (v []model.SourceBook, err error) {
	if c.Local != nil {
		return c.Local.DiscoverPlugin(ctx, id, category, max(1, page))
	}
	path := fmt.Sprintf("plugins/%s/discover?category=%s&page=%d", url.PathEscape(id), url.QueryEscape(category), max(1, page))
	err = c.call(ctx, "GET", path, nil, &v)
	return
}

func (c *Client) SearchPlugin(ctx context.Context, id, q string, page int) (v []model.SourceBook, err error) {
	if c.Local != nil {
		return c.Local.SearchPlugin(ctx, id, q, max(1, page))
	}
	path := fmt.Sprintf("plugins/%s/search?q=%s&page=%d", url.PathEscape(id), url.QueryEscape(q), max(1, page))
	err = c.call(ctx, "GET", path, nil, &v)
	return
}

func (c *Client) PluginBookDetail(ctx context.Context, id, ref string) (v model.SourceBook, err error) {
	if c.Local != nil {
		return c.Local.PluginBookDetail(ctx, id, ref)
	}
	path := fmt.Sprintf("plugins/%s/detail?ref=%s", url.PathEscape(id), url.QueryEscape(ref))
	err = c.call(ctx, "GET", path, nil, &v)
	return
}

func (c *Client) AcquireFromPlugin(ctx context.Context, id, ref string) (*model.Book, error) {
	if c.Local != nil {
		return c.Local.AcquireFromPlugin(ctx, id, ref)
	}
	var b model.Book
	if err := c.call(ctx, "POST", "plugins/"+url.PathEscape(id)+"/acquire", map[string]string{"ref": ref}, &b); err != nil {
		return nil, err
	}
	return &b, nil
}

func book(id string) string { return "books/" + url.PathEscape(id) }
func (c *Client) Cover(ctx context.Context, b model.Book) (v []byte, err error) {
	if c.Local != nil {
		return os.ReadFile(c.Local.Store.CoverPath(b.CoverHash))
	}
	err = c.call(ctx, "GET", book(b.ID)+"/cover", nil, &v)
	return
}

func (c *Client) Read(ctx context.Context, b model.Book) (*model.BookIR, error) {
	if c.Local != nil {
		// GetBookChapters omits ComplexLayout and binary resources. Parse the
		// managed edition once and purify it with the store's current rules.
		f, e := c.Local.BookFile(b.ID, "original")
		if e != nil {
			return nil, e
		}
		file, e := os.Open(f.LocalPath)
		if e != nil {
			return nil, e
		}
		defer file.Close()
		ir, e := format.ParseReader(file, f.FileSize, f.Format, b.Title+"."+f.Format)
		if e != nil {
			return nil, e
		}
		rules, e := c.Local.Store.ListPurifyRules()
		if e != nil {
			return nil, e
		}
		return purify.NewEngine(rules).PurifyBookIR(ir, purify.ApplyOptions{BookID: b.ID, SourceID: f.SourceID}), nil
	}
	ir := &model.BookIR{Title: b.Title, Authors: b.Authors}
	if err := c.call(ctx, "GET", book(b.ID)+"/chapters", nil, &ir.Chapters); err != nil {
		return nil, err
	}
	for _, ch := range ir.Chapters {
		if ch.RawCSS != "" {
			ir.ComplexLayout = true
		}
	}
	return ir, nil
}

func (c *Client) Import(ctx context.Context, path string) error {
	if c.Local != nil {
		_, err := c.Local.ImportFile(ctx, path)
		return err
	}
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	r, w := io.Pipe()
	defer r.Close()
	m := multipart.NewWriter(w)
	go func() {
		part, err := m.CreateFormFile("file", filepath.Base(path))
		if err == nil {
			_, err = io.Copy(part, f)
		}
		if err == nil {
			err = m.Close()
		}
		w.CloseWithError(err)
	}()
	body, e := c.request(ctx, "POST", "books/import", r, m.FormDataContentType())
	if e != nil {
		return e
	}
	return body.Close()
}
func (c *Client) Article(ctx context.Context, raw string) error {
	if c.Local != nil {
		_, e := c.Local.ImportURL(ctx, raw)
		return e
	}
	return c.call(ctx, "POST", "books/import", map[string]string{"url": raw}, nil)
}

func (c *Client) Convert(ctx context.Context, id string) error {
	if c.Local != nil {
		_, e := c.Local.ConvertToEPUB(ctx, id)
		return e
	}
	return c.call(ctx, "POST", book(id)+"/convert", nil, nil)
}

func (c *Client) Progress(ctx context.Context, p model.ReadingProgress) error {
	if c.Local != nil {
		return c.Local.SaveProgress(&p)
	}
	return c.call(ctx, "PUT", book(p.BookID)+"/progress", p, nil)
}

func (c *Client) Record(ctx context.Context, s model.ReadingSession) error {
	if c.Local != nil {
		return c.Local.RecordReadingSession(&s)
	}
	return c.call(ctx, "POST", book(s.BookID)+"/sessions", s, nil)
}

func (c *Client) Annotate(ctx context.Context, n model.Annotation) error {
	if c.Local != nil {
		return c.Local.CreateAnnotation(&n)
	}
	return c.call(ctx, "POST", "annotations", n, nil)
}

func (c *Client) Export(ctx context.Context, id, kind string) (v []byte, err error) {
	if kind == "svg" {
		if c.Local != nil {
			return c.Local.QuoteCard(id, knowledge.QuoteCard{})
		}
		err = c.call(ctx, "POST", "thoughts/card", map[string]string{"annotation_id": id}, &v)
	} else {
		if c.Local != nil {
			return c.Local.ExportThoughts(id, kind)
		}
		err = c.call(ctx, "GET", "thoughts/export?format="+url.QueryEscape(kind)+"&book_id="+url.QueryEscape(id), nil, &v)
	}
	return
}

func (c *Client) Search(ctx context.Context, q, id string) (v []model.OmniSearchHit, err error) {
	if c.Local != nil {
		return c.Local.OmniSearch(ctx, q, id)
	}
	err = c.call(ctx, "GET", "search?q="+url.QueryEscape(q)+"&book_id="+url.QueryEscape(id), nil, &v)
	return
}

func (c *Client) Answer(ctx context.Context, kind, id, q string, ch, end int, ai *assist.ChatClient) (v assist.Answer, err error) {
	a := c.Local
	if a == nil {
		err = c.call(ctx, "POST", "ai/"+kind, map[string]any{"book_id": id, "chapter_index": ch, "char_offset": end, "question": q, "selection": q}, &v)
		return
	}
	if ai != nil {
		a, err = service.Open(service.Config{DataDir: c.Dir, AI: *ai})
		if err != nil {
			return
		}
		defer a.Close()
	}
	switch kind {
	case "recap":
		return a.Recap(ctx, id, ch, end)
	case "gloss":
		return a.MarginGloss(ctx, id, ch, q, end)
	default:
		return a.AskBook(ctx, id, ch, q, end)
	}
}

func (c *Client) Source(ctx context.Context, v model.SourceConfig) error {
	if c.Local != nil {
		return c.Local.SaveSource(&v)
	}
	return c.call(ctx, "POST", "sources", v, nil)
}

func (c *Client) Legado(ctx context.Context, data []byte) error {
	if c.Local != nil {
		_, e := c.Local.ImportLegado(data)
		return e
	}
	return c.call(ctx, "POST", "sources/import-legado", json.RawMessage(data), nil)
}

func (c *Client) Rule(ctx context.Context, r model.PurifyRule) error {
	if c.Local != nil {
		return c.Local.Store.SavePurifyRule(&r)
	}
	return c.call(ctx, "POST", "purify", r, nil)
}

func (c *Client) Sync(ctx context.Context, cfg service.Config) error {
	if c.Local == nil {
		return c.call(ctx, "POST", "sync", nil, nil)
	}
	cfg.DataDir = c.Dir
	a, e := service.Open(cfg)
	if e != nil {
		return e
	}
	defer a.Close()
	return a.Sync(ctx)
}
