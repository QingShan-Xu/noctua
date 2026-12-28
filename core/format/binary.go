package format

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/internal/ebookmeta"
	"golang.org/x/text/encoding/charmap"
)

// ebookmeta's MOBI and PDF handlers are file-only. Never interpret the
// caller's display name as a path when adapting an arbitrary ReaderAt.
func binaryMetadata(ir *model.BookIR, r io.ReaderAt, size int64) error {
	var name string
	if f, ok := r.(*os.File); ok {
		name = f.Name()
	} else {
		f, err := os.CreateTemp("", "noctua-*")
		if err != nil {
			return err
		}
		name = f.Name()
		defer os.Remove(name)
		_, err = io.CopyN(f, io.NewSectionReader(r, 0, size), size)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	m, _, err := ebookmeta.ReadFile(name)
	if err != nil {
		return err
	}
	metadata(ir, m)
	if m.Cover != "" {
		c, err := ebookmeta.CoverFile(name)
		if err != nil {
			return err
		}
		ir.CoverData = c.Data
		ir.CoverMediaType = c.MediaType
	}
	return nil
}

func parseMOBI(ir *model.BookIR, r io.ReaderAt, size int64) error {
	var header [78]byte
	if _, err := r.ReadAt(header[:], 0); err != nil {
		return err
	}
	be := binary.BigEndian
	n := int(be.Uint16(header[76:]))
	if n < 2 || string(header[60:68]) != "BOOKMOBI" {
		return ebookmeta.ErrMalformed
	}
	table := make([]byte, n*8)
	if _, err := r.ReadAt(table, 78); err != nil {
		return err
	}
	offsets := make([]int64, n+1)
	offsets[n] = size
	for i := n - 1; i >= 0; i-- {
		offsets[i] = int64(be.Uint32(table[i*8:]))
		if offsets[i] < int64(78+len(table)) || offsets[i] > offsets[i+1] {
			return ebookmeta.ErrMalformed
		}
	}
	record := func(i int) ([]byte, error) {
		return limited(io.NewSectionReader(r, offsets[i], offsets[i+1]-offsets[i]), maxPart)
	}
	h, err := record(0)
	if err != nil {
		return err
	}
	if len(h) < 132 || string(h[16:20]) != "MOBI" {
		return ebookmeta.ErrMalformed
	}
	if be.Uint16(h[12:]) != 0 {
		return ebookmeta.ErrEncrypted
	}
	compression := be.Uint16(h)
	if compression != 1 && compression != 2 {
		return fmt.Errorf("unsupported MOBI compression %d", compression)
	}
	count := int(be.Uint16(h[8:]))
	length := int64(be.Uint32(h[4:]))
	if count >= n || length > maxExpanded {
		return ebookmeta.ErrMalformed
	}
	flags := uint16(0)
	if len(h) >= 244 && be.Uint32(h[20:]) >= 228 {
		flags = be.Uint16(h[242:])
	}
	var text []byte
	for i := 1; i <= count; i++ {
		data, err := record(i)
		if err != nil {
			return err
		}
		// Extra data records end with a backwards variable-length size.
		for bits := flags >> 1; bits != 0; bits >>= 1 {
			if bits&1 == 0 {
				continue
			}
			skip := 0
			for _, b := range data[max(0, len(data)-4):] {
				if b&0x80 != 0 {
					skip = 0
				}
				skip = skip<<7 | int(b&127)
			}
			if skip == 0 || skip > len(data) {
				return ebookmeta.ErrMalformed
			}
			data = data[:len(data)-skip]
		}
		if flags&1 != 0 && len(data) > 0 {
			skip := 1 + int(data[len(data)-1]&3)
			if skip > len(data) {
				return ebookmeta.ErrMalformed
			}
			data = data[:len(data)-skip]
		}
		if compression == 2 {
			data, err = palmDOC(data)
			if err != nil {
				return err
			}
		}
		if len(text)+len(data) > maxExpanded {
			return errors.New("MOBI text too large")
		}
		text = append(text, data...)
	}
	if length > int64(len(text)) {
		return io.ErrUnexpectedEOF
	}
	if length != 0 {
		text = text[:length]
	}
	if be.Uint32(h[28:]) == 1252 {
		text, err = charmap.Windows1252.NewDecoder().Bytes(text)
		if err != nil {
			return err
		}
	}
	text = bytes.Trim(text, "\x00")
	if !bytes.Contains(text, []byte("<")) {
		return parseText(ir, bytes.NewReader(text), Options{})
	}
	return parseMarkup(ir, bytes.NewReader(text), false)
}

func palmDOC(src []byte) ([]byte, error) {
	var dst []byte
	for len(src) > 0 {
		if len(dst) > maxPart {
			return nil, errors.New("PalmDOC record too large")
		}
		b := src[0]
		src = src[1:]
		switch {
		case b == 0 || b >= 9 && b < 128:
			dst = append(dst, b)
		case b <= 8:
			if len(src) < int(b) {
				return nil, io.ErrUnexpectedEOF
			}
			dst = append(dst, src[:b]...)
			src = src[b:]
		case b >= 192:
			dst = append(dst, ' ', b^0x80)
		default:
			if len(src) == 0 {
				return nil, io.ErrUnexpectedEOF
			}
			pair := int(b&63)<<8 | int(src[0])
			src = src[1:]
			distance := pair >> 3
			if distance == 0 || distance > len(dst) {
				return nil, ebookmeta.ErrMalformed
			}
			for range (pair & 7) + 3 {
				dst = append(dst, dst[len(dst)-distance])
			}
		}
	}
	return dst, nil
}

var (
	pdfText   = regexp.MustCompile(`(?s)\bBT\b(.*?)\bET\b`)
	pdfShow   = regexp.MustCompile(`(?s)(\((?:\\.|[^\\()])*\)|<[0-9a-fA-F\s]+>|\[.*?\])\s*(?:Tj|TJ|'|")`)
	pdfString = regexp.MustCompile(`(?s)\((?:\\.|[^\\()])*\)|<[0-9a-fA-F\s]+>`)
	pdfEscape = regexp.MustCompile(`(?s)\\([0-7]{1,3}|\r?\n|.)`)
)

func pdfLiteral(token string) string {
	s := token[1 : len(token)-1]
	if token[0] == '<' {
		s = strings.Join(strings.Fields(s), "")
		if len(s)%2 == 1 {
			s += "0"
		}
		data, err := hex.DecodeString(s)
		if err != nil {
			return ""
		}
		s = string(data)
	} else {
		s = pdfEscape.ReplaceAllStringFunc(s, func(m string) string {
			if m[1] >= '0' && m[1] <= '7' {
				var v byte
				for _, digit := range m[1:] {
					v = v*8 + byte(digit-'0')
				}
				return string([]byte{v})
			}
			switch m[1] {
			case 'r', 'n':
				return "\n"
			case 't':
				return "\t"
			case '\r', '\n':
				return ""
			}
			return m[1:]
		})
	}
	if strings.HasPrefix(s, "\xfe\xff") {
		var u []uint16
		for i := 2; i+1 < len(s); i += 2 {
			u = append(u, uint16(s[i])<<8|uint16(s[i+1]))
		}
		return string(utf16.Decode(u))
	}
	if !utf8.ValidString(s) {
		s, _ = charmap.Windows1252.NewDecoder().String(s)
	}
	return strings.ReplaceAll(s, "\x00", "")
}

// Parse simple text-showing operators. Scans and font-specific glyph maps
// still need the original fixed-layout document.
func parsePDF(ir *model.BookIR, r io.Reader) error {
	ir.ComplexLayout = true
	data, err := io.ReadAll(io.LimitReader(r, maxPart))
	if err != nil {
		return err
	}
	if !bytes.Contains(data[:min(1024, len(data))], []byte("%PDF-")) {
		return ebookmeta.ErrMalformed
	}
	budget := maxPart
	for budget > 0 {
		start := bytes.Index(data, []byte("stream"))
		if start < 0 {
			break
		}
		dict := data[max(0, start-1024):start]
		if i := bytes.LastIndex(dict, []byte("endobj")); i >= 0 {
			dict = dict[i:]
		}
		data = data[start+6:]
		end := bytes.Index(data, []byte("endstream"))
		if end < 0 {
			break
		}
		stream := bytes.TrimLeft(data[:end], "\r\n")
		data = data[end+9:]
		if bytes.Contains(dict, []byte("/Image")) {
			continue
		}
		if bytes.Contains(dict, []byte("/FlateDecode")) {
			z, err := zlib.NewReader(bytes.NewReader(stream))
			if err != nil {
				continue
			}
			stream, err = limited(z, budget)
			z.Close()
			budget -= len(stream)
			if err != nil {
				break
			}
		}
		var blocks []model.IRBlock
		for _, obj := range pdfText.FindAllSubmatch(stream, -1) {
			for _, show := range pdfShow.FindAllSubmatch(obj[1], -1) {
				var b strings.Builder
				for _, part := range pdfString.FindAll(show[1], -1) {
					b.WriteString(pdfLiteral(string(part)))
				}
				if text := strings.TrimSpace(b.String()); text != "" {
					blocks = append(blocks, model.IRBlock{Kind: model.IRBlockParagraph, Text: text})
				}
			}
		}
		if len(blocks) > 0 {
			ir.Chapters = append(ir.Chapters, model.IRChapter{Blocks: blocks})
		}
	}
	return nil
}
