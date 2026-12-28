package format

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"hash/crc32"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/internal/ebookmeta"
	"golang.org/x/text/language"
)

func ConvertToEPUB(srcPath, dstPath string) error {
	ir, err := ParseFile(srcPath)
	if err != nil {
		return err
	}
	return WriteEPUB(ir, dstPath)
}

// WriteEPUB publishes a complete archive atomically. Resource names are
// generated locally so input paths cannot escape the publication.
func WriteEPUB(ir *model.BookIR, dstPath string) error {
	if ir == nil || len(ir.Chapters) == 0 {
		return errors.New("no readable chapters to export")
	}
	f, err := os.CreateTemp(filepath.Dir(dstPath), ".epub-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	z := zip.NewWriter(f)
	err = writeBook(z, ir)
	err = errors.Join(err, z.Close(), f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), dstPath)
}

func escape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

const containerXML = `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
<rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`

func entry(z *zip.Writer, name string, data []byte) error {
	w, err := z.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func writeBook(z *zip.Writer, ir *model.BookIR) error {
	mime := []byte("application/epub+zip")
	w, err := z.CreateRaw(&zip.FileHeader{Name: "mimetype", CreatorVersion: 20, ReaderVersion: 10, Method: zip.Store, CRC32: crc32.ChecksumIEEE(mime), CompressedSize64: uint64(len(mime)), UncompressedSize64: uint64(len(mime))})
	if err != nil {
		return err
	}
	if _, err = w.Write(mime); err != nil {
		return err
	}
	if err = entry(z, "META-INF/container.xml", []byte(containerXML)); err != nil {
		return err
	}
	title := escape(ir.Title)
	if title == "" {
		title = "Untitled"
	}
	lang := "und"
	if tag, err := language.Parse(ir.Language); err == nil {
		lang = tag.String()
	}
	id := "urn:uuid:" + uuid.NewString()
	if ir.ISBN != "" {
		id = "urn:isbn:" + escape(ir.ISBN)
	}
	var opf, spine, nav, ncx strings.Builder
	fmt.Fprintf(&opf, `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid">
<metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
<dc:identifier id="uid">%s</dc:identifier><dc:title>%s</dc:title><dc:language>%s</dc:language>
<meta property="dcterms:modified">%s</meta>`, id, title, lang, time.Now().UTC().Format("2006-01-02T15:04:05Z"))
	for _, a := range ir.Authors {
		fmt.Fprintf(&opf, "<dc:creator>%s</dc:creator>", escape(a))
	}
	if ir.Publisher != "" {
		fmt.Fprintf(&opf, "<dc:publisher>%s</dc:publisher>", escape(ir.Publisher))
	}
	if ir.Description != "" {
		fmt.Fprintf(&opf, "<dc:description>%s</dc:description>", escape(ir.Description))
	}
	opf.WriteString(`</metadata><manifest><item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/><item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>`)
	spine.WriteString(`<spine toc="ncx">`)
	nav.WriteString(xhtml("Contents", lang) + `<nav epub:type="toc" id="toc"><h1>Contents</h1><ol>`)
	fmt.Fprintf(&ncx, `<?xml version="1.0" encoding="UTF-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1"><head>
<meta name="dtb:uid" content="%s"/><meta name="dtb:depth" content="1"/><meta name="dtb:totalPageCount" content="0"/><meta name="dtb:maxPageNumber" content="0"/></head>
<docTitle><text>%s</text></docTitle><navMap>`, id, title)
	images := map[string]string{}
	imageEntry := func(key, mt string, data []byte, cover bool) (string, error) {
		if sniffed := ebookmeta.SniffImage(data); sniffed != "" {
			mt = sniffed
		}
		ext := map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/gif": "gif", "image/webp": "webp", "image/svg+xml": "svg"}[mt]
		if ext == "" || len(data) == 0 {
			return "", fmt.Errorf("unsupported image %q", key)
		}
		href := "images/" + key + "." + ext
		prop := ""
		if cover {
			prop = ` properties="cover-image"`
		}
		fmt.Fprintf(&opf, `<item id="%s" href="%s" media-type="%s"%s/>`, key, href, mt, prop)
		return href, entry(z, "OEBPS/"+href, data)
	}
	var cover string
	if len(ir.CoverData) > 0 {
		cover, err = imageEntry("cover", ir.CoverMediaType, ir.CoverData, true)
		if err != nil {
			return err
		}
	}
	for i, ref := range slices.Sorted(maps.Keys(ir.Resources)) {
		res := ir.Resources[ref]
		if !strings.HasPrefix(res.MediaType, "image/") && ebookmeta.SniffImage(res.Data) == "" {
			continue
		}
		href := cover
		if href == "" || !bytes.Equal(res.Data, ir.CoverData) {
			href, err = imageEntry(fmt.Sprintf("img%d", i), res.MediaType, res.Data, false)
			if err != nil {
				return err
			}
		}
		images[ref] = href
		if res.Path != "" {
			images[res.Path] = href
		}
	}
	for i, c := range ir.Chapters {
		label := escape(c.Title)
		if label == "" {
			label = fmt.Sprintf("Chapter %d", i+1)
		}
		key := fmt.Sprintf("ch%d", i+1)
		name := key + ".xhtml"
		fmt.Fprintf(&opf, `<item id="%s" href="%s" media-type="application/xhtml+xml"/>`, key, name)
		fmt.Fprintf(&spine, `<itemref idref="%s"/>`, key)
		fmt.Fprintf(&nav, `<li><a href="%s">%s</a></li>`, name, label)
		fmt.Fprintf(&ncx, `<navPoint id="%s" playOrder="%d"><navLabel><text>%s</text></navLabel><content src="%s"/></navPoint>`, key, i+1, label, name)
		var page strings.Builder
		page.WriteString(xhtml(label, lang))
		if len(c.Blocks) == 0 {
			fmt.Fprintf(&page, "<h1>%s</h1>", label)
		}
		for _, b := range c.Blocks {
			text := escape(b.Text)
			switch b.Kind {
			case model.IRBlockHeading:
				n := max(1, min(6, b.Level))
				fmt.Fprintf(&page, "<h%d>%s</h%d>", n, text, n)
			case model.IRBlockParagraph:
				fmt.Fprintf(&page, "<p>%s</p>", text)
			case model.IRBlockCode:
				fmt.Fprintf(&page, "<pre><code>%s</code></pre>", text)
			case model.IRBlockVerse:
				fmt.Fprintf(&page, `<p class="verse">%s</p>`, strings.ReplaceAll(text, "&#xA;", "<br/>"))
			case model.IRBlockImage:
				src := images[b.ImageRef]
				if src == "" {
					return fmt.Errorf("chapter %d: missing image %q", i, b.ImageRef)
				}
				fmt.Fprintf(&page, `<figure><img src="%s" alt="%s"/></figure>`, src, escape(b.Alt))
			case model.IRBlockQuote:
				fmt.Fprintf(&page, "<blockquote><p>%s</p></blockquote>", text)
			case model.IRBlockFootnote:
				fmt.Fprintf(&page, `<aside epub:type="footnote"><p>%s</p></aside>`, text)
			case model.IRBlockDivider:
				page.WriteString("<hr/>")
			default:
				return fmt.Errorf("unknown block kind %q", b.Kind)
			}
			page.WriteByte('\n')
		}
		page.WriteString("</body></html>")
		if err := entry(z, "OEBPS/"+name, []byte(page.String())); err != nil {
			return err
		}
	}
	opf.WriteString("</manifest>" + spine.String() + "</spine></package>")
	nav.WriteString("</ol></nav></body></html>")
	ncx.WriteString("</navMap></ncx>")
	if err := entry(z, "OEBPS/content.opf", []byte(opf.String())); err != nil {
		return err
	}
	if err := entry(z, "OEBPS/nav.xhtml", []byte(nav.String())); err != nil {
		return err
	}
	return entry(z, "OEBPS/toc.ncx", []byte(ncx.String()))
}

func xhtml(title, lang string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" xml:lang="%s" lang="%s"><head><title>%s</title></head><body>`, lang, lang, title)
}

var ErrConverterUnavailable = errors.New("neither ebook-convert nor pandoc is available")

// ExternalConverter is opt-in. Its zero value discovers a local converter.
type ExternalConverter struct{}

func (ExternalConverter) Convert(ctx context.Context, src, dst string) error {
	src, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	dst, err = filepath.Abs(dst)
	if err != nil {
		return err
	}
	for _, tool := range []string{"ebook-convert", "pandoc"} {
		exe, err := exec.LookPath(tool)
		if err != nil {
			continue
		}
		args := []string{src, dst}
		if tool == "pandoc" {
			args = []string{src, "-o", dst}
		}
		if err := exec.CommandContext(ctx, exe, args...).Run(); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("%s: %w", tool, err)
		}
		return nil
	}
	return ErrConverterUnavailable
}
