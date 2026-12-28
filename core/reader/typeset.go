package reader

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/heartleo/zlib/core/model"
)

// Measurer returns the untracked advance in logical pixels.
type Measurer interface {
	Advance(r rune, fontSize float64) float64
}

// DefaultMeasurer uses full CJK cells and proportional Roman metrics without
// consulting host fonts. Clients can supply a shaped font's own measurements.
type DefaultMeasurer struct{}

func (DefaultMeasurer) Advance(r rune, em float64) float64 {
	switch {
	case r == '\t':
		return em
	case unicode.IsMark(r), unicode.Is(unicode.Cf, r):
		return 0
	case r == ' ':
		return .25 * em
	case strings.ContainsRune("ilI.,:;!'|", r):
		return .28 * em
	case strings.ContainsRune("frt()[]", r):
		return .34 * em
	case strings.ContainsRune("mwMW@%", r):
		return .84 * em
	case strings.ContainsRune("aceosuvxyz", r):
		return .455 * em
	case unicode.IsUpper(r) && unicode.Is(unicode.Latin, r):
		return .68 * em
	case latin(r), r < 128:
		return .5 * em
	default:
		return em
	}
}

type codeMeasurer struct{ DefaultMeasurer }

func (m codeMeasurer) Advance(r rune, em float64) float64 {
	if r == '\t' {
		return 2.4 * em
	}
	if r >= ' ' && r < 127 {
		return .6 * em
	}
	return m.DefaultMeasurer.Advance(r, em)
}

func latin(r rune) bool { return unicode.Is(unicode.Latin, r) || r >= '0' && r <= '9' }
func cjk(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

func opening(r rune) bool { return strings.ContainsRune("（《〈【「『“‘〔〖［｛", r) }
func closing(r rune) bool {
	return strings.ContainsRune("，。、；：！？）》〉】」』”’〕〗］｝…—", r)
}
func noStart(r rune) bool { return closing(r) || strings.ContainsRune(",.:;!?)]}", r) }
func noEnd(r rune) bool   { return opening(r) || strings.ContainsRune("([{", r) }

// Breaks and tracking use the source character. Only measurement and painting
// use these upright presentation forms, even on renderers without OpenType vert.
var verticalForms = map[rune]rune{
	'「': '﹁', '」': '﹂', '『': '﹃', '』': '﹄',
	'（': '︵', '）': '︶', '《': '︽', '》': '︾',
	'〈': '︿', '〉': '﹀', '【': '︻', '】': '︼',
	'：': '︰', '；': '︔', '，': '︐', '、': '︑',
	'。': '︒', '—': '︱', '…': '︙',
}

// Rect is a physical box measured from the page's top left.
type Rect struct{ X, Y, Width, Height float64 }

// A GlyphRun contains one independently positioned cluster. Baseline is
// the absolute alphabetic y in horizontal text and the central x in vertical.
type GlyphRun struct {
	Rect
	Baseline                       float64
	Text                           string
	StartRune, EndRune, BlockIndex int
	VerticalForm                   rune
	OverhangStart, OverhangEnd     bool
}

// DisplayText returns the string to paint. Text and the rune range always
// refer to the original cluster, including any attached combining marks.
func (g GlyphRun) DisplayText() string {
	if g.VerticalForm == 0 {
		return g.Text
	}
	_, n := utf8.DecodeRuneInString(g.Text)
	return string(g.VerticalForm) + g.Text[n:]
}

// VerticalCenter is the paint origin for an upright, centered glyph. Corner
// brackets have their ink in opposite halves of the em square. Trim the
// outside bearing when their logical cells have been compressed.
func (g GlyphRun) VerticalCenter() (x, y float64) {
	y = g.Y + g.Height/2
	trim := max(0, g.Width-g.Height)
	switch g.VerticalForm {
	case '﹁', '﹃':
		y -= .65 * trim
	case '﹂', '﹄':
		y += .4 * trim
	}
	return g.Baseline, y
}

// Line occupies a row or a vertical column in reading order.
type Line struct {
	Rect
	Baseline, FontSize                     float64
	StartRune, EndRune, BlockIndex, Column int
	Kind                                   model.IRBlockKind
	Runs                                   []GlyphRun
}

// Page is a screen, including both leaves of a spread or the full height
// of a scrolling chapter. Columns are the available text areas.
type Page struct {
	Index, ChapterIndex int
	StartRune, EndRune  int
	Width, Height       float64
	Mode                model.PageMode
	Columns             []Rect
	Lines               []Line
}

type glyph struct {
	text            string
	r, verticalForm rune
	start, end      int
	advance         float64
}

func joinsCluster(prev, r rune) bool {
	return unicode.IsMark(r) || prev == '\u200d' || r == '\u200d' || r >= 0x1f3fb && r <= 0x1f3ff
}

func cornerQuote(r rune) bool { return r == '「' || r == '」' || r == '『' || r == '』' }

func measure(text string, offset int, em float64, m Measurer, p model.ReaderPreferences) []glyph {
	out := make([]glyph, 0, utf8.RuneCountInString(text))
	for len(text) > 0 {
		r, n := utf8.DecodeRuneInString(text)
		end, prev := offset+1, r
		for n < len(text) {
			next, k := utf8.DecodeRuneInString(text[n:])
			if !joinsCluster(prev, next) {
				break
			}
			n, prev, end = n+k, next, end+1
		}
		g := glyph{text: text[:n], r: r, start: offset, end: end}
		if p.PageMode == model.PageModeVertical {
			g.verticalForm = verticalForms[r]
		}
		if g.verticalForm != 0 {
			g.advance = m.Advance(g.verticalForm, em)
		} else {
			g.advance = m.Advance(r, em)
		}
		// Shorten the actual cells so compressed stops and corner brackets
		// keep separate hit areas at their visible positions.
		if g.verticalForm != 0 && p.PunctuationCompress && cornerQuote(r) {
			g.advance *= .56
			if i := len(out) - 1; i >= 0 && strings.ContainsRune("：；，、。", out[i].r) {
				out[i].advance *= .76
			}
		}
		out = append(out, g)
		offset, text = end, text[n:]
	}
	return out
}

func tracking(a, b rune, p model.ReaderPreferences, em float64) float64 {
	if p.AutoCJKLatinSpace && (cjk(a) && latin(b) || latin(a) && cjk(b)) {
		return em / 6
	}
	// Never collapse long dashes or the dots in paired ellipses.
	if p.PunctuationCompress && a != '—' && b != '—' && a != '…' && b != '…' {
		if p.PageMode == model.PageModeVertical && (cornerQuote(a) || cornerQuote(b)) {
			return 0
		}
		if closing(a) && (closing(b) || opening(b)) || opening(a) && opening(b) {
			return -.42 * em
		}
	}
	return 0
}

func hang(r rune, start bool, p model.ReaderPreferences, em float64) float64 {
	if !p.OpticalMarginAlign {
		return 0
	}
	if p.PageMode == model.PageModeVertical && p.PunctuationCompress && cornerQuote(r) && start == opening(r) {
		return .1 * em
	}
	if start && opening(r) {
		// A narrow curly quote sits against the inner edge of its cell.
		// Compensate for its wider outer bearing on horizontal lines.
		if p.PageMode != model.PageModeVertical && (r == '“' || r == '‘') {
			return .62 * em
		}
		return .36 * em
	}
	if !start && closing(r) && r != '—' && r != '…' {
		return .36 * em
	}
	return 0
}

func flexible(a, b rune) bool {
	// Keep the Latin word and both of its micro-spaces at their set widths.
	return !noEnd(a) && !noStart(b) && !(latin(a) && (latin(b) || cjk(b)) || cjk(a) && latin(b)) &&
		(cjk(a) || cjk(b) || unicode.IsSpace(a) || closing(a) || opening(b))
}

// breakLine remembers legal breakpoints while scanning forward. Allow slight
// tightening to pull punctuation back onto the line. If a cluster is wider
// than the entire measure, keep it intact and guarantee forward progress.
func breakLine(gs []glyph, limit, em float64, p model.ReaderPreferences) int {
	width := -hang(gs[0].r, true, p, em)
	best, emergency, balanced, gaps := 0, 0, 0, 0
	for i, g := range gs {
		if i > 0 {
			a := gs[i-1].r
			width += tracking(a, g.r, p, em)
			if flexible(a, g.r) {
				gaps++
			}
		}
		width += g.advance
		fit := width-hang(g.r, false, p, em) <= limit+1e-6
		if !fit && closing(g.r) {
			fit = width-hang(g.r, false, p, em) <= limit+.035*em*float64(gaps)
		}
		if !fit && (best > 0 || emergency > 0) {
			break
		}
		if i == len(gs)-1 {
			return len(gs)
		}
		if noEnd(g.r) || unicode.IsSpace(g.r) {
			continue
		}
		// A wrap consumes ordinary spaces. Check the first visible rune
		// beyond them before recording a legal break.
		next := i + 1
		for next < len(gs) && unicode.IsSpace(gs[next].r) {
			next++
		}
		if next == len(gs) {
			return len(gs)
		}
		if noStart(gs[next].r) {
			continue
		}
		emergency = i + 1
		if !(latin(g.r) && latin(gs[i+1].r)) {
			best = i + 1
			// Keep at least three cells on the final line when the previous
			// one can still justify without conspicuously loose tracking.
			if len(gs)-next >= 3 && cjk(gs[next].r) && width-hang(g.r, false, p, em)+.1*em*float64(gaps) >= limit {
				balanced = best
			}
		}
	}
	if balanced > 0 && len(gs)-best < 3 {
		return balanced
	}
	if best > 0 {
		return best
	}
	return max(1, emergency)
}

// compose works on the inline axis first. Rotation into physical coordinates
// happens once, keeping breaks, hit boxes and the preview in agreement.
func compose(gs []glyph, p model.ReaderPreferences, em, limit, inline, cross float64, justify bool, block int) Line {
	first, last := gs[0], gs[len(gs)-1]
	left, right := hang(first.r, true, p, em), hang(last.r, false, p, em)
	width, gaps := 0.0, 0
	for i, g := range gs {
		width += g.advance
		if i > 0 {
			a := gs[i-1].r
			width += tracking(a, g.r, p, em)
			if flexible(a, g.r) {
				gaps++
			}
		}
	}
	extra := 0.0
	if gaps > 0 && (justify || width-left-right > limit) {
		extra = max(-.035*em, min(.14*em, (limit-width+left+right)/float64(gaps)))
	}
	vertical := p.PageMode == model.PageModeVertical
	step := em * p.LineHeight
	pos := inline - left
	extent := width + float64(gaps)*extra
	line := Line{Rect: Rect{pos, cross, extent, step}, Baseline: cross + step/2 + .36*em, FontSize: em,
		StartRune: first.start, EndRune: last.end, BlockIndex: block, Runs: make([]GlyphRun, len(gs))}
	if vertical {
		line.Rect = Rect{cross, pos, step, extent}
		line.Baseline = cross + step/2
	}
	for i, g := range gs {
		if i > 0 {
			a := gs[i-1].r
			pos += tracking(a, g.r, p, em)
			if flexible(a, g.r) {
				pos += extra
			}
		}
		box := Rect{pos, cross + (step-em)/2, g.advance, em}
		if vertical {
			box = Rect{cross + (step-em)/2, pos, em, g.advance}
		}
		line.Runs[i] = GlyphRun{Rect: box, Baseline: line.Baseline, Text: g.text, VerticalForm: g.verticalForm,
			StartRune: g.start, EndRune: g.end, BlockIndex: block,
			OverhangStart: i == 0 && left > 0, OverhangEnd: i == len(gs)-1 && right > 0}
		pos += g.advance
	}
	return line
}

func textAreas(p model.ReaderPreferences, w, h float64) []Rect {
	mx := min(max(0, p.MarginHorizontal), w*.25)
	my := min(max(0, p.MarginVertical), h*.25)
	area := Rect{mx, my, w - 2*mx, h - 2*my}
	if p.PageMode != model.PageModeDual {
		return []Rect{area}
	}
	gutter := min(3.6*p.FontSize, area.Width*.22)
	area.Width = (area.Width - gutter) / 2
	right := area
	right.X += area.Width + gutter
	return []Rect{area, right}
}

func blockStyle(b model.IRBlock, p model.ReaderPreferences) (size, inset, indent float64) {
	em := p.FontSize
	switch b.Kind {
	case model.IRBlockHeading:
		return em * max(1.1, 1.56-.14*float64(max(1, b.Level)-1)), 0, 0
	case model.IRBlockQuote, model.IRBlockVerse:
		return em * .95, em, 0
	case model.IRBlockFootnote:
		return em * .8, 0, 0
	case model.IRBlockCode:
		return em * .9, 0, 0
	default:
		return em, 0, max(0, p.ParagraphIndentEm) * em
	}
}

// LayoutChapter uses the same rune space as CreateLocator. A nil measurer
// selects deterministic metrics. Source line breaks remain hard boundaries.
func LayoutChapter(chapter *model.IRChapter, prefs model.ReaderPreferences, width, height float64, m Measurer) []Page {
	if chapter == nil || width <= 0 || height <= 0 {
		return nil
	}
	p := preferences(prefs)
	vertical, scroll := p.PageMode == model.PageModeVertical, p.PageMode == model.PageModeScroll
	areas := textAreas(p, width, height)
	inlineSize, crossSize := areas[0].Width, areas[0].Height
	if vertical {
		inlineSize, crossSize = crossSize, inlineSize
	}
	var pages []Page
	col, used := 0, 0.0
	newPage := func() {
		pages = append(pages, Page{Index: len(pages), ChapterIndex: chapter.Index, Width: width, Height: height, Mode: p.PageMode, Columns: areas})
	}
	newPage()
	offset := 0
	for bi, b := range chapter.Blocks {
		if bi > 0 {
			offset++ // ChapterText separator
			used += max(0, p.ParagraphSpacing)
		}
		em, inset, indent := blockStyle(b, p)
		inset = min(inset, inlineSize*.15)
		indent = min(indent, max(0, inlineSize-2*inset-2*em))
		step := em * p.LineHeight
		style := p
		metrics := m
		if metrics == nil {
			metrics = DefaultMeasurer{}
		}
		if b.Kind == model.IRBlockCode {
			style.PunctuationCompress, style.AutoCJKLatinSpace, style.OpticalMarginAlign = false, false, false
			if m == nil {
				metrics = codeMeasurer{}
			}
		}
		for text := range strings.SplitSeq(b.Text, "\n") {
			gs := measure(strings.TrimSuffix(text, "\r"), offset, em, metrics, style)
			offset += utf8.RuneCountInString(text) + 1
			if len(gs) == 0 {
				used += step
			}
			for len(gs) > 0 {
				required := step
				if b.Kind == model.IRBlockHeading && bi+1 < len(chapter.Blocks) {
					next, _, _ := blockStyle(chapter.Blocks[bi+1], p)
					required += max(0, p.ParagraphSpacing) + next*p.LineHeight
				}
				if !scroll && used > 0 && used+required > crossSize+1e-6 && len(pages[len(pages)-1].Lines) > 0 {
					used = 0
					col++
					if col == len(areas) {
						col = 0
						newPage()
					}
				}
				area := areas[col]
				inline, cross := area.X, area.Y+used
				if vertical {
					inline, cross = area.Y, area.X+area.Width-used-step
				}
				limit := inlineSize - 2*inset - indent
				n := breakLine(gs, limit, em, style)
				justify := n < len(gs) && b.Kind != model.IRBlockVerse && b.Kind != model.IRBlockCode
				line := compose(gs[:n], style, em, limit, inline+inset+indent, cross, justify, bi)
				line.Column, line.Kind = col, b.Kind
				page := &pages[len(pages)-1]
				if len(page.Lines) == 0 {
					page.StartRune = line.StartRune
				}
				page.EndRune = line.EndRune
				page.Lines = append(page.Lines, line)
				used += step
				indent = 0
				gs = gs[n:]
				for len(gs) > 0 && unicode.IsSpace(gs[0].r) && b.Kind != model.IRBlockCode {
					gs = gs[1:]
				}
			}
		}
		offset-- // no newline after the last split
	}
	if scroll {
		pages[0].Height = max(height, used+2*areas[0].Y)
		areas[0].Height = pages[0].Height - 2*areas[0].Y
	}
	return pages
}

func distance(v, start, length float64) float64 { return max(start-v, v-start-length, 0) }

// HitTest returns the nearest cluster's chapter offset, or -1 on an empty page.
func HitTest(page Page, x, y float64) int {
	vertical := page.Mode == model.PageModeVertical
	best, offset := math.Inf(1), -1
	var runs []GlyphRun
	for _, l := range page.Lines {
		area := l.Rect
		if l.Column >= 0 && l.Column < len(page.Columns) {
			area = page.Columns[l.Column]
		}
		dx, dy := distance(x, area.X, area.Width), distance(y, l.Y, l.Height)
		if vertical {
			dx, dy = distance(x, l.X, l.Width), distance(y, area.Y, area.Height)
		}
		d := dx*dx + dy*dy
		if d >= best {
			continue
		}
		best, runs = d, l.Runs
		if d == 0 {
			break
		}
	}
	// Measure to cell edges first. Compressed punctuation cells can overlap,
	// in which case their centers disambiguate the two marks.
	near, center := math.Inf(1), math.Inf(1)
	for _, g := range runs {
		v, start, size := x, g.X, g.Width
		if vertical {
			v, start, size = y, g.Y, g.Height
		}
		d, mid := distance(v, start, size), math.Abs(v-start-size/2)
		if d < near || d == near && mid < center {
			near, center, offset = d, mid, g.StartRune
		}
	}
	return offset
}
