package reader

import (
	"unicode"
)

// SnapSelection expands partial words and keeps grapheme marks attached.
// A tap selects a CJK phrase between punctuation marks. An explicit drag
// retains finer CJK boundaries. Return values are half-open rune offsets.
func SnapSelection(text string, start, end int) (int, int) {
	rs := []rune(text)
	start, end = orderedRange(start, end, len(rs))
	tap := start == end
	if tap && start < len(rs) {
		end++
	}
	for start < end && unicode.IsSpace(rs[start]) {
		start++
	}
	for start < end && unicode.IsSpace(rs[end-1]) {
		end--
	}
	if start == end {
		return start, end
	}
	word := func(i int) bool {
		r := rs[i]
		return latin(r) || unicode.IsMark(r) || (r == '\'' || r == '’' || r == '-') &&
			i > 0 && i+1 < len(rs) && latin(rs[i-1]) && latin(rs[i+1])
	}
	together := func(i int) bool {
		return joinsCluster(rs[i-1], rs[i]) || word(i-1) && word(i) ||
			tap && cjk(rs[i-1]) && cjk(rs[i])
	}
	for start > 0 && together(start) {
		start--
	}
	for end < len(rs) && together(end) {
		end++
	}
	if tap && cjk(rs[start]) || closing(rs[end-1]) {
		for end < len(rs) && closing(rs[end]) {
			end++
		}
	}
	if opening(rs[start]) {
		for start > 0 && opening(rs[start-1]) {
			start--
		}
	}
	return start, end
}
