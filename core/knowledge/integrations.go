package knowledge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Endpoint is the API origin for Readwise and Notion, or the full RPC URL
// for AnkiConnect. Credentials are supplied at call time by the host.
type Endpoint struct {
	URL       string
	APIKey    string `json:"-"`
	Transport http.RoundTripper
}

func (e Endpoint) push(ctx context.Context, method, path string, headers map[string]string, payload, result any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(e.URL, "/")+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := http.Client{Transport: e.Transport, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("knowledge export returned HTTP %d", resp.StatusCode)
	}
	if result == nil {
		_, err = io.Copy(io.Discard, resp.Body)
		return err
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(result)
}

type ReadwiseHighlight struct {
	Text     string `json:"text"`
	Title    string `json:"title"`
	Author   string `json:"author,omitempty"`
	Note     string `json:"note,omitempty"`
	Category string `json:"category"`
}

type ReadwisePayload struct {
	Highlights []ReadwiseHighlight `json:"highlights"`
}

func BuildReadwise(d Document) ReadwisePayload {
	p := ReadwisePayload{}
	for _, a := range d.notes() {
		text, note := a.SelectedText, a.NoteMarkdown
		if text == "" {
			text, note = note, ""
		}
		if text != "" {
			p.Highlights = append(p.Highlights, ReadwiseHighlight{text, d.Book.Title, strings.Join(d.Book.Authors, ", "), note, "books"})
		}
	}
	return p
}

func (e Endpoint) PushReadwise(ctx context.Context, d Document) error {
	if e.APIKey == "" {
		return errors.New("missing Readwise API key")
	}
	for batch := range slices.Chunk(BuildReadwise(d).Highlights, 100) {
		if err := e.push(ctx, "POST", "/api/v2/highlights/", map[string]string{"Authorization": "Token " + e.APIKey}, ReadwisePayload{batch}, nil); err != nil {
			return err
		}
	}
	return nil
}

type NotionPayload struct {
	Children []map[string]any `json:"children"`
}

func BuildNotion(d Document) NotionPayload {
	p := NotionPayload{}
	add := func(kind, text string) {
		// Keep each rich-text field within 2,000 UTF-16 code units.
		for chunk := range slices.Chunk([]rune(text), 1000) {
			rich := []any{map[string]any{"type": "text", "text": map[string]string{"content": string(chunk)}}}
			p.Children = append(p.Children, map[string]any{"object": "block", "type": kind, kind: map[string]any{"rich_text": rich}})
		}
	}
	add("heading_2", d.Book.Title)
	for _, ch := range d.Chapters() {
		add("heading_3", ch.Title)
		for _, a := range ch.Notes {
			add("quote", a.SelectedText)
			add("paragraph", a.NoteMarkdown)
		}
	}
	return p
}

func (e Endpoint) PushNotion(ctx context.Context, blockID string, d Document) error {
	if e.APIKey == "" || blockID == "" || strings.ContainsAny(blockID, "/\\?#") || blockID == "." || blockID == ".." {
		return errors.New("missing Notion API key or invalid block ID")
	}
	headers := map[string]string{"Authorization": "Bearer " + e.APIKey, "Notion-Version": "2026-12-01"}
	for batch := range slices.Chunk(BuildNotion(d).Children, 100) {
		if err := e.push(ctx, "PATCH", "/v1/blocks/"+url.PathEscape(blockID)+"/children", headers, NotionPayload{batch}, nil); err != nil {
			return err
		}
	}
	return nil
}
