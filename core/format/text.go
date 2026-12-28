package format

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/heartleo/zlib/core/model"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	utf "golang.org/x/text/encoding/unicode"
)

var heading = regexp.MustCompile(`(?i)^(?:第\s*[〇零一二三四五六七八九十百千万亿壹贰叁肆伍陆柒捌玖拾佰仟两廿卅０-９0-9IVXLCDM]+\s*[卷章节節回篇部集幕]|[卷章節节回][一二三四五六七八九十百千零〇0-9０-９]+|番外|楔子|序(?:章|言|幕)?(?:$|[\s　:：·—-])|前言|引子|尾[声聲]|后记|終章|终章|(?:chapter|part)\s+(?:[0-9]+|[a-z]+)\b|(?:prologue|epilogue)\b)`)

func decodeText(r *io.SectionReader, charset string) (io.Reader, error) {
	in := bufio.NewReaderSize(r, 64<<10)
	sample, err := in.Peek(in.Size())
	if err != nil && err != io.EOF {
		return nil, err
	}
	var enc encoding.Encoding
	switch strings.ToLower(strings.ReplaceAll(charset, "-", "")) {
	case "utf8":
		enc = utf.UTF8BOM
	case "gbk", "gb18030", "gb2312":
		enc = simplifiedchinese.GB18030
	case "big5":
		enc = traditionalchinese.Big5
	case "utf16", "utf16le":
		enc = utf.UTF16(utf.LittleEndian, utf.UseBOM)
	case "utf16be":
		enc = utf.UTF16(utf.BigEndian, utf.UseBOM)
	case "":
		switch {
		case bytes.HasPrefix(sample, []byte{0xef, 0xbb, 0xbf}):
			in.Discard(3)
			return in, nil
		case bytes.HasPrefix(sample, []byte{0xff, 0xfe}), bytes.HasPrefix(sample, []byte{0xfe, 0xff}):
			enc = utf.UTF16(utf.LittleEndian, utf.ExpectBOM)
		case bytes.IndexByte(sample, 0) >= 0:
			var le, be int
			for i := 0; i+1 < len(sample); i += 2 {
				if sample[i] == 0 && sample[i+1] != 0 {
					be++
				}
				if sample[i+1] == 0 && sample[i] != 0 {
					le++
				}
			}
			if le == be {
				return nil, errors.New("binary text input")
			}
			endian := utf.LittleEndian
			if be > le {
				endian = utf.BigEndian
			}
			enc = utf.UTF16(endian, utf.IgnoreBOM)
		default:
			// ASCII alone cannot distinguish the legacy encodings. Probe
			// forward with ReadAt without consuming or retaining the preface.
			var probe []byte
			for offset := int64(len(sample)); err == nil; offset += int64(len(sample)) {
				if bytes.IndexFunc(sample, func(r rune) bool { return r >= utf8.RuneSelf }) >= 0 {
					break
				}
				if probe == nil {
					probe = make([]byte, in.Size())
				}
				var n int
				n, err = r.ReadAt(probe, offset)
				if err != nil && err != io.EOF {
					return nil, err
				}
				if n == 0 {
					return in, nil
				}
				sample = probe[:n]
			}
			// A sample boundary may fall in the middle of a multibyte character.
			check := sample
			if err == nil {
				i := len(check) - 1
				for i > 0 && !utf8.RuneStart(check[i]) {
					i--
				}
				if !utf8.FullRune(check[i:]) {
					check = check[:i]
				}
			}
			if utf8.Valid(check) {
				return in, nil
			}
			enc = simplifiedchinese.GB18030
			if chineseScore(traditionalchinese.Big5, sample) > chineseScore(enc, sample) {
				enc = traditionalchinese.Big5
			}
		}
	default:
		return nil, fmt.Errorf("unknown charset %q", charset)
	}
	return enc.NewDecoder().Reader(in), nil
}

// GBK is a subset of GB18030. Big5 and GBK have overlapping byte ranges;
// compare decoding errors, common words and chapter markers in the sample.
func chineseScore(enc encoding.Encoding, sample []byte) int {
	d, _ := enc.NewDecoder().Bytes(sample)
	score := 0
	for _, r := range string(d) {
		switch {
		case r == utf8.RuneError:
			score -= 20
		case r < 128:
		case strings.ContainsRune("第卷章节節回番外楔序尾聲声一二三四五六七八九十正文開始开结束結書书測試测试简簡體体繁中文你好世界的了是人我他她有在不這这來来故事讀读，。！？、", r):
			score += 5
		case unicode.Is(unicode.Han, r):
			score++
		default:
			score--
		}
	}
	return score
}

func splitLines(data []byte, eof bool) (int, []byte, error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		n := i + 1
		if data[i] == '\r' {
			if n == len(data) && !eof {
				return 0, nil, nil
			}
			if n < len(data) && data[n] == '\n' {
				n++
			}
		}
		return n, data[:i], nil
	}
	if eof && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func lines(r io.Reader) *bufio.Scanner {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), maxPart)
	sc.Split(splitLines)
	return sc
}

func parseText(ir *model.BookIR, r io.Reader, opt Options) error {
	var custom []*regexp.Regexp
	for _, p := range opt.ChapterPatterns {
		re, err := regexp.Compile(p)
		if err != nil {
			return fmt.Errorf("chapter pattern: %w", err)
		}
		custom = append(custom, re)
	}
	sc := lines(r)
	for sc.Scan() {
		s := strings.TrimSpace(sc.Text())
		if s == "" {
			continue
		}
		if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			return errors.New("invalid text encoding")
		}
		if strings.ContainsAny(s, "\t\u00a0") || strings.Contains(s, "  ") {
			s = strings.Join(strings.Fields(s), " ")
		}
		h := len(s) <= 320 && heading.MatchString(s)
		for _, re := range custom {
			if re.MatchString(s) {
				h = true
				break
			}
		}
		b := model.IRBlock{Kind: model.IRBlockParagraph, Text: s}
		if h {
			b.Kind = model.IRBlockHeading
			b.Level = 1
		}
		addBlock(ir, b, h)
	}
	return sc.Err()
}
