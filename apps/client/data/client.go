// Package data adapts the same operations to an in-process App or a Noctua server.
package data

import (
	"bufio"
	"bytes"
	"context"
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
	"github.com/heartleo/zlib/core/purify"
	"github.com/heartleo/zlib/core/service"
)

type Client struct {
	Local    *service.App
	Dir, URL string
	token    string
	http     http.Client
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
		stats, e := a.GetStats()
		if e != nil {
			return v, e
		}
		v.Stats = *stats
	} else {
		for path, dest := range map[string]any{"books": &v.Books, "annotations": &v.Notes, "stats": &v.Stats, "sources": &v.Sources} {
			if err = c.call(ctx, "GET", path, nil, dest); err != nil {
				return
			}
		}
	}
	return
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
