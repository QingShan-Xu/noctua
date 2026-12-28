// Package format reads local books into semantic chapters and emits EPUB 3.
package format

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/internal/ebookmeta"
)

const (
	maxPart     = 64 << 20
	maxExpanded = 512 << 20
)

var ErrUnsupportedFormat = ebookmeta.ErrUnsupportedFormat

// Options augments the built-in chapter patterns. Charset overrides automatic
// text detection, useful for ambiguous short Big5 and GBK documents.
type Options struct {
	ChapterPatterns []string
	Charset         string
}

func ParseFile(name string) (*model.BookIR, error) { return ParseFileWithOptions(name, Options{}) }

func ParseFileWithOptions(name string, opt Options) (*model.BookIR, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	ir, err := ParseReaderWithOptions(f, st.Size(), filepath.Ext(name), filepath.Base(name), opt)
	if err != nil {
		return nil, err
	}
	if ir.SourceFormat == "MD" || ir.SourceFormat == "HTML" {
		if err = localImages(ir, filepath.Dir(name)); err != nil {
			return nil, err
		}
	}
	return ir, nil
}

// ParseReader accepts an extension with or without its leading dot. Name is a
// display name only. Relative HTML links never grant access to local files here.
func ParseReader(r io.ReaderAt, size int64, ext, name string) (*model.BookIR, error) {
	return ParseReaderWithOptions(r, size, ext, name, Options{})
}

func ParseReaderWithOptions(r io.ReaderAt, size int64, ext, name string, opt Options) (*model.BookIR, error) {
	if size <= 0 || r == nil {
		return nil, fmt.Errorf("%w: empty input", ebookmeta.ErrMalformed)
	}
	if ext == "" {
		ext = filepath.Ext(name)
	}
	ext = strings.ToUpper(strings.TrimPrefix(ext, "."))
	if ext == "HTM" || ext == "XHTML" {
		ext = "HTML"
	}
	if ext == "MARKDOWN" {
		ext = "MD"
	}
	name = filepath.Base(name)
	title := strings.TrimSuffix(name, filepath.Ext(name))
	if title == "" || title == "." {
		title = "Untitled"
	}
	ir := &model.BookIR{SourceFormat: ext, Resources: map[string]model.IRResource{}}
	input := io.NewSectionReader(r, 0, size)
	var err error
	switch ext {
	case "TXT", "HTML", "MD":
		var rd io.Reader
		if rd, err = decodeText(input, opt.Charset); err == nil {
			if ext == "TXT" {
				err = parseText(ir, rd, opt)
			} else {
				err = parseMarkup(ir, rd, ext == "MD")
			}
		}
	case "EPUB", "CBZ", "DOCX":
		var a *archive
		if a, err = openArchive(input, size); err == nil {
			switch ext {
			case "EPUB":
				err = parseEPUB(ir, a)
			case "CBZ":
				err = parseCBZ(ir, a)
			case "DOCX":
				err = parseDOCX(ir, a)
			}
		}
	case "FB2":
		err = parseFB2(ir, input)
	case "MOBI", "AZW3", "AZW", "PDF":
		if ext == "PDF" {
			err = parsePDF(ir, input)
		} else {
			err = parseMOBI(ir, input, size)
		}
		if err == nil {
			err = binaryMetadata(ir, r, size)
		}
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedFormat, ext)
	}
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", ext, err)
	}
	if len(ir.Chapters) == 0 && ext != "PDF" {
		return nil, fmt.Errorf("%w: no readable chapters", ebookmeta.ErrMalformed)
	}
	if ir.Title == "" {
		ir.Title = title
	}
	for i := range ir.Chapters {
		c := &ir.Chapters[i]
		c.Index = i
		if c.Title == "" {
			if len(ir.Chapters) == 1 {
				c.Title = ir.Title
			} else {
				c.Title = fmt.Sprintf("Chapter %d", i+1)
			}
		}
		if c.Href == "" {
			c.Href = fmt.Sprintf("chapter-%d", i+1)
		}
	}
	return ir, nil
}

func metadata(ir *model.BookIR, m *ebookmeta.Metadata) {
	if m.Title != "" {
		ir.Title = m.Title
	}
	if len(m.Authors) > 0 {
		ir.Authors = m.Authors
	}
	if len(m.Languages) > 0 {
		ir.Language = m.Languages[0]
	}
	if m.Publisher != "" {
		ir.Publisher = m.Publisher
	}
	if m.Description != "" {
		ir.Description = m.Description
	}
	if isbn := m.Identifier("isbn"); isbn != "" {
		ir.ISBN = isbn
	}
}

func (a *archive) read(name string) ([]byte, error) {
	f, ok := a.files[name]
	if !ok {
		return nil, fmt.Errorf("missing archive entry %q", name)
	}
	if f.UncompressedSize64 > maxPart || f.UncompressedSize64 > uint64(a.remaining) {
		return nil, errors.New("archive expansion limit exceeded")
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := limited(rc, min(maxPart, a.remaining))
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", name, err)
	}
	a.remaining -= len(data)
	return data, nil
}

type archive struct {
	files     map[string]*zip.File
	remaining int
}

func openArchive(r io.ReaderAt, size int64) (*archive, error) {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, err
	}
	a := &archive{map[string]*zip.File{}, maxExpanded}
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !fs.ValidPath(f.Name) || strings.Contains(f.Name, `\`) || a.files[f.Name] != nil {
			return nil, fmt.Errorf("invalid or duplicate ZIP member %q", f.Name)
		}
		a.files[f.Name] = f
	}
	return a, nil
}

func limited(r io.Reader, n int) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, int64(n)+1))
	if len(data) > n {
		return nil, errors.New("document exceeds size limit")
	}
	return data, err
}

// resolve interprets references within a container, never as OS paths.
func resolve(base, ref string) string {
	u, err := url.Parse(ref)
	if err != nil || u.IsAbs() || u.Host != "" || strings.HasPrefix(u.Path, "/") {
		return ""
	}
	if u.Path == "" {
		return base
	}
	p := path.Join(path.Dir(base), u.Path)
	if !fs.ValidPath(p) || strings.Contains(p, `\`) {
		return ""
	}
	return p
}

func localImages(ir *model.BookIR, dir string) error {
	var root *os.Root
	remaining := maxExpanded
	for _, c := range ir.Chapters {
		for _, b := range c.Blocks {
			if b.Kind != model.IRBlockImage || b.ImageRef == "" {
				continue
			}
			if _, ok := ir.Resources[b.ImageRef]; ok {
				continue
			}
			if !fs.ValidPath(b.ImageRef) {
				continue
			}
			if root == nil {
				var err error
				root, err = os.OpenRoot(dir)
				if err != nil {
					return err
				}
				defer root.Close()
			}
			f, err := root.Open(b.ImageRef)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			data, err := limited(f, min(remaining, maxPart))
			f.Close()
			if err != nil {
				return err
			}
			remaining -= len(data)
			if mt := imageType(b.ImageRef, data); mt != "" {
				ir.Resources[b.ImageRef] = model.IRResource{Path: b.ImageRef, MediaType: mt, Data: data}
			}
		}
	}
	return nil
}

func imageType(name string, data []byte) string {
	if strings.EqualFold(path.Ext(name), ".svg") && bytes.Contains(data, []byte("<svg")) {
		return "image/svg+xml"
	}
	return ebookmeta.SniffImage(data)
}

func addBlock(ir *model.BookIR, b model.IRBlock, split bool) {
	if split && b.Kind == model.IRBlockHeading {
		ir.Chapters = append(ir.Chapters, model.IRChapter{Title: b.Text, Level: b.Level})
	}
	if len(ir.Chapters) == 0 {
		ir.Chapters = append(ir.Chapters, model.IRChapter{})
	}
	c := &ir.Chapters[len(ir.Chapters)-1]
	c.Blocks = append(c.Blocks, b)
}
