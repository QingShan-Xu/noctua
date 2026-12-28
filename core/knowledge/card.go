package knowledge

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/heartleo/zlib/core/model"
	"github.com/rivo/uniseg"
)

type QuoteCard struct {
	Quote, Title, Author string
	Surface              model.ReadingSurface
}

var surfaces = map[model.ReadingSurface][2]string{
	model.SurfacePurePaper:  {"#FDFDFB", "#1A1A1A"},
	model.SurfaceSoftIvory:  {"#F5F1E8", "#23201B"},
	model.SurfaceQuietSlate: {"#252629", "#CFCFD4"},
	model.SurfaceTrueNight:  {"#000000", "#C4C4C8"},
	model.SurfaceEInk:       {"#FFFFFF", "#000000"},
}

type cluster struct {
	text       string
	width      float64
	breakAfter bool
}

// Em estimates are conservative across the platform font fallback chain.
func em(g *uniseg.Graphemes) float64 {
	r, _ := utf8.DecodeRuneInString(g.Str())
	switch {
	case g.Width() > 1 || unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
		return 1
	case unicode.IsSpace(r):
		return .29
	case strings.ContainsRune(".,:;!ijl'’|", r):
		return .31
	case strings.ContainsRune("MWmw@%", r):
		return .91
	case unicode.IsUpper(r):
		return .74
	default:
		return .54
	}
}

// paragraph balances ragged lines using Unicode line-break opportunities.
// Prefer a phrase boundary and charge a high penalty for splitting a long word.
func paragraph(text string, limit float64) []string {
	gs := uniseg.NewGraphemes(text)
	var glyphs []cluster
	for gs.Next() {
		glyphs = append(glyphs, cluster{gs.Str(), em(gs), gs.LineBreak() != uniseg.LineDontBreak})
	}
	n := len(glyphs)
	cost := make([]float64, n+1)
	next := make([]int, n)
	for i := n - 1; i >= 0; i-- {
		cost[i] = math.Inf(1)
		width := 0.0
		for j := i; j < n; j++ {
			g := glyphs[j]
			width += g.width
			if width > limit && j > i {
				break
			}
			penalty := math.Pow(limit-width, 2)
			if j+1 < n {
				if !g.breakAfter {
					penalty += 10000
				}
				if strings.Contains("（「『《【〈“‘", g.text) || strings.Contains("，。！？、；：）』」》】〉”’…", glyphs[j+1].text) {
					penalty += 100000
				}
				if strings.Contains("，。！？、；：,.!?;:", g.text) {
					penalty -= 16
				}
			} else {
				penalty *= .6
			}
			score := cost[j+1] + penalty + limit
			if score < cost[i] {
				next[i], cost[i] = j+1, score
			}
		}
	}
	var lines []string
	for i := 0; i < n; i = next[i] {
		var line strings.Builder
		for _, g := range glyphs[i:next[i]] {
			line.WriteString(g.text)
		}
		lines = append(lines, strings.TrimSpace(line.String()))
	}
	return lines
}

func wrap(text string, size float64) []string {
	var lines []string
	for _, p := range strings.Split(text, "\n") {
		p = strings.Join(strings.Fields(p), " ")
		lines = append(lines, paragraph(p, 912/size)...)
	}
	return lines
}

const serif = "Baskerville, Georgia, 'Songti SC', 'Noto Serif CJK SC', 'Source Han Serif SC', serif"
const sans = "'Helvetica Neue', Arial, 'PingFang SC', 'Noto Sans CJK SC', sans-serif"

// RenderQuoteCard returns a self-contained portrait SVG. It uses system
// typography, with no external assets, CSS imports, or network fetches.
func RenderQuoteCard(c QuoteCard) ([]byte, error) {
	if c.Surface == "" {
		c.Surface = model.SurfacePurePaper
	}
	palette, ok := surfaces[c.Surface]
	if !ok {
		return nil, errors.New("unknown reading surface")
	}
	c.Quote = strings.TrimSpace(c.Quote)
	if c.Quote == "" || utf8.RuneCountInString(c.Quote) > 2000 || len(c.Title)+len(c.Author) > 4096 {
		return nil, errors.New("invalid quote card length")
	}
	cjk := strings.IndexFunc(c.Quote, func(r rune) bool {
		return unicode.In(r, unicode.Han, unicode.Hangul, unicode.Hiragana, unicode.Katakana)
	}) >= 0
	size, leading := 82.0, 1.32
	if cjk {
		size, leading = 66, 1.62
	}
	var lines []string
	for ; size >= 32; size -= 2 {
		lines = wrap(c.Quote, size)
		if float64(len(lines)-1)*size*leading+size <= 770 {
			break
		}
	}
	if size < 32 {
		return nil, errors.New("quote too long for a single card")
	}
	titles, authors := wrap(c.Title, 42), wrap(c.Author, 29)
	if len(titles)+len(authors) > 5 {
		return nil, errors.New("attribution too long for a single card")
	}
	var b bytes.Buffer
	esc := func(s string) string {
		var text bytes.Buffer
		xml.EscapeText(&text, []byte(s))
		return text.String()
	}
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="1500" viewBox="0 0 1200 1500" role="img">
<title>%s</title>
<rect width="1200" height="1500" fill="%s"/>
<g fill="%s" font-family="%s">
`, esc(c.Title), palette[0], palette[1], serif)
	label := func(x, y, pt float64, txt string) {
		fmt.Fprintf(&b, "<text x=\"%.1f\" y=\"%.1f\" font-size=\"%.1f\">%s</text>\n", x, y, pt, esc(txt))
	}
	// Center the quote optically within the space above the colophon.
	ruleY := 1320.5 - float64(len(titles))*60 - float64(len(authors))*48
	span := float64(len(lines)-1) * size * leading
	y := (ruleY-span)/2 + size*.85
	if !strings.HasPrefix(c.Quote, "“") && !strings.HasPrefix(c.Quote, "「") {
		label(133, y-size-10, 182, "“")
	}
	for _, line := range lines {
		label(142, y, size, line)
		y += size * leading
	}
	if len(titles)+len(authors) > 0 {
		fmt.Fprintf(&b, `<path d="M144 %.1fh76" stroke="%s" stroke-width="1" />`, ruleY, palette[1])
	}
	y = ruleY + 84
	for _, line := range titles {
		label(143, y, 42, line)
		y += 60
	}
	fmt.Fprintf(&b, `<g font-family="%s" opacity=".81" letter-spacing="1.1">`, sans)
	for _, line := range authors {
		label(144, y, 28, line)
		y += 48
	}
	fmt.Fprint(&b, `</g></g></svg>`)
	return b.Bytes(), nil
}
