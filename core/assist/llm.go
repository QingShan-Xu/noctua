// Package assist provides opt-in reading tools and local-first model clients.
package assist

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Provider string

const (
	Ollama    Provider = "ollama"
	OpenAI    Provider = "openai"
	Anthropic Provider = "anthropic"
	Gemini    Provider = "gemini"
)

// ChatClient uses local Ollama by default. For hosted providers BaseURL is
// the origin, possibly with a reverse-proxy prefix. Keys stay in memory.
type ChatClient struct {
	Provider       Provider
	BaseURL, Model string
	APIKey         string `json:"-"`
	MaxTokens      int
	Transport      http.RoundTripper
}

type Message struct {
	Role, Content string
	Image         []byte
}

type object = map[string]any

func post(ctx context.Context, tr http.RoundTripper, endpoint string, headers map[string]string, body any) (io.ReadCloser, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := http.Client{Transport: tr, Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, fmt.Errorf("provider returned HTTP %d", resp.StatusCode)
	}
	return resp.Body, nil
}

func (c ChatClient) encodeMessage(m Message) (object, error) {
	if m.Role != "user" && m.Role != "assistant" && m.Role != "system" {
		return nil, errors.New("invalid chat role")
	}
	msg := object{"role": m.Role, "content": m.Content}
	var parts []object
	if c.Provider == Gemini {
		if m.Role == "assistant" {
			msg["role"] = "model"
		}
		delete(msg, "content")
		parts = []object{{"text": m.Content}}
		msg["parts"] = parts
	}
	if len(m.Image) == 0 {
		return msg, nil
	}
	mime := http.DetectContentType(m.Image)
	if m.Role != "user" || !strings.HasPrefix(mime, "image/") {
		return nil, errors.New("expected an image in a user message")
	}
	encoded := base64.StdEncoding.EncodeToString(m.Image)
	switch c.Provider {
	case OpenAI:
		msg["content"] = []object{{"type": "text", "text": m.Content}, {"type": "image_url", "image_url": object{"url": "data:" + mime + ";base64," + encoded}}}
	case Anthropic:
		msg["content"] = []object{{"type": "image", "source": object{"type": "base64", "media_type": mime, "data": encoded}}, {"type": "text", "text": m.Content}}
	case Gemini:
		msg["parts"] = append(parts, object{"inlineData": object{"mimeType": mime, "data": encoded}})
	default:
		msg["images"] = []string{encoded}
	}
	return msg, nil
}

func (c ChatClient) start(ctx context.Context, messages []Message, stream bool) (io.ReadCloser, error) {
	if c.Model == "" || len(messages) == 0 {
		return nil, errors.New("missing model or messages")
	}
	base := strings.TrimRight(c.BaseURL, "/")
	var system []string
	var contents []object
	for _, m := range messages {
		if m.Role == "system" && (c.Provider == Anthropic || c.Provider == Gemini) {
			system = append(system, m.Content)
			continue
		}
		msg, err := c.encodeMessage(m)
		if err != nil {
			return nil, err
		}
		contents = append(contents, msg)
	}
	if len(contents) == 0 {
		return nil, errors.New("missing chat content")
	}
	headers := map[string]string{}
	body := object{"model": c.Model, "messages": contents, "stream": stream}
	var path string
	switch c.Provider {
	case "", Ollama:
		if base == "" {
			base = "http://127.0.0.1:11434"
		}
		path = "/api/chat"
		if c.MaxTokens > 0 {
			body["options"] = object{"num_predict": c.MaxTokens}
		}
		if c.APIKey != "" {
			headers["Authorization"] = "Bearer " + c.APIKey
		}
	case OpenAI:
		path = "/v1/chat/completions"
		if c.MaxTokens > 0 {
			body["max_completion_tokens"] = c.MaxTokens
		}
		if c.APIKey != "" {
			headers["Authorization"] = "Bearer " + c.APIKey
		}
	case Anthropic:
		path = "/v1/messages"
		if len(system) > 0 {
			body["system"] = strings.Join(system, "\n")
		}
		if c.MaxTokens <= 0 {
			c.MaxTokens = 2048
		}
		body["max_tokens"] = c.MaxTokens
		headers["x-api-key"] = c.APIKey
		headers["anthropic-version"] = "2023-06-01"
	case Gemini:
		path = "/v1beta/models/" + url.PathEscape(c.Model)
		if stream {
			path += ":streamGenerateContent?alt=sse"
		} else {
			path += ":generateContent"
		}
		headers["x-goog-api-key"] = c.APIKey
		body = object{"contents": contents}
		if len(system) > 0 {
			body["systemInstruction"] = object{"parts": []object{{"text": strings.Join(system, "\n")}}}
		}
		if c.MaxTokens > 0 {
			body["generationConfig"] = object{"maxOutputTokens": c.MaxTokens}
		}
	default:
		return nil, errors.New("unknown provider")
	}
	if base == "" {
		return nil, errors.New("missing provider URL")
	}
	return post(ctx, c.Transport, base+path, headers, body)
}

type part struct {
	Text, Content string
	Thought       bool
}

type response struct {
	Error json.RawMessage
	Type  string
	// Ollama sends a text message here. Anthropic's message_start sends
	// a differently shaped envelope, with an array as the content.
	Message    json.RawMessage
	Done       bool
	Choices    []struct{ Message, Delta part }
	Content    []part
	Delta      part
	Candidates []struct {
		Content      struct{ Parts []part }
		FinishReason string
	}
}

func (r response) text(p Provider) (string, bool, error) {
	if r.Type == "error" || len(r.Error) > 0 && string(r.Error) != "null" {
		return "", false, errors.New("chat provider reported an error")
	}
	switch p {
	case OpenAI:
		if len(r.Choices) > 0 {
			choice := r.Choices[0]
			return choice.Message.Content + choice.Delta.Content, false, nil
		}
	case Anthropic:
		var b strings.Builder
		for _, item := range r.Content {
			b.WriteString(item.Text)
		}
		b.WriteString(r.Delta.Text)
		return b.String(), r.Type == "message_stop", nil
	case Gemini:
		if len(r.Candidates) > 0 {
			var b strings.Builder
			for _, item := range r.Candidates[0].Content.Parts {
				if !item.Thought {
					b.WriteString(item.Text)
				}
			}
			return b.String(), r.Candidates[0].FinishReason != "", nil
		}
	default:
		var message part
		if len(r.Message) > 0 {
			if err := json.Unmarshal(r.Message, &message); err != nil {
				return "", false, err
			}
		}
		return message.Content, r.Done, nil
	}
	return "", false, nil
}

// Chat buffers a normal request when onDelta is nil. Otherwise it streams
// SSE or Ollama NDJSON, aborting promptly if the consumer returns an error.
func (c ChatClient) Chat(ctx context.Context, messages []Message, onDelta func(string) error) (string, error) {
	body, err := c.start(ctx, messages, onDelta != nil)
	if err != nil {
		return "", err
	}
	defer body.Close()
	var full strings.Builder
	if onDelta == nil {
		var r response
		if err = json.NewDecoder(io.LimitReader(body, 16<<20)).Decode(&r); err != nil {
			return "", err
		}
		text, _, err := r.text(c.Provider)
		if err != nil {
			return "", err
		}
		full.WriteString(text)
	} else {
		scanner := bufio.NewScanner(body)
		scanner.Buffer(nil, 8<<20)
		done := false
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			if c.Provider != Ollama && c.Provider != "" {
				data, ok := strings.CutPrefix(line, "data:")
				if !ok {
					continue
				}
				line = strings.TrimSpace(data)
				if line == "[DONE]" {
					done = true
					break
				}
			}
			var r response
			if err := json.Unmarshal([]byte(line), &r); err != nil {
				return "", err
			}
			delta, end, err := r.text(c.Provider)
			if err != nil {
				return "", err
			}
			if delta != "" {
				if err = onDelta(delta); err != nil {
					return "", err
				}
				full.WriteString(delta)
			}
			if end {
				done = true
				break
			}
		}
		if err = scanner.Err(); err != nil {
			return "", err
		}
		if !done {
			return "", io.ErrUnexpectedEOF
		}
	}
	if full.Len() == 0 {
		return "", errors.New("empty model response")
	}
	return full.String(), nil
}
