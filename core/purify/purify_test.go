package purify

import (
	"slices"
	"strings"
	"testing"

	"github.com/heartleo/zlib/core/model"
)

func TestScopeAndOrder(t *testing.T) {
	rules := []model.PurifyRule{
		{ID: "book", Enabled: true, Scope: "book", ScopeID: "b", OrderIndex: -1, Pattern: "c", Replacement: "done"},
		{ID: "source", Enabled: true, Scope: "source", ScopeID: "s", Pattern: "b", Replacement: "c"},
		{ID: "other", Enabled: true, Scope: "source", ScopeID: "other", Pattern: "c", Replacement: "wrong"},
		{ID: "g2", Enabled: true, Scope: "global", OrderIndex: 9, Pattern: "a", Replacement: "b"},
		{ID: "g1", Enabled: true, Scope: "global", OrderIndex: 1, Pattern: "start", Replacement: "a"},
		{ID: "disabled", Scope: "global", Pattern: "start", Replacement: "wrong"},
		{ID: "empty", Enabled: true, Scope: "book", Pattern: "b", Replacement: "wrong"},
	}
	e := NewEngine(rules)
	rules[0].Replacement = "changed"
	r := e.Apply("start", ApplyOptions{SourceID: "s", BookID: "b"})
	if r.Text != "done" || !slices.Equal(r.Applied, []string{"g1", "g2", "source", "book"}) || len(r.Diagnostics) != 0 {
		t.Fatal(r)
	}
	if got := e.Apply("start", ApplyOptions{}).Text; got != "b" {
		t.Fatal(got)
	}
}

func TestRegexLiteralAndPreview(t *testing.T) {
	e := NewEngine([]model.PurifyRule{
		{ID: "bad", Enabled: true, Scope: "global", IsRegex: true, Pattern: "["},
		{ID: "mark", Enabled: true, Scope: "global", Pattern: "[*]", Replacement: "$1"},
		{ID: "strip", Enabled: true, Scope: "global", IsRegex: true, Pattern: `\d+: (\w+)`, Replacement: "<$1>"},
	})
	r := e.Apply("[*] 21: text", ApplyOptions{})
	if r.Text != "$1 <text>" || len(r.Diagnostics) != 1 || r.Diagnostics[0].RuleID != "bad" || r.Diagnostics[0].Err == nil {
		t.Fatal(r)
	}
	d := e.Preview("aa", model.PurifyRule{Pattern: "a", Replacement: "b"})
	if d.Before != "aa" || d.After != "bb" || d.Matches != 2 || d.Err != nil {
		t.Fatal(d)
	}
	for _, rule := range []model.PurifyRule{{}, {IsRegex: true, Pattern: "("}, {Pattern: "x", Replacement: strings.Repeat("a", 65536)}, {Pattern: "(x+)", Replacement: strings.Repeat("$1", 2048), IsRegex: true}} {
		d = e.Preview(strings.Repeat("x", 20000), rule)
		if d.Err == nil || d.After != d.Before {
			t.Fatal("unsafe draft changed text")
		}
	}
}

func TestHealingAndNormalization(t *testing.T) {
	e := NewEngine(nil)
	opts := ApplyOptions{Options: Options{Whitespace: true, HealLineWraps: true, StripInvisible: true, NormalizeWidth: true, NormalizePunctuation: true}}
	text := "\ufeff第一章　风\r\n这\u200b是\r\n断行,你好！\x00\n“我们\n走吧。”\n「好」\n\n\nA  long\nline.\n下一段\n　　新段ＡＢ１２"
	expected := "第一章 风\n这是断行，你好！\n“我们走吧。”\n「好」\n\nA long line.\n下一段\n新段AB12"
	if got := e.Apply(text, opts).Text; got != expected {
		t.Fatalf("%q", got)
	}
	if got := e.Apply(text, ApplyOptions{}).Text; got != text {
		t.Fatal("opt-out changed input")
	}
}

func TestChineseAndOverrides(t *testing.T) {
	e := NewEngine(nil)
	a, b := "皇后在臺灣圖書館閱讀漢語小說，頭髮乾淨。", "皇后在台湾图书馆阅读汉语小说，头发干净。"
	opts := ApplyOptions{Options: Options{Conversion: "t2s"}}
	if got := e.Apply(a, opts).Text; got != b {
		t.Fatal(got)
	}
	opts.Conversion = "s2t"
	if got := e.Apply(b, opts).Text; got != a {
		t.Fatal(got)
	}
	opts.Overrides = map[string]string{"台": "臺", "台湾": "台灣", "汉语": "中文"}
	if got := e.Apply("台湾汉语书", opts).Text; got != "台灣中文書" {
		t.Fatal(got)
	}
}

func TestBookIRPreservesOriginal(t *testing.T) {
	e := NewEngine(nil)
	original := &model.BookIR{Chapters: []model.IRChapter{{Title: "書", Blocks: []model.IRBlock{
		{Kind: model.IRBlockParagraph, Text: "書\n頁", HTML: "<p>書頁</p>"},
		{Kind: model.IRBlockVerse, Text: "書\n頁"},
		{Kind: model.IRBlockCode, Text: "書\n頁"},
	}}}}
	opts := ApplyOptions{Options: Options{Conversion: "t2s", HealLineWraps: true}}
	ch := e.PurifyBookIR(original, opts).Chapters[0]
	if ch.Title != "书" || ch.Blocks[0].Text != "书页" || ch.Blocks[0].HTML != "" || ch.Blocks[1].Text != "书\n页" || ch.Blocks[2].Text != "書\n頁" {
		t.Fatal(ch)
	}
	if original.Chapters[0].Title != "書" || original.Chapters[0].Blocks[0].Text != "書\n頁" || e.PurifyBookIR(nil, opts) != nil {
		t.Fatal("mutated original")
	}
}

func TestIndependentCleanupStages(t *testing.T) {
	e := NewEngine(nil)
	for _, tc := range []struct {
		opt           Options
		before, after string
	}{
		{Options{HealLineWraps: true}, "\n　　第一段\n未完\n　　第二段\n\n", "\n　　第一段未完\n　　第二段\n\n"},
		{Options{Whitespace: true}, " A\t B \r\n\r\n\r\n C ", "A B\n\nC"},
		{Options{NormalizeWidth: true}, "ＡＢＣ１２３　ｶﾀｶﾅ", "ABC123 カタカナ"},
		{Options{NormalizePunctuation: true}, "你好,中文. 3.14", "你好，中文。 3.14"},
		{Options{StripInvisible: true}, "a\u200c\u2060b\tc", "ab\tc"},
	} {
		if got := e.Apply(tc.before, ApplyOptions{Options: tc.opt}).Text; got != tc.after {
			t.Errorf("got %q, want %q", got, tc.after)
		}
	}
}
