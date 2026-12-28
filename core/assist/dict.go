package assist

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

type definition struct {
	offset int64
	length uint32
}

type StarDict struct {
	Name     string
	index    map[string][]definition
	sequence string
	data     io.ReaderAt
	file     *os.File
}

// OpenStarDict accepts a .ifo filename. Uncompressed dictionaries use
// random-access reads. Dictionary gzip streams are inflated once on open.
func OpenStarDict(ifo string) (*StarDict, error) {
	raw, err := os.ReadFile(ifo)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	if lines[0] != "StarDict's dict ifo file" {
		return nil, errors.New("invalid StarDict header")
	}
	meta := map[string]string{}
	for _, line := range lines[1:] {
		k, v, ok := strings.Cut(line, "=")
		if ok {
			meta[k] = v
		}
	}
	if meta["version"] != "2.4.2" && meta["version"] != "3.0.0" {
		return nil, errors.New("unsupported StarDict version")
	}
	base := strings.TrimSuffix(ifo, ".ifo")
	idx, err := os.ReadFile(base + ".idx")
	if err != nil {
		return nil, err
	}
	if n := meta["idxfilesize"]; n != "" && n != strconv.Itoa(len(idx)) {
		return nil, errors.New("StarDict index size mismatch")
	}
	width := 4
	switch meta["idxoffsetbits"] {
	case "", "32":
	case "64":
		width = 8
	default:
		return nil, errors.New("invalid StarDict offset width")
	}
	d := &StarDict{Name: meta["bookname"], index: make(map[string][]definition), sequence: meta["sametypesequence"]}
	count := 0
	var end uint64
	for len(idx) > 0 {
		i := bytes.IndexByte(idx, 0)
		if i <= 0 || !utf8.Valid(idx[:i]) || len(idx)-i-1 < width+4 {
			return nil, errors.New("invalid StarDict index record")
		}
		word := strings.ToLower(string(idx[:i]))
		idx = idx[i+1:]
		off := uint64(binary.BigEndian.Uint32(idx))
		if width == 8 {
			off = binary.BigEndian.Uint64(idx)
		}
		n := binary.BigEndian.Uint32(idx[width:])
		if off > 1<<63-1-uint64(n) || n > 32<<20 {
			return nil, errors.New("invalid StarDict entry bounds")
		}
		end = max(end, off+uint64(n))
		d.index[word] = append(d.index[word], definition{int64(off), n})
		idx = idx[width+4:]
		count++
	}
	if n := meta["wordcount"]; n != "" && n != strconv.Itoa(count) {
		return nil, errors.New("StarDict word count mismatch")
	}
	file, err := os.Open(base + ".dict")
	if errors.Is(err, fs.ErrNotExist) {
		compressed, err := os.Open(base + ".dict.dz")
		if err != nil {
			return nil, err
		}
		defer compressed.Close()
		z, err := gzip.NewReader(compressed)
		if err != nil {
			return nil, err
		}
		defer z.Close()
		if end > 512<<20 {
			return nil, errors.New("large StarDict dictionary requires uncompressed .dict")
		}
		data, err := io.ReadAll(io.LimitReader(z, int64(end)+1))
		if err != nil {
			return nil, err
		}
		if uint64(len(data)) != end {
			return nil, errors.New("StarDict gzip data size mismatch")
		}
		d.data = bytes.NewReader(data)
	} else {
		if err != nil {
			return nil, err
		}
		info, err := file.Stat()
		if err != nil || info.Size() < int64(end) {
			file.Close()
			return nil, errors.New("invalid StarDict data file")
		}
		d.file = file
		d.data = file
	}
	return d, nil
}

func (d *StarDict) Close() error {
	if d.file != nil {
		return d.file.Close()
	}
	return nil
}

// Lookup returns all text fields of matching headwords, skipping binary media.
func (d *StarDict) Lookup(word string) (string, error) {
	records := d.index[strings.ToLower(strings.TrimSpace(word))]
	if len(records) == 0 {
		return "", fs.ErrNotExist
	}
	var texts []string
	for _, rec := range records {
		data := make([]byte, rec.length)
		if _, err := d.data.ReadAt(data, rec.offset); err != nil {
			return "", err
		}
		fields, err := decodeFields(data, d.sequence)
		if err != nil {
			return "", err
		}
		texts = append(texts, fields...)
	}
	return strings.Join(texts, "\n"), nil
}

func decodeFields(data []byte, seq string) ([]string, error) {
	var out []string
	fixed := seq != ""
	for len(data) > 0 {
		var kind byte
		if fixed {
			if len(seq) == 0 {
				return nil, errors.New("unexpected StarDict field")
			}
			kind, seq = seq[0], seq[1:]
		} else {
			kind, data = data[0], data[1:]
		}
		isText := kind >= 'a' && kind <= 'z'
		if !isText && (kind < 'A' || kind > 'Z') {
			return nil, errors.New("invalid StarDict field type")
		}
		var field []byte
		switch {
		case fixed && len(seq) == 0:
			field, data = data, nil
		case isText:
			i := bytes.IndexByte(data, 0)
			if i < 0 {
				return nil, io.ErrUnexpectedEOF
			}
			field, data = data[:i], data[i+1:]
		default:
			if len(data) < 4 {
				return nil, io.ErrUnexpectedEOF
			}
			n := binary.BigEndian.Uint32(data)
			data = data[4:]
			if uint64(n) > uint64(len(data)) {
				return nil, io.ErrUnexpectedEOF
			}
			data = data[n:]
		}
		if isText {
			out = append(out, strings.TrimRight(string(field), "\x00"))
		}
	}
	return out, nil
}
