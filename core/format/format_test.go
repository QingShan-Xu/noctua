package format

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/internal/ebookmeta"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	utf "golang.org/x/text/encoding/unicode"
)

func check(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func parse(t testing.TB, ext string, data []byte) *model.BookIR {
	t.Helper()
	ir, err := ParseReader(bytes.NewReader(data), int64(len(data)), ext, "fixture."+ext)
	check(t, err)
	return ir
}
func packed(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, s := range files {
		f, err := w.Create(name)
		check(t, err)
		_, err = io.WriteString(f, s)
		check(t, err)
	}
	check(t, w.Close())
	return buf.Bytes()
}
func picture(t *testing.T) []byte {
	var buf bytes.Buffer
	check(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	return buf.Bytes()
}
func kinds(t *testing.T, ch model.IRChapter, want ...model.IRBlockKind) {
	t.Helper()
	var got []model.IRBlockKind
	for _, b := range ch.Blocks {
		got = append(got, b.Kind)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("blocks %+v, want %v", ch.Blocks, want)
	}
}

func TestTXTCharsets(t *testing.T) {
	for _, tc := range []struct {
		name  string
		enc   encoding.Encoding
		extra string
	}{
		{"UTF8", encoding.Nop, "你好"}, {"BOM", utf.UTF8BOM, "你好"},
		{"GBK", simplifiedchinese.GBK, "简体测试"}, {"GB18030", simplifiedchinese.GB18030, "𠀀"},
		{"Big5", traditionalchinese.Big5, "繁體測試"}, {"UTF16LE", utf.UTF16(utf.LittleEndian, utf.UseBOM), "你好"},
		{"UTF16BE", utf.UTF16(utf.BigEndian, utf.IgnoreBOM), "你好"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := tc.enc.NewEncoder().Bytes([]byte("　第一章 初始\r\n  正文\t  " + tc.extra + "\n\n第二回\r世界\r尾聲\n結束"))
			check(t, err)
			ir := parse(t, "TXT", data)
			if len(ir.Chapters) != 3 || ir.Chapters[0].Blocks[1].Text != "正文 "+tc.extra || ir.Chapters[2].Title != "尾聲" {
				t.Fatalf("%+v", ir.Chapters)
			}
		})
	}
}
func TestTXTPatternsAndLongLines(t *testing.T) {
	text := "序\n楔子\n第一卷\n第二节\n番外一\n尾声\nPrologue\nPart IV\nChapter 10: Day\nEpilogue\n@Split\n" + strings.Repeat("字", 100000)
	ir, err := ParseReaderWithOptions(strings.NewReader(text), int64(len(text)), ".txt", "novel", Options{ChapterPatterns: []string{"^@Split$"}})
	check(t, err)
	if len(ir.Chapters) != 11 || len(ir.Chapters[10].Blocks[1].Text) != 300000 {
		t.Fatalf("chapter count %d", len(ir.Chapters))
	}
	if _, err := ParseReaderWithOptions(strings.NewReader("abc"), 3, "txt", "", Options{ChapterPatterns: []string{"["}}); err == nil {
		t.Fatal("accepted invalid pattern")
	}
}

func BenchmarkTXT10MB(b *testing.B) {
	const size = 10 << 20
	var buf bytes.Buffer
	for i := 1; i <= 1024; i++ {
		fmt.Fprintf(&buf, "第%d章 夜航\n", i)
		line := "远方的灯火在水面上静静摇曳。"
		for buf.Len()+len(line)*6+1 < i*10240 {
			buf.WriteString(strings.Repeat(line, 6))
			buf.WriteByte('\n')
		}
		buf.WriteString(strings.Repeat("x", i*10240-buf.Len()-1))
		buf.WriteByte('\n')
	}
	b.SetBytes(size)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ir, err := ParseReader(bytes.NewReader(buf.Bytes()), size, "txt", "fixture")
		if err != nil || len(ir.Chapters) != 1024 {
			b.Fatalf("bad index: %v", err)
		}
	}
}

func TestEPUBRoundTrip(t *testing.T) {
	data := picture(t)
	ir := &model.BookIR{Title: "One < Two & Three", Authors: []string{"Test & Test"}, Publisher: "Example", Language: "zh", ISBN: "9780306406157",
		CoverData: data, CoverMediaType: "image/png", Resources: map[string]model.IRResource{"img": {Path: "img", MediaType: "image/png", Data: data}},
		Chapters: []model.IRChapter{{Title: "Opening & 序", Blocks: []model.IRBlock{
			{Kind: model.IRBlockHeading, Text: "Opening", Level: 2},
			{Kind: model.IRBlockParagraph, Text: "鱼 & 水 <tag>"},
			{Kind: model.IRBlockQuote, Text: "Quote"},
			{Kind: model.IRBlockCode, Text: "  x < y\n   z & 1"},
			{Kind: model.IRBlockVerse, Text: "one\ntwo"},
			{Kind: model.IRBlockDivider},
			{Kind: model.IRBlockFootnote, Text: "note"},
			{Kind: model.IRBlockImage, ImageRef: "img", Alt: "a \"quote\""},
		}}, {Title: "Last", Blocks: []model.IRBlock{{Kind: model.IRBlockParagraph, Text: "fin"}}}}}
	dst := filepath.Join(t.TempDir(), "test.epub")
	check(t, WriteEPUB(ir, dst))
	z, err := zip.OpenReader(dst)
	check(t, err)
	defer z.Close()
	if z.File[0].Name != "mimetype" || z.File[0].Method != zip.Store || len(z.File[0].Extra) != 0 {
		t.Fatal("invalid first entry")
	}
	for _, f := range z.File {
		r, err := f.Open()
		check(t, err)
		d, err := io.ReadAll(r)
		check(t, err)
		check(t, r.Close())
		if f.Name == "mimetype" && string(d) != "application/epub+zip" {
			t.Fatal("invalid mimetype")
		}
		if !strings.HasPrefix(f.Name, "OEBPS/images/") && f.Name != "mimetype" {
			check(t, xml.Unmarshal(d, new(any)))
		}
	}
	got, err := ParseFile(dst)
	check(t, err)
	if got.Title != ir.Title || got.ISBN != ir.ISBN || !slices.Equal(got.Authors, ir.Authors) || len(got.Chapters) != 2 || !bytes.Equal(got.CoverData, data) || got.Chapters[0].Title != ir.Chapters[0].Title {
		t.Fatalf("%+v", got)
	}
	c := got.Chapters[0]
	kinds(t, c, "heading", "paragraph", "quote", "code", "verse", "divider", "footnote", "image")
	for i, b := range c.Blocks {
		if b.Text != ir.Chapters[0].Blocks[i].Text {
			t.Errorf("block %d: %q", i, b.Text)
		}
	}
	if !bytes.Equal(got.Resources[c.Blocks[7].ImageRef].Data, data) {
		t.Fatal("lost embedded image")
	}
	ir.Resources = nil
	if WriteEPUB(ir, dst) == nil {
		t.Fatal("expected missing image failure")
	}
	_, err = ParseFile(dst)
	check(t, err)
}

func TestEPUB2Navigation(t *testing.T) {
	ir := parse(t, "epub", packed(t, map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="OPS/book.opf"/></rootfiles></container>`,
		"OPS/book.opf":           `<package xmlns="http://www.idpf.org/2007/opf" version="2.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Test</dc:title><meta name="cover" content="img"/></metadata><manifest><item id="ch" media-type="application/xhtml+xml" href="text/a%20b.xhtml"/><item id="toc" href="toc.ncx" media-type="application/x-dtbncx+xml"/><item id="img" href="art.png" media-type="image/png"/><item id="css" href="book.css" media-type="text/css"/></manifest><spine toc="toc"><itemref idref="ch"/></spine></package>`,
		"OPS/toc.ncx":            `<ncx><navMap><navPoint><navLabel><text>Start</text></navLabel><content src="text/a%20b.xhtml#a"/><navPoint><navLabel><text>End</text></navLabel><content src="text/a%20b.xhtml#b"/></navPoint></navPoint></navMap></ncx>`,
		"OPS/text/a b.xhtml":     `<body><div id="a"><p>First</p><img src="../art.png"/></div><p id="b">Second</p></body>`,
		"OPS/art.png":            string(picture(t)), "OPS/book.css": "p {position:absolute;width:600px;height:900px}",
	}))
	if !ir.ComplexLayout || len(ir.CoverData) == 0 || len(ir.Chapters) != 2 || ir.Chapters[1].Title != "End" || ir.Chapters[1].Level != 2 || ir.Chapters[0].Blocks[1].ImageRef != "OPS/art.png" {
		t.Fatalf("%+v", ir)
	}
}

func TestMarkdownHTML(t *testing.T) {
	md := parse(t, "md", []byte("# First\nText **with** [link](https://docs.example/)\n\n> Quote\n\n~~~go\nx < y\n~~~\n## Second\n![alt](page.png)"))
	if len(md.Chapters) != 2 || md.Chapters[0].Blocks[1].Text != "Text with link" {
		t.Fatalf("%+v", md)
	}
	kinds(t, md.Chapters[0], "heading", "paragraph", "quote", "code")
	kinds(t, md.Chapters[1], "heading", "image")
	html := parse(t, "htm", []byte(`<html><title>Title</title><style>p{position:absolute;width:512px;height:768px}</style><body><h1>One</h1><p>mixed <em>text</em></p><script>ignored</script><hr><aside role="doc-footnote">note</aside><h2>Two</h2><p class="verse">a<br>b</p></body></html>`))
	if html.Title != "Title" || !html.ComplexLayout || len(html.Chapters) != 2 || html.Chapters[1].Blocks[1].Text != "a\nb" {
		t.Fatalf("%+v", html)
	}
	kinds(t, html.Chapters[0], "heading", "paragraph", "divider", "footnote")
	dir := t.TempDir()
	img := picture(t)
	check(t, os.WriteFile(filepath.Join(dir, "image.png"), img, 0600))
	file := filepath.Join(dir, "sample.md")
	check(t, os.WriteFile(file, []byte("# Test\n![image](image.png)"), 0600))
	got, err := ParseFile(file)
	check(t, err)
	if !bytes.Equal(got.Resources["image.png"].Data, img) {
		t.Fatal("missing local image")
	}
}

func TestCBZDOCXFB2(t *testing.T) {
	img := picture(t)
	comic := parse(t, "cbz", packed(t, map[string]string{"10.png": string(img), "2.png": string(img), "notes.txt": "ignore"}))
	if !comic.ComplexLayout || len(comic.Chapters) != 2 || comic.Chapters[0].Href != "2.png" || !bytes.Equal(comic.CoverData, img) {
		t.Fatalf("%+v", comic)
	}
	doc := parse(t, "docx", packed(t, map[string]string{
		"word/document.xml":            `<w:document xmlns:w="urn:word"><w:body><w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Header</w:t></w:r></w:p><w:p><w:r><w:t>Two </w:t></w:r><w:r><w:t>runs</w:t></w:r></w:p><w:p><a:blip r:embed="pic"/></w:p></w:body></w:document>`,
		"word/_rels/document.xml.rels": `<Relationships><Relationship Id="pic" Target="media/art.png"/></Relationships>`, "word/media/art.png": string(img),
		"docProps/core.xml": `<coreProperties><title>Doc</title><creator>Test</creator></coreProperties>`,
	}))
	if doc.Title != "Doc" || doc.Chapters[0].Title != "Header" || doc.Chapters[0].Blocks[1].Text != "Two runs" {
		t.Fatalf("%+v", doc)
	}
	kinds(t, doc.Chapters[0], "heading", "paragraph", "image")
	fb := parse(t, "fb2", []byte(`<FictionBook><description><title-info><book-title>Novel</book-title><author><nickname>Test</nickname></author><coverpage><image x:href="#cover"/></coverpage></title-info></description><body><section><title><p>Part 1</p></title><p>hello <emphasis>there</emphasis></p><poem><stanza><v>verse</v></stanza></poem></section></body><binary id="cover" content-type="image/png">`+base64.StdEncoding.EncodeToString(img)+`</binary></FictionBook>`))
	if fb.Title != "Novel" || fb.Chapters[0].Blocks[1].Text != "hello there" || !bytes.Equal(fb.CoverData, img) || !slices.Equal(fb.Authors, []string{"Test"}) {
		t.Fatalf("%+v", fb)
	}
	kinds(t, fb.Chapters[0], "heading", "paragraph", "verse")
}

func mobiFixture(compression uint16) []byte {
	be := binary.BigEndian
	h := make([]byte, 94)
	copy(h[60:], "BOOKMOBI")
	be.PutUint16(h[76:], 2)
	be.PutUint32(h[78:], 94)
	rec := make([]byte, 132)
	rec = append(rec, []byte("Fixture")...)
	be.PutUint32(h[86:], uint32(len(h)+len(rec)))
	body := []byte("<h1>Chapter 1</h1><p>Plain text</p>")
	be.PutUint16(rec, compression)
	be.PutUint32(rec[4:], uint32(len(body)))
	be.PutUint16(rec[8:], 1)
	copy(rec[16:], "MOBI")
	be.PutUint32(rec[20:], 116)
	be.PutUint32(rec[28:], 65001)
	be.PutUint32(rec[84:], 132)
	be.PutUint32(rec[88:], 7)
	if compression == 2 {
		body = bytes.ReplaceAll(body, []byte(" t"), []byte{0xf4})
	}
	return append(append(h, rec...), body...)
}

func TestMOBIAndAZW3(t *testing.T) {
	for ext, compression := range map[string]uint16{"mobi": 1, "azw3": 2} {
		ir := parse(t, ext, mobiFixture(compression))
		if ir.Title != "Fixture" || ir.Chapters[0].Blocks[1].Text != "Plain text" {
			t.Fatalf("%+v", ir)
		}
	}
	d, err := palmDOC([]byte{3, 'a', 'b', 'c', 0x80, 0x18})
	check(t, err)
	if string(d) != "abcabc" {
		t.Fatalf("back reference: %q", d)
	}
	data := mobiFixture(1)
	data[94+13] = 1
	if _, err := ParseReader(bytes.NewReader(data), int64(len(data)), "mobi", ""); !errors.Is(err, ebookmeta.ErrEncrypted) {
		t.Fatalf("unexpected error %v", err)
	}
}

func TestPDF(t *testing.T) {
	var stream bytes.Buffer
	z := zlib.NewWriter(&stream)
	_, err := io.WriteString(z, `BT (Hello \(text\)) Tj [(part) 10 <7321>] TJ ET`)
	check(t, err)
	check(t, z.Close())
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	var offsets []int
	for i, obj := range []string{
		"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Count 1/Kids[3 0 R]>>", "<</Type/Page/Parent 2 0 R/Contents 4 0 R>>",
		fmt.Sprintf("<</Length %d/Filter/FlateDecode>>\nstream\n%s\nendstream", stream.Len(), stream.String()), "<</Title (Paper)/Author (Test)>>",
	} {
		offsets = append(offsets, buf.Len())
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := buf.Len()
	buf.WriteString("xref\n0 6\n0000000000 65535 f\r\n")
	for _, off := range offsets {
		fmt.Fprintf(&buf, "%010d 00000 n\r\n", off)
	}
	fmt.Fprintf(&buf, "trailer\n<</Size 6/Root 1 0 R/Info 5 0 R>>\nstartxref\n%d\n%%%%EOF\n", xref)
	ir := parse(t, "pdf", buf.Bytes())
	if !ir.ComplexLayout || ir.Title != "Paper" || len(ir.Chapters) != 1 || ir.Chapters[0].Blocks[0].Text != "Hello (text)" || ir.Chapters[0].Blocks[1].Text != "parts!" {
		t.Fatalf("%+v", ir)
	}
}

func TestCorruptInputs(t *testing.T) {
	for ext, data := range map[string][]byte{
		"epub": packed(t, map[string]string{"META-INF/container.xml": "<container>"}), "cbz": packed(t, map[string]string{"../x.png": "bad"}),
		"docx": packed(t, map[string]string{"word/document.xml": "<bad>"}), "fb2": []byte("<FictionBook><body>"),
		"mobi": mobiFixture(17480), "azw3": []byte("bad"), "pdf": []byte("%PDF-1.4"), "txt": {0, 0, 0, 0}, "unknown": []byte("test"),
	} {
		if _, err := ParseReader(bytes.NewReader(data), int64(len(data)), ext, "fixture"); err == nil {
			t.Errorf("accepted corrupt %s", ext)
		}
	}
	for _, d := range [][]byte{{0x80}, {0x80, 0}, {4, 'x'}} {
		if _, err := palmDOC(d); err == nil {
			t.Error("accepted invalid PalmDOC")
		}
	}
	if err := WriteEPUB(nil, ""); err == nil {
		t.Fatal("accepted nil book")
	}
	t.Setenv("PATH", t.TempDir())
	if err := (ExternalConverter{}).Convert(context.Background(), "test.md", "test.epub"); !errors.Is(err, ErrConverterUnavailable) {
		t.Fatalf("unexpected converter error %v", err)
	}
}

func TestASCIIPrologueAndLateGBK(t *testing.T) {
	prefix := strings.Repeat("Introductory text.\n", 4000)
	suffix, err := simplifiedchinese.GBK.NewEncoder().String("第一章 起点\n你好世界")
	check(t, err)
	ir := parse(t, "txt", []byte(prefix+suffix))
	if len(ir.Chapters) != 2 || ir.Chapters[1].Title != "第一章 起点" {
		t.Fatal("missed encoding after long ASCII preface")
	}
}

func TestEPUBPreservesBlockOffsets(t *testing.T) {
	ir := &model.BookIR{Title: "Paper", Chapters: []model.IRChapter{{Title: "Intro", Blocks: []model.IRBlock{{Kind: model.IRBlockParagraph, Text: "First visible line"}}}}}
	dst := filepath.Join(t.TempDir(), "book.epub")
	check(t, WriteEPUB(ir, dst))
	got, err := ParseFile(dst)
	check(t, err)
	if !slices.Equal(got.Chapters[0].Blocks, ir.Chapters[0].Blocks) {
		t.Fatalf("extra content shifted offsets: %+v", got.Chapters)
	}
}

func TestEPUB3FixedLayoutAndNavigation(t *testing.T) {
	ir := parse(t, "epub", packed(t, map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="book.opf"/></rootfiles></container>`,
		"book.opf":               `<package xmlns="http://www.idpf.org/2007/opf" version="3.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Fixed</dc:title><meta property="rendition:layout">pre-paginated</meta></metadata><manifest><item id="page" media-type="application/xhtml+xml" href="page.xhtml"/><item id="toc" properties="nav" href="nav.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="page"/></spine></package>`,
		"nav.xhtml":              `<nav epub:type="landmarks"><a href="page.xhtml">Other</a></nav><nav epub:type="toc"><ol><li><a href="page.xhtml#start">Start</a></li><li><a href="page.xhtml#end">End</a></li></ol></nav>`,
		"page.xhtml":             `<h1 id="start">A</h1><p>chapter</p><h2 id="end">B</h2><p>finish</p>`,
	}))
	if !ir.ComplexLayout || len(ir.Chapters) != 2 || ir.Chapters[0].Title != "Start" || ir.Chapters[1].Title != "End" {
		t.Fatalf("%+v", ir)
	}
}

// The test binary doubles as a local converter to exercise argv and PATH
// resolution on machines without either optional program installed.
func TestMain(m *testing.M) {
	if os.Getenv("NOCTUA_FORMAT_TEST_CONVERTER") == "1" {
		name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
		args := os.Args[1:]
		switch name {
		case "ebook-convert":
			if len(args) != 2 {
				os.Exit(2)
			}
		case "pandoc":
			if len(args) != 3 || args[1] != "-o" {
				os.Exit(2)
			}
		default:
			os.Exit(2)
		}
		if err := os.WriteFile(args[len(args)-1], []byte(name+" "+args[0]), 0600); err != nil {
			os.Exit(3)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestExternalConverter(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	check(t, err)
	binary, err := os.ReadFile(exe)
	check(t, err)
	suffix := ""
	if strings.HasSuffix(exe, ".exe") {
		suffix = ".exe"
	}
	t.Setenv("PATH", dir)
	t.Setenv("NOCTUA_FORMAT_TEST_CONVERTER", "1")
	src := filepath.Join(dir, "test with spaces.md")
	dst := filepath.Join(dir, "output.epub")
	check(t, os.WriteFile(src, []byte("input"), 0600))
	for _, name := range []string{"pandoc", "ebook-convert"} {
		check(t, os.WriteFile(filepath.Join(dir, name+suffix), binary, 0700))
		check(t, (ExternalConverter{}).Convert(t.Context(), src, dst))
		data, err := os.ReadFile(dst)
		check(t, err)
		if string(data) != name+" "+src {
			t.Fatalf("wrong argument or priority: %s", name)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := (ExternalConverter{}).Convert(ctx, src, dst); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
