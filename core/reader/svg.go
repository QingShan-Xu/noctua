package reader

import (
	"encoding/xml"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/purify"
)

func escaped(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func verticalPresentationForm(r rune) bool {
	return r >= '\ufe10' && r <= '\ufe1f' || r >= '\ufe30' && r <= '\ufe4f'
}

// Use the shared script dictionaries to count distinctive characters.
// Only the language hint changes. Common characters cast no vote.
func svgLanguage(page Page) string {
	if page.Mode == model.PageModeVertical {
		return "zh-Hant"
	}
	var text strings.Builder
	for _, line := range page.Lines {
		for _, g := range line.Runs {
			text.WriteString(g.Text)
		}
	}
	engine := purify.NewEngine(nil)
	source := []rune(text.String())
	changes := func(direction string) int {
		opts := purify.ApplyOptions{Options: purify.Options{Conversion: direction}}
		converted := []rune(engine.Apply(text.String(), opts).Text)
		n := 0
		for i, r := range source {
			if i < len(converted) && r != converted[i] {
				n++
			}
		}
		return n
	}
	if changes("t2s") > changes("s2t") {
		return "zh-Hant"
	}
	return "zh-Hans"
}

// RenderPageSVG emits positioned text without browser line breaking. Pass true
// for guides at the optical edges. Font family preferences are fallback lists.
func RenderPageSVG(page Page, surface Surface, prefs model.ReaderPreferences, guides ...bool) string {
	p := preferences(prefs)
	vertical := page.Mode == model.PageModeVertical
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" xml:lang="%s" width="%g" height="%g" viewBox="0 0 %g %g">`, svgLanguage(page), page.Width, page.Height, page.Width, page.Height)
	fmt.Fprintf(&b, `<rect width="100%%" height="100%%" fill="%s"/>`, escaped(surface.Background))
	if page.Mode == model.PageModeDual {
		columns := page.Columns
		if len(columns) == 0 {
			columns = textAreas(p, page.Width, page.Height)
		}
		fmt.Fprintf(&b, `<path d="M%g %gv%g" stroke="%s" stroke-width=".6"/>`, page.Width/2, columns[0].Y, columns[0].Height, escaped(surface.Hairline))
	}
	if len(guides) > 0 && guides[0] {
		for _, r := range page.Columns {
			fmt.Fprintf(&b, `<rect x="%g" y="%g" width="%g" height="%g" fill="none" stroke="%s" stroke-width=".6" stroke-dasharray="3 4"/>`,
				r.X, r.Y, r.Width, r.Height, escaped(surface.SecondaryInk))
		}
	}
	cjkFamily, latinFamily, monoFamily := escaped(p.FontFamilyCJK), escaped(p.FontFamilyLatin), escaped(p.FontFamilyMono)
	fmt.Fprintf(&b, `<g font-family="%s" fill="%s" text-rendering="geometricPrecision" xml:space="preserve">`, cjkFamily, escaped(surface.PrimaryInk))
	for _, line := range page.Lines {
		fmt.Fprintf(&b, `<g font-size="%g"`, line.FontSize)
		switch line.Kind {
		case model.IRBlockHeading:
			b.WriteString(` font-weight="600"`)
		case model.IRBlockFootnote, model.IRBlockQuote:
			fmt.Fprintf(&b, ` fill="%s"`, escaped(surface.SecondaryInk))
		}
		b.WriteString(">")
		for _, g := range line.Runs {
			x, y := g.X, g.Baseline
			display := g.DisplayText()
			r, _ := utf8.DecodeRuneInString(display)
			b.WriteString("<text")
			if vertical && verticalPresentationForm(r) {
				// Books may already contain vertical forms. Keep both those
				// and mapped marks outside mixed-orientation shaping.
				x, y = g.VerticalCenter()
				b.WriteString(` writing-mode="horizontal-tb" text-orientation="upright" text-anchor="middle" dominant-baseline="central"`)
			} else if vertical {
				x, y = g.Baseline, g.Y
				b.WriteString(` writing-mode="vertical-rl" text-orientation="mixed"`)
			} else if r == '“' || r == '‘' {
				// Some CJK fonts supply a half-width opening quote. Anchor
				// its inner edge to the following character in either case.
				x += g.Width
				b.WriteString(` text-anchor="end"`)
			}
			fmt.Fprintf(&b, ` x="%g" y="%g"`, x, y)
			if line.Kind == model.IRBlockCode && r < 128 {
				fmt.Fprintf(&b, ` font-family="%s"`, monoFamily)
			} else if latin(r) || r < 128 {
				fmt.Fprintf(&b, ` font-family="%s"`, latinFamily)
			}
			b.WriteString(">")
			xml.EscapeText(&b, []byte(display))
			b.WriteString("</text>")
		}
		b.WriteString("</g>")
	}
	b.WriteString("</g></svg>")
	return b.String()
}
