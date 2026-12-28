package reader

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/heartleo/zlib/core/model"
)

// ChapterText joins blocks with a single line feed. Headings count only when
// represented by blocks. No layout whitespace enters the coordinate space.
func ChapterText(chapter *model.IRChapter) string {
	var b strings.Builder
	for i, block := range chapter.Blocks {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(block.Text)
	}
	return b.String()
}

func chapterLength(c *model.IRChapter) int {
	n := max(0, len(c.Blocks)-1)
	for _, b := range c.Blocks {
		n += utf8.RuneCountInString(b.Text)
	}
	return n
}

func orderedRange(start, end, n int) (int, int) {
	return min(n, max(0, min(start, end))), min(n, max(0, max(start, end)))
}

func fraction(n, total int) float64 {
	if total <= 0 {
		return 0
	}
	return min(1, max(0, float64(n)/float64(total)))
}

// CreateLocator accepts a half-open selection or a collapsed caret. The
// synthetic CFI names the spine item, block, and block-local rune offset.
func CreateLocator(chapter *model.IRChapter, startRune, endRune, totalCharsBefore, totalChars int) model.Locator {
	if chapter == nil {
		return model.Locator{}
	}
	text := []rune(ChapterText(chapter))
	start, end := orderedRange(startRune, endRune, len(text))
	loc := model.Locator{
		ChapterIndex: chapter.Index, ChapterHref: chapter.Href, CharOffset: start,
		Progression: fraction(start, len(text)), TotalProgression: fraction(totalCharsBefore+start, totalChars),
		Quote: &model.QuoteAnchor{
			Prefix: string(text[max(0, start-16):start]),
			Exact:  string(text[start:end]),
			Suffix: string(text[end:min(len(text), end+16)]),
		},
	}
	offset := start
	for i, b := range chapter.Blocks {
		n := utf8.RuneCountInString(b.Text)
		if offset <= n {
			loc.EPUBCFI = fmt.Sprintf("/6/%d!/4/%d/1:%d", 2*(chapter.Index+1), 2*(i+1), offset)
			break
		}
		offset -= n + 1
	}
	return loc
}

func parseCFI(s string) (spine, block, offset int, ok bool) {
	if strings.HasPrefix(s, "epubcfi(") && strings.HasSuffix(s, ")") {
		s = s[8 : len(s)-1]
	}
	n, err := fmt.Sscanf(s, "/6/%d!/4/%d/1:%d", &spine, &block, &offset)
	if err != nil || n != 3 || spine < 2 || block < 2 || spine%2 != 0 || block%2 != 0 || offset < 0 ||
		fmt.Sprintf("/6/%d!/4/%d/1:%d", spine, block, offset) != s {
		return 0, 0, 0, false
	}
	return spine/2 - 1, block/2 - 1, offset, true
}

func blockOffset(c *model.IRChapter, block, offset int) int {
	if block >= len(c.Blocks) || offset > utf8.RuneCountInString(c.Blocks[block].Text) {
		return -1
	}
	for _, b := range c.Blocks[:block] {
		offset += utf8.RuneCountInString(b.Text) + 1
	}
	return offset
}

func verified(text []rune, at int, q *model.QuoteAnchor) bool {
	if at < 0 || at > len(text) {
		return false
	}
	if q == nil {
		return true
	}
	start := at - utf8.RuneCountInString(q.Prefix)
	end := at + utf8.RuneCountInString(q.Exact) + utf8.RuneCountInString(q.Suffix)
	return start >= 0 && end <= len(text) && string(text[start:end]) == q.Prefix+q.Exact+q.Suffix
}

// ResolveLocator returns a chapter slice index and rune offset. Only a
// verified structural match gets confidence 1. A stale CFI must not override
// a surviving quote after edits or a change in spine order.
func ResolveLocator(chapters []model.IRChapter, loc model.Locator) (chapterIdx int, charOffset int, confidence float64) {
	if len(chapters) == 0 {
		return -1, 0, 0
	}
	spine, block, at, hasCFI := parseCFI(loc.EPUBCFI)
	want := loc.ChapterIndex
	if hasCFI {
		want = spine
	}
	idx, href := -1, -1
	for i, c := range chapters {
		if loc.ChapterHref != "" && loc.ChapterHref == c.Href && href < 0 {
			href = i
		}
		if c.Index == want && idx < 0 {
			idx = i
		}
		if idx >= 0 && (href >= 0 || loc.ChapterHref == "") {
			break
		}
	}
	if idx < 0 {
		idx = min(len(chapters)-1, max(0, want))
	}
	if hasCFI && (chapters[idx].Index == spine || idx == spine) {
		pos := blockOffset(&chapters[idx], block, at)
		if verified([]rune(ChapterText(&chapters[idx])), pos, loc.Quote) {
			return idx, pos, 1
		}
	}
	if href >= 0 {
		idx = href
	}
	text := []rune(ChapterText(&chapters[idx]))
	if (href >= 0 || loc.ChapterHref == "" && !hasCFI && (chapters[idx].Index == want || idx == want)) &&
		(loc.CharOffset != 0 || loc.Progression == 0) && verified(text, loc.CharOffset, loc.Quote) {
		return idx, loc.CharOffset, 1
	}
	if q := loc.Quote; q != nil && (q.Exact != "" || q.Prefix != "" || q.Suffix != "") {
		if i, pos, score := findQuote(chapters, idx, loc); score > 0 {
			return i, pos, score
		}
	}
	progress := loc.Progression
	if math.IsNaN(progress) {
		progress = 0
	}
	return idx, int(math.Round(float64(len(text)) * min(1, max(0, progress)))), .25
}

// folded retains a reverse map so removed whitespace and punctuation never
// turn a match in normalized text into an offset in the wrong coordinate space.
type folded struct {
	text []rune
	raw  []int
}

func fold(text []rune, keepPunct bool) folded {
	f := folded{make([]rune, 0, len(text)), make([]int, 0, len(text)+1)}
	for i, r := range text {
		if r >= 0xff01 && r <= 0xff5e {
			r -= 0xfee0
		}
		if !unicode.IsSpace(r) && (keepPunct || !unicode.IsPunct(r)) && !unicode.Is(unicode.Cf, r) {
			f.text = append(f.text, unicode.ToLower(r))
			f.raw = append(f.raw, i)
		}
	}
	f.raw = append(f.raw, len(text))
	return f
}

// contextScore compares from both edges outwards. Edits far from a quote
// should not cost as much as losing its immediate neighbors.
func contextScore(text []rune, start, end int, before, after []rune) float64 {
	possible := len(before) + len(after)
	if possible == 0 {
		return .5
	}
	count := 0
	for i := 1; i <= len(before) && start >= i && before[len(before)-i] == text[start-i]; i++ {
		count++
	}
	for i := 0; i < len(after) && end+i < len(text) && after[i] == text[end+i]; i++ {
		count++
	}
	return float64(count) / float64(possible)
}

func findQuote(chapters []model.IRChapter, preferred int, loc model.Locator) (idx, offset int, score float64) {
	q := loc.Quote
	original := []rune(q.Exact)
	exact := fold(original, false)
	keepPunct := len(original) > 0 && len(exact.text) == 0
	if keepPunct {
		exact = fold(original, true)
	}
	before, after := fold([]rune(q.Prefix), keepPunct).text, fold([]rune(q.Suffix), keepPunct).text
	needle := exact.text
	// A caret has no selected characters. Its right context starts at the
	// caret. At chapter end use the left context and return the far edge.
	useEnd := false
	leading := original[:exact.raw[0]]
	if len(needle) == 0 {
		if len(after) > 0 {
			needle, after = after, nil
			suffix := []rune(q.Suffix)
			leading = suffix[:fold(suffix, keepPunct).raw[0]]
		} else {
			needle, before = before, nil
			useEnd = true
		}
	}
	if len(needle) == 0 {
		return
	}
	for step := range len(chapters) {
		i := (preferred + step) % len(chapters)
		source := []rune(ChapterText(&chapters[i]))
		f := fold(source, keepPunct)
		consider := func(start, end, edits int) {
			context := contextScore(f.text, start, end, before, after)
			similarity := 1 - float64(edits)/float64(min(128, len(needle)))
			value := .68*similarity + .24*context
			if i == preferred {
				value += .04
				value += .02 * (1 - math.Abs(fraction(f.raw[start], f.raw[len(f.text)])-loc.Progression))
			}
			if value > score {
				idx, offset, score = i, f.raw[start], value
				// Restore leading marks only if purification retained them.
				if offset >= len(leading) && slices.Equal(source[offset-len(leading):offset], leading) {
					offset -= len(leading)
				}
				if useEnd {
					offset = f.raw[end]
				}
			}
		}
		found := false
		for j := 0; j+len(needle) <= len(f.text); j++ {
			if slices.Equal(f.text[j:j+len(needle)], needle) {
				found = true
				consider(j, j+len(needle), 0)
			}
		}
		if !found && len(needle) >= 4 && score < .9 {
			// Bound the edit-distance row for long selections. The far
			// edge must also survive near the predicted end of the quote.
			if len(needle) <= 128 {
				approximate(f.text, needle, consider)
			} else {
				approximate(f.text, needle[:64], func(start, end, edits int) {
					predicted := end + len(needle) - 64
					for j := predicted - 16; j <= min(predicted+16, len(f.text)); j++ {
						if slices.Equal(f.text[j-16:j], needle[len(needle)-16:]) {
							consider(start, j, edits+1)
						}
					}
				})
			}
		}
		if score >= .96 {
			break
		}
	}
	return
}

// approximate computes substring edit distance with one rolling row. Carrying
// the origin along with the cost handles insertions and deletions inside a quote.
func approximate(text, needle []rune, visit func(int, int, int)) {
	type cell struct{ cost, start int }
	row := make([]cell, len(needle)+1)
	for i := range row {
		row[i].cost = i
	}
	for i, r := range text {
		prev := row[0]
		row[0] = cell{0, i + 1}
		for j, n := range needle {
			best := prev
			if r != n {
				best.cost++
			}
			prev = row[j+1]
			if prev.cost+1 < best.cost {
				best = cell{prev.cost + 1, prev.start}
			}
			if row[j].cost+1 < best.cost {
				best = cell{row[j].cost + 1, row[j].start}
			}
			row[j+1] = best
		}
		last := row[len(needle)]
		if last.cost <= len(needle)/4 {
			visit(last.start, i+1, last.cost)
		}
	}
}
