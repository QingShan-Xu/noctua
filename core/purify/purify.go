// Package purify cleans reading text using optional editorial stages followed
// by a stable, scoped list of user rules.
package purify

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/heartleo/zlib/core/model"
)

// Options is opt-in so applying a single rule does not reformat the book.
type Options struct {
	Whitespace           bool
	HealLineWraps        bool
	NormalizeWidth       bool
	NormalizePunctuation bool
	StripInvisible       bool
	Conversion           string            // "t2s", "s2t", or empty
	Overrides            map[string]string // original phrases to preferred spelling
}

type ApplyOptions struct {
	SourceID, BookID string
	Options
}

type Diagnostic struct {
	RuleID string
	Err    error
}

type Result struct {
	Text        string
	Applied     []string // IDs in execution order, only for changes
	Diagnostics []Diagnostic
}

type PreviewDiff struct {
	Before, After string
	Matches       int
	Err           error
}

type compiledRule struct {
	model.PurifyRule
	re  *regexp.Regexp
	err error
}

// Engine snapshots its rules and is safe for concurrent use.
type Engine struct{ rules []compiledRule }

func rank(s model.PurifyScope) int {
	switch s {
	case model.PurifyScopeGlobal:
		return 0
	case model.PurifyScopeSource:
		return 1
	case model.PurifyScopeBook:
		return 2
	}
	return 3
}

func compile(r model.PurifyRule, cache map[string]*regexp.Regexp) compiledRule {
	c := compiledRule{PurifyRule: r}
	switch {
	case r.Pattern == "":
		c.err = errors.New("empty pattern")
	case len(r.Pattern) > 16<<10 || len(r.Replacement) > 64<<10:
		c.err = errors.New("rule exceeds size limit")
	case r.IsRegex:
		c.re = cache[r.Pattern]
		if c.re == nil {
			c.re, c.err = regexp.Compile(r.Pattern)
			if cache != nil && c.err == nil {
				cache[r.Pattern] = c.re
			}
		}
	}
	return c
}

func NewEngine(rules []model.PurifyRule) *Engine {
	e := &Engine{}
	cache := make(map[string]*regexp.Regexp)
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		e.rules = append(e.rules, compile(r, cache))
	}
	slices.SortStableFunc(e.rules, func(a, b compiledRule) int {
		if d := rank(a.Scope) - rank(b.Scope); d != 0 {
			return d
		}
		return cmp.Compare(a.OrderIndex, b.OrderIndex)
	})
	return e
}

// Bound both the match table and expansion before allocating output.
// Captures are contained in the match, even when referenced repeatedly.
func (r compiledRule) replace(s string) (string, int, error) {
	if r.err != nil {
		return s, 0, r.err
	}
	limit := int64(max(len(s), 32<<20))
	tooLarge := errors.New("replacement exceeds processing limit")
	if r.re == nil {
		n := strings.Count(s, r.Pattern)
		if int64(len(s))+int64(n)*int64(len(r.Replacement)-len(r.Pattern)) > limit {
			return s, 0, tooLarge
		}
		return strings.ReplaceAll(s, r.Pattern, r.Replacement), n, nil
	}
	maxMatches := (1 << 19) / (1 + r.re.NumSubexp())
	matches := r.re.FindAllStringSubmatchIndex(s, maxMatches+1)
	if len(matches) > maxMatches {
		return s, 0, tooLarge
	}
	if len(matches) == 0 {
		return s, 0, nil
	}
	var out []byte
	pos := 0
	refs := int64(strings.Count(r.Replacement, "$"))
	for _, m := range matches {
		if int64(len(out)+m[0]-pos+len(r.Replacement))+refs*int64(m[1]-m[0]) > limit {
			return s, 0, tooLarge
		}
		out = append(out, s[pos:m[0]]...)
		out = r.re.ExpandString(out, r.Replacement, s, m)
		pos = m[1]
	}
	if int64(len(out)+len(s)-pos) > limit {
		return s, 0, tooLarge
	}
	return string(append(out, s[pos:]...)), len(matches), nil
}

// Preview isolates one draft, including disabled rules, from all other stages.
func (e *Engine) Preview(text string, rule model.PurifyRule) PreviewDiff {
	c := compile(rule, nil)
	after, n, err := c.replace(text)
	return PreviewDiff{Before: text, After: after, Matches: n, Err: err}
}

func (e *Engine) Apply(text string, opts ApplyOptions) Result {
	return e.apply(text, opts, converter(opts.Options))
}

func (e *Engine) apply(text string, opts ApplyOptions, convert *strings.Replacer) Result {
	result := Result{Text: clean(text, opts.Options)}
	if convert != nil {
		result.Text = convert.Replace(result.Text)
	}
	for _, r := range e.rules {
		switch r.Scope {
		case model.PurifyScopeSource:
			if opts.SourceID == "" || r.ScopeID != opts.SourceID {
				continue
			}
		case model.PurifyScopeBook:
			if opts.BookID == "" || r.ScopeID != opts.BookID {
				continue
			}
		case model.PurifyScopeGlobal:
		default:
			result.Diagnostics = append(result.Diagnostics, Diagnostic{r.ID, errors.New("unknown rule scope")})
			continue
		}
		updated, _, err := r.replace(result.Text)
		if err != nil {
			result.Diagnostics = append(result.Diagnostics, Diagnostic{r.ID, err})
			continue
		}
		if updated != result.Text {
			result.Text = updated
			result.Applied = append(result.Applied, r.ID)
		}
	}
	return result
}

// PurifyBookIR copies the text tree, sharing immutable resources and metadata.
// Code and image blocks retain their exact representation. A modified text
// block drops its stale HTML fallback so renderers cannot restore removed text.
func (e *Engine) PurifyBookIR(ir *model.BookIR, opts ApplyOptions) *model.BookIR {
	if ir == nil {
		return nil
	}
	out := *ir
	out.Chapters = slices.Clone(ir.Chapters)
	convert := converter(opts.Options)
	for i := range out.Chapters {
		chapter := &out.Chapters[i]
		chapter.Title = e.apply(chapter.Title, opts, convert).Text
		chapter.Blocks = slices.Clone(chapter.Blocks)
		for j := range chapter.Blocks {
			b := &chapter.Blocks[j]
			if b.Kind == model.IRBlockCode || b.Kind == model.IRBlockImage || b.Kind == model.IRBlockDivider || b.Text == "" {
				continue
			}
			blockOpts := opts
			if b.Kind == model.IRBlockVerse {
				blockOpts.HealLineWraps = false
			}
			if updated := e.apply(b.Text, blockOpts, convert).Text; updated != b.Text {
				b.Text, b.HTML = updated, ""
			}
		}
	}
	return &out
}
