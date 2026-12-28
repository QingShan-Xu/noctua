package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/andybalholm/cascadia"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/purify"
)

const (
	maxRows         = 10000
	maxExtractBytes = 8 << 20
)

var errRuleLimit = errors.New("source: extraction limit exceeded")

type RuleEngine struct{ JS JSSandbox }

// Extract returns a value per matched node or JSON item. An omitted CSS
// projection selects text. Regex pairs run left-to-right, followed by an
// optional terminal @js: program, evaluated once per value.
func (e RuleEngine) Extract(ctx context.Context, input, rule, baseURL string) ([]string, error) {
	return e.extract(ctx, input, rule, baseURL, false)
}

func (e RuleEngine) extract(ctx context.Context, input, rule, baseURL string, rows bool) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(input) > maxExtractBytes || len(rule) > 64<<10 {
		return nil, errRuleLimit
	}
	selection, script, hasJS := strings.Cut(rule, "@js:")
	if hasJS {
		// A broad selector must not multiply the per-VM timeout by the
		// number of rows in the document.
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
	}
	parts := strings.Split(selection, "##")
	if len(parts) > 33 || len(parts)%2 == 0 {
		return nil, errors.New("source: expected regex pattern and replacement pairs")
	}
	selector := strings.TrimSpace(parts[0])
	var values []string
	var err error
	switch {
	case selector == "":
		values = []string{input}
	case strings.HasPrefix(selector, "$"):
		values, err = extractJSON(input, selector)
	default:
		values, err = extractCSS(input, selector, baseURL, rows)
	}
	if err != nil {
		return nil, err
	}
	var engine *purify.Engine
	if len(parts) > 1 {
		var rules []model.PurifyRule
		for i := 1; i < len(parts); i += 2 {
			rules = append(rules, model.PurifyRule{
				Scope: model.PurifyScopeGlobal, Enabled: true, IsRegex: true,
				Pattern: parts[i], Replacement: parts[i+1],
			})
		}
		engine = purify.NewEngine(rules)
	}
	total := 0
	for i, value := range values {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if engine != nil {
			result := engine.Apply(value, purify.ApplyOptions{})
			if len(result.Diagnostics) > 0 {
				return nil, fmt.Errorf("source: regex: %w", result.Diagnostics[0].Err)
			}
			value = result.Text
		}
		if hasJS {
			value, err = e.JS.Run(ctx, script, value, baseURL)
			if err != nil {
				return nil, err
			}
		}
		total += len(value)
		if total > maxExtractBytes {
			return nil, errRuleLimit
		}
		values[i] = value
	}
	return values, nil
}

// Keep @ inside quoted attributes intact.
func cssSteps(rule string) []string {
	var parts []string
	start := 0
	var quote rune
	for i, r := range rule {
		if quote != 0 {
			if r == quote {
				quote = 0
			}
		} else if r == '\'' || r == '"' {
			quote = r
		} else if r == '@' {
			if i > start {
				parts = append(parts, strings.TrimSpace(rule[start:i]))
			}
			start = i + 1
		}
	}
	if start < len(rule) {
		parts = append(parts, strings.TrimSpace(rule[start:]))
	}
	return parts
}

func extractCSS(input, rule, base string, rows bool) ([]string, error) {
	parts := cssSteps(rule)
	if len(parts) == 0 || len(parts) > 64 {
		return nil, errors.New("source: invalid CSS chain")
	}
	projection := "text"
	if rows {
		projection = "outerHtml"
	}
	last := parts[len(parts)-1]
	if len(parts) > 1 || strings.HasPrefix(rule, "@") || last == "text" || last == "href" || last == "src" || last == "html" {
		switch last {
		case "text", "textNodes", "html", "outerHtml", "href", "src", "alt", "title", "content", "value":
			projection, parts = last, parts[:len(parts)-1]
		default:
			if strings.HasPrefix(last, "data-") || strings.HasPrefix(last, "attr:") {
				projection, parts = strings.TrimPrefix(last, "attr:"), parts[:len(parts)-1]
			}
		}
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(input))
	if err != nil {
		return nil, err
	}
	sel := doc.Selection
	if len(parts) == 0 {
		sel = doc.Find("body").Children().First()
	}
	for _, part := range parts {
		index, indexed := 0, false
		if strings.HasPrefix(part, "class.") || strings.HasPrefix(part, "tag.") || strings.HasPrefix(part, "id.") {
			kind, value, _ := strings.Cut(part, ".")
			if j := strings.LastIndexByte(value, '.'); j > 0 {
				if n, err := strconv.Atoi(value[j+1:]); err == nil {
					index, indexed, value = n, true, value[:j]
				}
			}
			part = map[string]string{"class": ".", "tag": "", "id": "#"}[kind] + value
		}
		matcher, err := cascadia.Compile(strings.TrimPrefix(part, "css:"))
		if err != nil {
			return nil, errors.New("source: invalid CSS selector")
		}
		sel = sel.FindMatcher(matcher)
		if indexed {
			sel = sel.Eq(index)
		}
		if sel.Length() > maxRows {
			return nil, errRuleLimit
		}
	}
	values := make([]string, 0, sel.Length())
	size := 0
	for i := 0; i < sel.Length(); i++ {
		node := sel.Eq(i)
		var value string
		switch projection {
		case "text":
			value = strings.TrimSpace(node.Text())
		case "textNodes":
			value = strings.TrimSpace(node.Contents().Not("*").Text())
		case "html":
			value, err = node.Html()
		case "outerHtml":
			value, err = goquery.OuterHtml(node)
		default:
			var found bool
			value, found = node.Attr(projection)
			if !found {
				continue
			}
			if base != "" && (projection == "href" || projection == "src") {
				value = resolve(base, value)
			}
		}
		if err != nil {
			return nil, err
		}
		size += len(value)
		if size > maxExtractBytes {
			return nil, errRuleLimit
		}
		values = append(values, value)
	}
	return values, nil
}

func extractJSON(input, path string) ([]string, error) {
	var root any
	dec := json.NewDecoder(strings.NewReader(input))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil || dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("source: invalid JSON")
	}
	nodes := []any{root}
	invalid := errors.New("source: invalid JSONPath")
	path = path[1:]
	for steps := 0; path != ""; steps++ {
		if steps >= 128 {
			return nil, errRuleLimit
		}
		key := ""
		array := false
		index := 0
		switch path[0] {
		case '.':
			path = path[1:]
			end := strings.IndexAny(path, ".[")
			if end < 0 {
				end = len(path)
			}
			key, path = path[:end], path[end:]
		case '[':
			var ok bool
			key, path, ok = strings.Cut(path[1:], "]")
			if !ok {
				return nil, invalid
			}
			if len(key) >= 2 && (key[0] == '\'' || key[0] == '"') && key[0] == key[len(key)-1] {
				key = key[1 : len(key)-1]
			} else {
				array = true
				if key != "*" {
					var err error
					index, err = strconv.Atoi(key)
					if err != nil || index < 0 {
						return nil, invalid
					}
				}
			}
		default:
			return nil, invalid
		}
		if key == "" {
			return nil, invalid
		}
		var next []any
		for _, n := range nodes {
			if array {
				list, _ := n.([]any)
				if key == "*" {
					if len(next)+len(list) > maxRows {
						return nil, errRuleLimit
					}
					next = append(next, list...)
				} else if index < len(list) {
					next = append(next, list[index])
				}
			} else if obj, ok := n.(map[string]any); ok {
				if item, ok := obj[key]; ok {
					next = append(next, item)
				}
			}
		}
		nodes = next
	}
	values := make([]string, 0, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if str, ok := node.(string); ok {
			values = append(values, str)
			continue
		}
		encoded, err := json.Marshal(node)
		if err != nil {
			return nil, err
		}
		values = append(values, string(encoded))
	}
	return values, nil
}
