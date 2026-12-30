package reader

import (
	"encoding/xml"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/heartleo/zlib/core/model"
)

func prose(texts ...string) model.IRChapter {
	c := model.IRChapter{Href: "one.xhtml"}
	for _, text := range texts {
		c.Blocks = append(c.Blocks, model.IRBlock{Kind: model.IRBlockParagraph, Text: text})
	}
	return c
}

func compact() model.ReaderPreferences {
	p := Preset(model.PresetClassicSerif)
	p.MarginHorizontal, p.MarginVertical, p.ParagraphIndentEm, p.ParagraphSpacing = 0, 0, 0, 0
	p.FontSize, p.LineHeight = 18, 1.5
	return p
}

func near(t *testing.T, got, want float64) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > 1e-7 {
		t.Fatalf("got %g, want %g", got, want)
	}
}

func TestSurfacesAndPresets(t *testing.T) {
	for id, want := range map[model.ReadingSurface]string{
		model.SurfacePurePaper: "#FDFDFB/#1A1A1A", model.SurfaceSoftIvory: "#F5F1E8/#23201B",
		model.SurfaceQuietSlate: "#252629/#CFCFD4", model.SurfaceTrueNight: "#000000/#C4C4C8", model.SurfaceEInk: "#FFFFFF/#000000",
	} {
		s := SurfaceFor(id)
		if s.ID != id || s.Background+"/"+s.PrimaryInk != want || s.SecondaryInk == "" || s.GlassTint == "" || s.Hairline == "" {
			t.Fatal(s)
		}
		for _, name := range []string{"amber", "sage", "rose", "sky", "ink"} {
			if len(s.Multiply[name]) != 7 {
				t.Fatal(id, name)
			}
		}
	}
	if Preset(model.PresetClassicSerif).FontFamilyCJK == Preset(model.PresetModernSans).FontFamilyCJK ||
		Preset(model.PresetVertical).PageMode != model.PageModeVertical {
		t.Fatal("presets lost their distinct typography")
	}
}

func TestKinsoku(t *testing.T) {
	const forbiddenStart = "，。、；：！？）》】」』”’…—"
	const forbiddenEnd = "（《【「『“‘"
	text := "窗前“细雨。”檐下（春风），《江南》；「月色」——又见……"
	for _, r := range forbiddenStart + forbiddenEnd {
		text += "山" + string(r) + "水"
	}
	c := prose(text)
	for _, mode := range []model.PageMode{model.PageModeSingle, model.PageModeVertical} {
		for size := 1; size <= 23; size++ {
			p := compact()
			p.PageMode = mode
			inline := float64(size) * p.FontSize
			w, h := inline, 120.
			if mode == model.PageModeVertical {
				w, h = h, w
			}
			var joined strings.Builder
			for _, page := range LayoutChapter(&c, p, w, h, nil) {
				for _, line := range page.Lines {
					runs := line.Runs
					if strings.Contains(forbiddenStart, runs[0].Text) || strings.Contains(forbiddenEnd, runs[len(runs)-1].Text) {
						t.Fatalf("%s %d em, illegal line %q", mode, size, string([]rune(text)[line.StartRune:line.EndRune]))
					}
					for _, g := range runs {
						joined.WriteString(g.Text)
					}
				}
			}
			if joined.String() != text {
				t.Fatal("lost text during kinsoku push/pull")
			}
		}
	}
}

func TestOpticalMetrics(t *testing.T) {
	p := compact()
	line := func(text string) Line { c := prose(text); return LayoutChapter(&c, p, 500, 100, nil)[0].Lines[0] }
	for _, pair := range []string{"。”", "），", "》；"} {
		p.PunctuationCompress = false
		wide := line(pair).Width
		p.PunctuationCompress = true
		if narrow := line(pair).Width; narrow >= wide || narrow < p.FontSize {
			t.Fatal(pair, narrow, wide)
		}
	}
	mixed := line("春A秋2冬")
	for i, g := range mixed.Runs[1:] {
		prev := mixed.Runs[i]
		near(t, g.X-prev.X-prev.Width, p.FontSize/6)
	}
	p.AutoCJKLatinSpace = false
	near(t, mixed.Width-line("春A秋2冬").Width, 4*p.FontSize/6)
	if line("iiii").Width >= line("WWWW").Width {
		t.Fatal("Latin advances are not proportional")
	}
	c := prose("“江南”又绿")
	l := LayoutChapter(&c, p, 3.5*p.FontSize, 100, nil)[0].Lines[0]
	if l.X >= 0 || l.X+l.Width <= 3.5*p.FontSize || !l.Runs[0].OverhangStart || !l.Runs[len(l.Runs)-1].OverhangEnd {
		t.Fatal(l)
	}
	p.OpticalMarginAlign = false
	near(t, line("“风”").X, 0)
}

func TestOpticalBoundaries(t *testing.T) {
	p := compact()
	c := prose("iW")
	pg := LayoutChapter(&c, p, 300, 100, nil)[0]
	g := pg.Lines[0].Runs[1]
	if HitTest(pg, g.X+.1, g.Y+2) != 1 {
		t.Error("near edge of wide letter selected the narrow neighbor")
	}
	c = prose(strings.Repeat("风", 20) + "声。")
	pg = LayoutChapter(&c, p, 20*p.FontSize, 100, nil)[0]
	if n := len(pg.Lines[1].Runs); n < 3 {
		t.Error("isolated final character and stop")
	}
	for _, text := range []string{"风起 ，云涌", "风起（ 云涌）"} {
		c = prose(text)
		for w := 2.; w < 5; w += .25 {
			for _, line := range LayoutChapter(&c, p, w*p.FontSize, 200, nil)[0].Lines {
				visible := strings.TrimSpace(string([]rune(text)[line.StartRune:line.EndRune]))
				if strings.HasPrefix(visible, "，") || strings.HasSuffix(visible, "（") {
					t.Errorf("space defeated kinsoku at %g em: %s", w, visible)
				}
			}
		}
	}
}

func TestPageModesAndHitTesting(t *testing.T) {
	c := prose("溪水清如玉。\n月照山间。", strings.Repeat("晚风Noctua又起，旧雨还来。", 9))
	source := []rune(ChapterText(&c))
	for _, mode := range []model.PageMode{model.PageModeSingle, model.PageModeDual, model.PageModeScroll, model.PageModeVertical} {
		p := compact()
		p.PageMode = mode
		pages := LayoutChapter(&c, p, 260, 132, nil)
		if mode == model.PageModeScroll {
			if len(pages) != 1 || pages[0].Height <= 132 {
				t.Fatal("scroll height", pages[0].Height)
			}
		} else if len(pages) < 2 {
			t.Fatal("no pagination", mode)
		}
		first := pages[0]
		if mode == model.PageModeVertical && first.Lines[0].X <= first.Lines[1].X {
			t.Fatal("vertical columns must progress right to left")
		}
		if mode == model.PageModeDual {
			if len(first.Columns) != 2 || first.Columns[0].X+first.Columns[0].Width >= first.Columns[1].X ||
				first.Lines[0].Column != 0 || first.Lines[len(first.Lines)-1].Column != 1 {
				t.Fatal("missing second leaf or gutter")
			}
		}
		last := -1
		for _, page := range pages {
			for _, l := range page.Lines {
				for _, g := range l.Runs {
					if g.StartRune <= last || g.Text != string(source[g.StartRune:g.EndRune]) || g.BlockIndex != l.BlockIndex {
						t.Fatalf("bad run %v", g)
					}
					last = g.StartRune
					hit := HitTest(page, g.X+g.Width/2, g.Y+g.Height/2)
					if hit != last {
						t.Fatalf("%s page %d hit %d, want %d", mode, page.Index, hit, last)
					}
				}
			}
		}
		if last != len(source)-1 {
			t.Fatal("missing end of chapter")
		}
	}
}

func TestVerticalPresentationPreservesSource(t *testing.T) {
	const source = "曰：「山中無事，惟聽水耳。」『風』、（松）《書》〈序〉【卷】；雲—雨…"
	const display = "曰︰﹁山中無事︐惟聽水耳︒﹂﹃風﹄︑︵松︶︽書︾︿序﹀︻卷︼︔雲︱雨︙"
	chapter := prose(source)
	p := compact()
	p.PageMode = model.PageModeVertical
	page := LayoutChapter(&chapter, p, 400, 1100, nil)[0]
	svg := RenderPageSVG(page, SurfaceFor(p.Surface), p)
	var doc struct {
		Marks []struct {
			Text string  `xml:",chardata"`
			X    float64 `xml:"x,attr"`
		} `xml:"g>g>text"`
	}
	if err := xml.Unmarshal([]byte(svg), &doc); err != nil {
		t.Fatal(err)
	}
	runs := page.Lines[0].Runs
	if len(doc.Marks) != len(runs) || len(runs) != utf8.RuneCountInString(source) {
		t.Fatalf("expected one source run and SVG mark per rune, got %d and %d", len(runs), len(doc.Marks))
	}
	var painted strings.Builder
	original := []rune(source)
	for i, g := range runs {
		if g.DisplayText() != doc.Marks[i].Text {
			t.Fatalf("layout paints %q, SVG paints %q", g.DisplayText(), doc.Marks[i].Text)
		}
		painted.WriteString(doc.Marks[i].Text)
		near(t, doc.Marks[i].X, page.Lines[0].Baseline)
		hit := HitTest(page, g.Baseline, g.Y+g.Height/2)
		if g.Text != string(original[i]) || g.StartRune != i || g.EndRune != i+1 || hit != i {
			t.Fatalf("run %d changed source address: %+v, hit %d", i, g, hit)
		}
	}
	if painted.String() != display {
		t.Errorf("painted %q, want %q", painted.String(), display)
	}
	for _, i := range []int{1, 12} {
		stop, bracket := runs[i], runs[i+1]
		near(t, stop.Y+stop.Height, bracket.Y)
		if stop.Height+bracket.Height >= 1.5*p.FontSize {
			t.Errorf("loose vertical pair %s%s", stop.Text, bracket.Text)
		}
	}
	start, end := SnapSelection(ChapterText(&chapter), 2, 13)
	loc := CreateLocator(&chapter, start, end, 0, len(runs))
	if loc.CharOffset != 2 || loc.Quote.Exact != "「山中無事，惟聽水耳。」" {
		t.Fatalf("lost source punctuation in selection: %d %q", loc.CharOffset, loc.Quote.Exact)
	}
	p.PageMode = model.PageModeSingle
	for _, g := range LayoutChapter(&chapter, p, 1100, 400, nil)[0].Lines[0].Runs {
		if g.DisplayText() != g.Text {
			t.Fatalf("horizontal form changed: %q", g.DisplayText())
		}
	}
}

func TestSVGVerticalFormsStayUpright(t *testing.T) {
	// Include both converted punctuation and presentation forms supplied
	// directly by a book. Adjacent Latin text still needs mixed orientation.
	p := Preset(model.PresetVertical)
	c := prose("「山。」﹁水︒﹂︐\ufe1f︰\ufe4fA")
	page := LayoutChapter(&c, p, 400, 800, nil)[0]
	var doc struct {
		Marks []struct {
			Text        string  `xml:",chardata"`
			Mode        string  `xml:"writing-mode,attr"`
			Orientation string  `xml:"text-orientation,attr"`
			Anchor      string  `xml:"text-anchor,attr"`
			X           float64 `xml:"x,attr"`
		} `xml:"g>g>text"`
	}
	if err := xml.Unmarshal([]byte(RenderPageSVG(page, SurfaceFor(p.Surface), p)), &doc); err != nil {
		t.Fatal(err)
	}
	want := []rune("﹁山︒﹂﹁水︒﹂︐\ufe1f︰\ufe4fA")
	if len(doc.Marks) != len(want) {
		t.Fatalf("got %d marks, want %d", len(doc.Marks), len(want))
	}
	for i, mark := range doc.Marks {
		if mark.Text != string(want[i]) {
			t.Fatalf("mark %d: got %q, want %q", i, mark.Text, want[i])
		}
		near(t, mark.X, page.Lines[0].Baseline)
		switch mark.Text {
		case "山", "水", "A":
			if mark.Mode != "vertical-rl" || mark.Orientation != "mixed" {
				t.Fatalf("lost vertical flow for %q", mark.Text)
			}
		default:
			if mark.Mode != "horizontal-tb" || mark.Orientation != "upright" || mark.Anchor != "middle" {
				t.Fatalf("presentation form %U must be upright and centered, got %+v", want[i], mark)
			}
		}
	}
}

func TestSVGLanguageAndSpine(t *testing.T) {
	for _, tc := range []struct {
		mode       model.PageMode
		text, lang string
	}{
		{model.PageModeVertical, "山水", "zh-Hant"},
		{model.PageModeSingle, "繁體中文與書頁，风", "zh-Hant"},
		{model.PageModeDual, "简体中文与书页，風", "zh-Hans"},
	} {
		c := prose(tc.text)
		p := compact()
		p.PageMode, p.MarginVertical = tc.mode, 74
		page := LayoutChapter(&c, p, 1440, 940, nil)[0]
		svg := RenderPageSVG(page, SurfaceFor(p.Surface), p)
		if !strings.Contains(svg, `xml:lang="`+tc.lang+`"`) {
			t.Errorf("%s: expected %s", tc.mode, tc.lang)
		}
		if tc.mode == model.PageModeDual && !strings.Contains(svg, `d="M720 74v792"`) {
			t.Errorf("spine should span the text area from y=74 to y=866")
		}
	}
}

func TestSelectionAndSVG(t *testing.T) {
	for _, tc := range []struct {
		text string
		a, b int
		want string
	}{
		{"望Noctua山", 5, 3, "Noctua"}, {"江南，春雨。”", 4, 4, "春雨。”"},
		{"江南，春雨。", 1, 2, "南"}, {"cafe\u0301!", 1, 3, "cafe\u0301"}, {"  词  ", -2, 30, "词"},
	} {
		a, b := SnapSelection(tc.text, tc.a, tc.b)
		if got := string([]rune(tc.text)[a:b]); got != tc.want {
			t.Errorf("got %q want %q", got, tc.want)
		}
	}
	p := Preset(model.PresetVertical)
	p.FontFamilyCJK = `A"><script>`
	c := prose("山<&水")
	pg := LayoutChapter(&c, p, 350, 450, nil)[0]
	s := SurfaceFor(p.Surface)
	got := RenderPageSVG(pg, s, p, true)
	if err := xml.Unmarshal([]byte(got), new(any)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "<script>") || !strings.Contains(got, "vertical-rl") || !strings.Contains(got, "stroke-dasharray") ||
		strings.Contains(RenderPageSVG(pg, s, p), "stroke-dasharray") || got != RenderPageSVG(pg, s, p, true) {
		t.Fatal(got)
	}
}

func TestLocatorTiers(t *testing.T) {
	c := prose("一二三四五六七八九十甲乙丙丁戊己庚辛", "月照溪山深处，雨落檐前。归舟过桥又一弯，灯影微明。")
	c.Index = 12
	loc := CreateLocator(&c, 19, 25, 100, 200)
	if loc.Quote.Exact != "月照溪山深处" || utf8.RuneCountInString(loc.Quote.Prefix) != 16 || utf8.RuneCountInString(loc.Quote.Suffix) != 16 ||
		loc.EPUBCFI != "/6/26!/4/4/1:0" || loc.CharOffset != 19 {
		t.Fatal(loc, *loc.Quote)
	}
	near(t, loc.Progression, 19/float64(utf8.RuneCountInString(ChapterText(&c))))
	near(t, loc.TotalProgression, 119./200)
	check := func(chs []model.IRChapter, l model.Locator, ci, offset int, low, high float64) {
		t.Helper()
		i, pos, score := ResolveLocator(chs, l)
		if i != ci || pos != offset || score < low || score > high {
			t.Fatalf("resolved (%d,%d,%.3f), want (%d,%d) confidence %g..%g", i, pos, score, ci, offset, low, high)
		}
	}
	check([]model.IRChapter{c}, loc, 0, 19, 1, 1)
	check([]model.IRChapter{c}, model.Locator{EPUBCFI: loc.EPUBCFI}, 0, 19, 1, 1)
	check([]model.IRChapter{c}, model.Locator{ChapterHref: c.Href, CharOffset: 7}, 0, 7, 1, 1)
	edited := prose("新序", c.Blocks[0].Text, "月照溪山幽深处，雨落檐前。归舟过桥又一弯，灯影微明。")
	check([]model.IRChapter{edited}, loc, 0, 22, .7, .99)
	edited.Blocks[2].Text = "月照 溪 山深处。雨落檐前。归舟过桥又一弯，灯影微明。"
	edited.Href = "other.txt"
	check([]model.IRChapter{prose("夜色"), edited}, loc, 1, 22, .7, .99)
	check([]model.IRChapter{prose("山川河流")}, model.Locator{ChapterHref: "missing", Progression: .5, Quote: &model.QuoteAnchor{Exact: "无处可寻"}}, 0, 2, .1, .4)
	check(nil, loc, -1, 0, 0, 0)
}

func TestRepeatedQuotationAndCaret(t *testing.T) {
	c := prose("风清。月明。云起。月明。雨落。")
	edited := prose("又一夜。" + c.Blocks[0].Text)
	for _, end := range []int{9, 11} {
		loc := CreateLocator(&c, 9, end, 0, 15)
		_, at, conf := ResolveLocator([]model.IRChapter{edited}, loc)
		if at != 13 || conf < .75 {
			t.Fatal(at, conf)
		}
	}
}

func TestQuoteAfterPurification(t *testing.T) {
	c := prose("前记：“冬雪落满江岸。”尾声")
	loc := CreateLocator(&c, 3, 12, 0, 14)
	for _, tc := range []struct {
		text string
		want int
	}{
		{"新版前记：冬雪落满江岸。尾声", 5},
		{"新版前记：“冬雪落满江岸。”尾声", 5},
	} {
		_, at, score := ResolveLocator([]model.IRChapter{prose(tc.text)}, loc)
		if at != tc.want || score < .7 {
			t.Errorf("punctuation cleanup moved anchor to %d, score %g", at, score)
		}
	}
	quote := "灯火" + strings.Repeat("月落乌啼", 42) + "渔船"
	c = prose("题" + quote + "记")
	edited := prose("新版题" + strings.Replace(quote, "月落", "月沉", 1) + "记")
	loc = CreateLocator(&c, 1, 1+utf8.RuneCountInString(quote), 0, 175)
	_, at, score := ResolveLocator([]model.IRChapter{edited}, loc)
	if at != 3 || score < .7 {
		t.Errorf("edited long quote resolved at %d, score %g", at, score)
	}
}

func TestSpringAt120Hz(t *testing.T) {
	for _, damping := range []float64{22, 40, 65} {
		for _, drag := range []struct{ pos, v, target float64 }{{.25, 0, 0}, {.85, 0, 1}, {.25, 3, 1}, {.6, -2, 0}} {
			s := NewSpring(0, 1)
			s.Damping, s.Stiffness = damping, 400
			s.Release(drag.pos, drag.v)
			near(t, s.Target, drag.target)
			other := s
			for range 12 {
				s.Step(1. / 120)
			}
			near(t, s.Position, other.Step(.1))
			near(t, s.Velocity, other.Velocity)
			for range 240 {
				s.Step(1. / 120)
			}
			if !s.Settled() || s.Velocity != 0 || s.Position != s.Target {
				t.Fatal(s)
			}
		}
	}
}

func TestSessionNavigationAndAnnotations(t *testing.T) {
	p := compact()
	book := &model.BookIR{Title: "Book", Chapters: []model.IRChapter{prose("一二三四五六七八"), prose("雨Noctua后")}}
	book.Chapters[1].Index, book.Chapters[1].Href = 1, "two.xhtml"
	s := NewSession(book, p, 72, 27, nil)
	if s.HUDVisible() || s.PageCount() != 2 {
		t.Fatal(s.PageCount())
	}
	// Exhaust all short input sequences against a flat list of page starts.
	offsets := []int{0, 4, 0, 1, 7}
	for seq := 0; seq < 729; seq++ {
		s.Seek(0, 0)
		page, hud, steps := 0, false, seq
		for range 6 {
			action := steps % 3
			steps /= 3
			if action == 0 {
				s.ToggleHUD()
				hud = !hud
			} else {
				next := page + 1
				if action == 2 {
					next = page - 1
				}
				var moved bool
				if action == 1 {
					moved = s.NextPage()
				} else {
					moved = s.PreviousPage()
				}
				want := next >= 0 && next < len(offsets)
				if moved != want {
					t.Fatalf("sequence %d action %d from %d, moved %t", seq, action, page, moved)
				}
				if want {
					page, hud = next, false
				}
			}
			pg, ok := s.CurrentPage()
			if !ok || pg.StartRune != offsets[page] || s.HUDVisible() != hud || (pg.ChapterIndex == 1) != (page >= 2) {
				t.Fatalf("sequence %d want page %d, got chapter %d offset %d", seq, page, pg.ChapterIndex, pg.StartRune)
			}
		}
	}
	s.Seek(1, 4)
	s.Reflow(p, 400, 200)
	if s.Locator().CharOffset != 4 {
		t.Fatal("lost position on reflow")
	}
	a, err := s.Annotate("book", 3, 5, "sage", "note")
	if err != nil || a.SelectedText != "Noctua" || a.Kind != model.AnnotationNote || a.EndLocator.CharOffset != 7 || a.StyleMode != "multiply" || len(a.ID) != 26 {
		t.Fatal(a, err)
	}
	near(t, a.Locator.TotalProgression, 9./16)
	s.Seek(0, 0)
	if s.Restore(a.Locator) != 1 || s.Locator().CharOffset != 1 {
		t.Fatal("cannot restore annotation")
	}
}

func TestReferenceManifests(t *testing.T) {
	files, err := filepath.Glob("../../plugins/noctua/examples/*/plugin.json")
	if err != nil || len(files) != 5 {
		t.Fatal(files, err)
	}
	want := map[model.PluginCapability]string{
		model.PluginCapContentSource: "opds-public-catalog", model.PluginCapMetadata: "arxiv-metadata",
		model.PluginCapPurify: "cjk-editorial-purify", model.PluginCapAssist: "local-kokoro-tts",
		model.PluginCapExport: "obsidian-daily-notes",
	}
	for _, f := range files {
		m, err := LoadPluginManifest(f)
		if err != nil {
			t.Fatal(f, err)
		}
		if len(m.Capabilities) != 1 || want[m.Capabilities[0]] != m.ID || m.SHA256 == "" {
			t.Fatal(m)
		}
		delete(want, m.Capabilities[0])
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestManifestRejections(t *testing.T) {
	const base = `{"name":"Test","id":"test","description":"Fixture","version":"1.0.0","entrypoint":"main.js","capabilities":["assist"]`
	if _, err := ValidatePluginManifest([]byte(base + "}")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(base, "assist", "unknown", 1), strings.Replace(base, "main.js", "../entry.js", 1),
		base + `,"permissions":["network:all"]`, base + `,"permissions":["export:markdown"]`,
		base + `,"permissions":["network:https","network:https"]`, base + `,"id":"second"`,
		base + `,"permissions":null`, base + `,"unexpected":false`, base + `,"sha256":"bad"`,
		base + `,"ui":"ui/index.html"`, base + `,"permissions":["ui:webview"]`,
	} {
		if _, err := ValidatePluginManifest([]byte(bad + "}")); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.json")
	for name, value := range map[string]string{"main.js": "fixture", "plugin.json": base + `,"sha256":"` + strings.Repeat("0", 64) + `"}`} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := LoadPluginManifest(path); err == nil || !strings.Contains(err.Error(), "mismatch") {
		t.Fatal(err)
	}
}
