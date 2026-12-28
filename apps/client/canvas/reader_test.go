package canvas

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/reader"
)

func TestReflow(t *testing.T) {
	chapter := model.IRChapter{Blocks: []model.IRBlock{{Kind: model.IRBlockParagraph, Text: strings.Repeat("月出于东山之上，徘徊于斗牛之间。A book 书。", 160)}}}
	ir := &model.BookIR{Chapters: []model.IRChapter{chapter}}
	p := reader.Preset(model.PresetClassicSerif)
	r := New(ir, p, 990, 650)
	u := ui.NewTester(r.View, 990, 650)
	defer u.Close()
	r.Turn(1)
	saved := r.Locator()
	if saved.CharOffset == 0 {
		t.Fatal("did not advance")
	}
	p.PageMode = model.PageModeDual
	r.Resize(p, 990, 650)
	pg, _ := r.CurrentPage()
	if len(pg.Columns) != 2 || r.Locator().CharOffset != saved.CharOffset {
		t.Fatal("lost point after dual reflow")
	}
	p = reader.Preset(model.PresetVertical)
	r.Resize(p, 990, 650)
	pg, _ = r.CurrentPage()
	if pg.Lines[0].X <= pg.Lines[1].X || !strings.Contains(r.SVG(), "vertical-rl") {
		t.Fatal("vertical order")
	}
	g := pg.Lines[0].Runs[0]
	point := ui.Point{X: float32(g.X + 4), Y: float32(g.Y + 4)}
	u.ClickCount(point, 2)
	if r.Selection.Start == r.Selection.End {
		t.Fatal("double click lost selection")
	}
	r.Clear()
	p = reader.Preset(model.PresetModernSans)
	p.PageMode = model.PageModeScroll
	r.Resize(p, 990, 650)
	pg, _ = r.CurrentPage()
	if r.End() >= pg.EndRune || r.End() <= saved.CharOffset {
		t.Fatal("scroll spoiler bound includes unseen content")
	}
	y := r.Scroll
	u.Scroll(ui.Point{X: 400, Y: 300}, 0, 90)
	if r.Scroll <= y || r.Locator().CharOffset <= saved.CharOffset {
		t.Fatal("scroll did not advance visible position")
	}
}

func TestTurnAndInk(t *testing.T) {
	chapter := model.IRChapter{Blocks: []model.IRBlock{{Kind: model.IRBlockParagraph, Text: strings.Repeat("北冥有鱼，其名为鲲。", 200)}}}
	p := reader.Preset(model.PresetClassicSerif)
	r := New(&model.BookIR{Chapters: []model.IRChapter{chapter}}, p, 760, 550)
	changed := ui.NewSignal(0)
	r.Moved = func() { changed.Set(changed.Peek() + 1) }
	u := ui.NewTester(func() { ui.Dynamic(func() { changed.Get(); r.View() }) }, 760, 550)
	defer u.Close()
	pg, _ := r.CurrentPage()
	a := pg.Lines[0].Runs[0]
	x, y := int(a.X+1), int(a.Y)
	plain := u.Image().RGBAAt(x, y)
	note, err := r.Annotate("book", 0, 4, "amber", "")
	if err != nil {
		t.Fatal(err)
	}
	r.SetNotes([]model.Annotation{note})
	r.Moved()
	u.Frame()
	if got := u.Image().RGBAAt(x, y); got.B >= plain.B {
		t.Fatalf("missing multiply ink %v -> %v", plain, got)
	}
	r.Turn(1)
	u.Frame()
	u.Advance(time.Second / 60)
	if r.old == nil || r.motion.Position <= 0 || r.motion.Position >= 1 {
		t.Fatal("no intermediate frame")
	}
	u.Advance(time.Second)
	if r.old != nil {
		t.Fatal("old page texture retained")
	}
}

func TestWebDocument(t *testing.T) {
	ir := &model.BookIR{ComplexLayout: true, Chapters: []model.IRChapter{{RawCSS: "</style><script>bad()</script>", Blocks: []model.IRBlock{{Text: "<img src=x>"}, {Kind: model.IRBlockImage, ImageRef: "art"}}}}, Resources: map[string]model.IRResource{"style": {MediaType: "text/css", Data: []byte("p{display:grid}")}, "art": {MediaType: "image/png", Data: []byte("test")}}}
	p := reader.Preset(model.PresetModernSans)
	p.Surface = model.SurfaceTrueNight
	doc := New(ir, p, 900, 700).WebDocument()
	if strings.Contains(doc, "<script>") || strings.Contains(doc, "<img src=x>") {
		t.Fatal("book markup escaped sandbox")
	}
	for _, s := range []string{"default-src 'none'", "display:grid", "data:image/png;base64,", "#000000", "&lt;img"} {
		if !strings.Contains(doc, s) {
			t.Errorf("missing %s", s)
		}
	}
}
