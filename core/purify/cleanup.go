package purify

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"
)

func cjk(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Hangul, r)
}

func clean(s string, o Options) string {
	if o.StripInvisible {
		s = strings.Map(func(r rune) rune {
			if r != '\n' && r != '\r' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
				return -1
			}
			return r
		}, s)
	}
	if o.Whitespace || o.HealLineWraps {
		s = lines(s, o)
	}
	if o.NormalizeWidth {
		s = width.Fold.String(s)
	}
	if o.NormalizePunctuation {
		rs := []rune(s)
		for i, r := range rs {
			if (i > 0 && cjk(rs[i-1])) || (i+1 < len(rs) && cjk(rs[i+1])) {
				switch r {
				case ',':
					rs[i] = '，'
				case '.', '．':
					rs[i] = '。'
				case ':':
					rs[i] = '：'
				case ';':
					rs[i] = '；'
				case '!':
					rs[i] = '！'
				case '?':
					rs[i] = '？'
				case '(':
					rs[i] = '（'
				case ')':
					rs[i] = '）'
				}
			}
		}
		s = string(rs)
	}
	return s
}

var heading = regexp.MustCompile(`(?i)^(第[零〇一二三四五六七八九十两百千万0-9０-９]+[章节回部卷篇節]|chapter\s+\w+|序章|尾声|楔子)`)

var newlines = strings.NewReplacer("\r\n", "\n", "\r", "\n")

func lines(s string, o Options) string {
	var out strings.Builder
	var previous string
	pending := 0
	for raw := range strings.SplitSeq(newlines.Replace(s), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			pending++
			continue
		}
		first, _ := utf8.DecodeRuneInString(line)
		last, _ := utf8.DecodeLastRuneInString(previous)
		indent := strings.HasPrefix(raw, "　") || strings.HasPrefix(raw, "\t") || strings.HasPrefix(raw, "  ")
		join := o.HealLineWraps && previous != "" && pending == 0 && !indent &&
			!heading.MatchString(previous) && !heading.MatchString(line) &&
			!strings.ContainsRune("。！？.!?：:；;…」』”’）》】\"'", last) &&
			!strings.ContainsRune("“‘「『\"'—-•", first)
		if join {
			if !cjk(first) && !cjk(last) && !unicode.IsPunct(first) && last != '-' && last != '，' && last != '、' {
				out.WriteByte(' ')
			}
		} else {
			if o.Whitespace {
				if previous == "" {
					pending = 0
				} else {
					pending = min(pending, 1)
				}
			}
			if previous != "" {
				pending++
			}
			out.WriteString(strings.Repeat("\n", pending))
			if !o.Whitespace {
				out.WriteString(raw[:strings.Index(raw, line)])
			}
		}
		if o.Whitespace {
			out.WriteString(strings.Join(strings.Fields(line), " "))
		} else {
			out.WriteString(line)
		}
		previous, pending = line, 0
	}
	if !o.Whitespace && pending > 0 {
		if previous == "" {
			pending--
		}
		out.WriteString(strings.Repeat("\n", pending))
	}
	return out.String()
}
