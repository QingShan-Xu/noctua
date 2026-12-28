// Package canvas draws core/reader's positioned glyphs directly into MyGo textures.
package canvas

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/design"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/reader"
)

type Range struct{ Start, End int }
type Reader struct {
	*reader.Session
	IR                *model.BookIR
	Width, Height     float64
	Selection, Speech Range
	Anchor            ui.Point
	Scroll            float64
	Overlay           func()
	Moved             func()
	notes             []model.Annotation
	down              *ui.PointerEvent
	pressed           time.Time
	current, old      *ui.Canvas
	motion            reader.Spring
	direction         float32
	last              time.Time
}

func New(ir *model.BookIR, p model.ReaderPreferences, w, h float64) *Reader {
	r := &Reader{IR: ir, Overlay: func() {}, Moved: func() {}}
	r.Resize(p, w, h)
	return r
}

func (r *Reader) Resize(p model.ReaderPreferences, w, h float64) {
	w, h = max(w, 1), max(h, 1)
	if p.Surface == model.SurfaceEInk {
		p.PageTurn = model.PageTurnNone
	}
	p.MarginHorizontal = min(54, w*.072)
	p.MarginVertical = min(90, h*.115)
	if p.PageMode == model.PageModeSingle || p.PageMode == model.PageModeScroll {
		p.MarginHorizontal = max(p.MarginHorizontal, (w-p.FontSize*33)/2)
	}
	if p.PageMode == model.PageModeDual && w < 640 {
		p.PageMode = model.PageModeSingle
	}
	if r.Session != nil && r.Preferences() == p && r.Width == w && r.Height == h {
		return
	}
	r.Width, r.Height = w, h
	if r.Session == nil {
		r.Session = reader.NewSession(r.IR, p, w, h, nil)
	} else {
		r.Reflow(p, w, h)
	}
	r.align()
}

func (r *Reader) align() {
	r.current, r.old = nil, nil
	r.Scroll = 0
	pg, _ := r.CurrentPage()
	if pg.Mode == model.PageModeScroll {
		off := r.Locator().CharOffset
		for _, l := range pg.Lines {
			if l.EndRune > off {
				r.Scroll = min(max(0, l.Y-r.Preferences().MarginVertical), pg.Height-r.Height)
				break
			}
		}
	}
}
func (r *Reader) Jump(loc model.Locator) {
	r.Restore(loc)
	r.align()
	r.Selection = Range{}
	r.Moved()
}
func (r *Reader) SetNotes(notes []model.Annotation) { r.notes = notes; r.current = nil }
func (r *Reader) Emphasize(span Range)              { r.Speech = span; r.current = nil }
func (r *Reader) Clear()                            { r.Selection = Range{}; r.current = nil }

func (r *Reader) Turn(delta int) {
	if r.Preferences().PageMode == model.PageModeScroll && r.scrollBy(float64(delta)*r.Height*.83) {
		return
	}
	var ok bool
	if delta > 0 {
		ok = r.NextPage()
	} else {
		ok = r.PreviousPage()
	}
	if !ok {
		return
	}
	old := r.current
	r.align()
	r.Clear()
	if r.Preferences().PageTurn != model.PageTurnNone && r.Preferences().PageMode != model.PageModeScroll {
		r.old = old
		r.motion = design.Spring()
		r.direction = float32(delta)
		r.last = time.Time{}
		if r.Preferences().PageMode == model.PageModeVertical {
			r.direction = -r.direction
		}
	}
	if delta < 0 && r.Preferences().PageMode == model.PageModeScroll {
		pg, _ := r.CurrentPage()
		if r.scrollBy(pg.Height - r.Height) {
			return
		}
	}
	r.Moved()
}

func (r *Reader) scrollBy(d float64) bool {
	pg, _ := r.CurrentPage()
	next := max(0, min(pg.Height-r.Height, r.Scroll+d))
	if r.Scroll == next {
		return false
	}
	r.Scroll = next
	r.Seek(pg.ChapterIndex, reader.HitTest(pg, 0, next+r.Preferences().MarginVertical))
	r.Clear()
	r.Moved()
	return true
}

// End is the exclusive limit passed to the spoiler-free service, even on a
// scrolling chapter whose logical "page" can be taller than the window.
func (r *Reader) End() int {
	pg, _ := r.CurrentPage()
	if pg.Mode != model.PageModeScroll {
		return pg.EndRune
	}
	end := 0
	for _, line := range pg.Lines {
		if line.Y+line.Height > r.Scroll+r.Height {
			break
		}
		end = line.EndRune
	}
	return end
}

func (r *Reader) Selected() string {
	pg, _ := r.CurrentPage()
	text := []rune(reader.ChapterText(&r.IR.Chapters[pg.ChapterIndex]))
	return string(text[r.Selection.Start:r.Selection.End])
}

func (r *Reader) Pointer(e ui.PointerEvent) {
	switch e.Kind {
	case ui.PointerPress:
		r.down = &e
		r.pressed = time.Now()
	case ui.PointerCancel:
		r.down = nil
	case ui.PointerRelease:
		if r.down == nil {
			return
		}
		d := *r.down
		r.down = nil
		dx, dy := float64(e.X-d.X), float64(e.Y-d.Y)
		pg, _ := r.CurrentPage()
		long := time.Since(r.pressed) > 420*time.Millisecond
		if e.Pointer == ui.PointerTouch && !long {
			if pg.Mode == model.PageModeScroll && math.Abs(dy) > 10 {
				r.scrollBy(-dy)
				return
			}
			if math.Abs(dx) > 44 {
				dir := 1
				if dx > 0 {
					dir = -1
				}
				if pg.Mode == model.PageModeVertical {
					dir = -dir
				}
				r.Turn(dir)
				return
			}
		}
		if long || e.Clicks >= 2 || d.Clicks >= 2 || math.Hypot(dx, dy) > 4 {
			start := reader.HitTest(pg, float64(d.X), float64(d.Y)+r.Scroll)
			end := reader.HitTest(pg, float64(e.X), float64(e.Y)+r.Scroll)
			if start < 0 || end < 0 {
				return
			}
			if start > end {
				start, end = end, start
			}
			if start != end {
				end++
			}
			start, end = reader.SnapSelection(reader.ChapterText(&r.IR.Chapters[pg.ChapterIndex]), start, end)
			r.Selection = Range{start, end}
			r.Anchor = ui.Point{X: (e.X + d.X) / 2, Y: min(e.Y, d.Y)}
			r.current = nil
			if r.HUDVisible() {
				r.ToggleHUD()
			}
		} else if r.Selection.End > 0 {
			r.Clear()
		} else if float64(e.X) < r.Width*.2 || float64(e.X) > r.Width*.8 {
			delta := 1
			if float64(e.X) < r.Width/2 {
				delta = -1
			}
			if pg.Mode == model.PageModeVertical {
				delta = -delta
			}
			r.Turn(delta)
			return
		} else {
			r.ToggleHUD()
		}
		r.Overlay()
	}
}

func (r *Reader) View() {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Label("正文").OnPointer(r.Pointer).
		OnScroll(func(ev ui.ScrollEvent) bool {
			if r.Preferences().PageMode != model.PageModeScroll {
				return false
			}
			return r.scrollBy(float64(ev.DY))
		}).Draw(r.draw)
}

// Keep a single high-resolution texture while reading and only a second
// during a turn. Missed frames advance the oscillator by elapsed time.
func (r *Reader) draw(p *ui.Painter, box ui.Rect) {
	scale := p.Scale()
	w, h := int(math.Round(float64(scale*box.W))), int(math.Round(float64(scale*box.H)))
	if r.current != nil {
		if cw, ch := r.current.Size(); cw != w || ch != h {
			r.current = nil
			r.old = nil
		}
	}
	if r.current == nil {
		r.current = ui.NewCanvas(w, h)
		r.current.Draw(p, func(cp *ui.Painter) { r.paint(cp, scale) })
	}
	if r.old != nil && !p.ReduceMotion() {
		now := p.Now()
		if !r.last.IsZero() {
			r.motion.Step(now.Sub(r.last).Seconds())
		}
		r.last = now
		if !r.motion.Settled() {
			p.AnimationFrameRate(design.TurnFPS)
			p.AnimationFrame()
			t := float32(r.motion.Position)
			prev := box
			prev.X -= r.direction * box.W * t
			box.X += r.direction * box.W * (1 - t)
			p.Image(r.old.Bitmap(), prev, ui.FillBox)
			p.Shadow(box, 0, 0, 0, 24, 0, s.RGBA(0, 0, 0, .1))
		} else {
			r.old = nil
		}
	} else {
		r.old = nil
	}
	p.Image(r.current.Bitmap(), box, ui.FillBox)
}

func multiply(a, b s.Color) s.Color {
	channel := func(x, y uint8) uint8 { return uint8((int(x)*int(y) + 127) / 255) }
	return s.RGB(channel(a.R, b.R), channel(a.G, b.G), channel(a.B, b.B))
}

func (r *Reader) paint(p *ui.Painter, z float32) {
	prefs := r.Preferences()
	page, _ := r.CurrentPage()
	paper := reader.SurfaceFor(prefs.Surface)
	pal := design.Paper(prefs.Surface)
	px := func(x float64) float32 { return float32(x) * z }
	p.Fill(ui.Rect{W: px(r.Width), H: px(r.Height)}, pal.Base, 0)
	if page.Mode == model.PageModeDual {
		x, y := px(page.Width/2), px(prefs.MarginVertical)
		p.Line(x, y, x, px(r.Height)-y, max(1, .55*z), pal.Line)
	}
	type mark struct {
		Range
		color s.Color
	}
	var marks []mark
	for _, n := range r.notes {
		if n.Locator.ChapterIndex != page.ChapterIndex || n.EndLocator == nil {
			continue
		}
		if c, ok := paper.Multiply[n.StyleColor]; ok {
			marks = append(marks, mark{Range{n.Locator.CharOffset, n.EndLocator.CharOffset}, s.Hex(c)})
		}
	}
	if r.Speech.End > 0 {
		marks = append(marks, mark{r.Speech, s.Hex(paper.Multiply["sage"])})
	}
	if r.Selection.End > 0 {
		marks = append(marks, mark{r.Selection, s.Hex(paper.Multiply["sky"])})
	}
	cjk, latin, mono := design.Font(prefs.FontFamilyCJK), design.Font(prefs.FontFamilyLatin), design.Font(prefs.FontFamilyMono)
	for _, line := range page.Lines {
		if line.Y+line.Height < r.Scroll || line.Y >= r.Height+r.Scroll {
			continue
		}
		sz := px(line.FontSize)
		weight := s.Regular
		color := pal.Ink
		if line.Kind == model.IRBlockHeading {
			weight = s.Semibold
		}
		if line.Kind == model.IRBlockFootnote || line.Kind == model.IRBlockQuote {
			color = pal.Muted
		}
		for _, g := range line.Runs {
			x, y := px(g.X), px(g.Y-r.Scroll)
			ink := color
			for _, m := range marks {
				if g.EndRune <= m.Start || g.StartRune >= m.End {
					continue
				}
				bg := multiply(pal.Base, m.color)
				if pal.Dark {
					bg = pal.Base.Mix(m.color, .18)
					ink = multiply(pal.Ink, m.color)
				}
				region := ui.Rect{X: x, Y: y - z, W: px(g.Width) + 1, H: px(g.Height) + 2*z}
				if paper.ID == model.SurfaceEInk {
					region.Y += region.H
					region.H = z
				}
				p.Fill(region, bg, 0)
			}
			label := g.DisplayText()
			family := cjk
			if len(label) > 0 && label[0] < 128 {
				family = latin
				if line.Kind == model.IRBlockCode {
					family = mono
				}
			}
			l := p.ShapeText(label, s.Of(s.Font(family), s.FontSize(sz), s.FontWeight(weight), s.SingleLine(true)), sz*4)
			if page.Mode == model.PageModeVertical {
				cx, cy := g.VerticalCenter()
				x = px(cx) - l.Width/2
				y = px(cy-r.Scroll) - l.Height/2
			} else {
				y += (px(g.Height) - l.Height) / 2
				if label == "“" || label == "‘" {
					x += px(g.Width) - l.Width
				}
			}
			p.Text(l, x, y, ink)
		}
	}
}

// SVG uses the same optical layout, with an independent target page size.
func (r *Reader) SVG() string {
	p := r.Preferences()
	current, _ := r.CurrentPage()
	pages := reader.LayoutChapter(&r.IR.Chapters[current.ChapterIndex], p, r.Width, r.Height, nil)
	return reader.RenderPageSVG(pages[current.Index], reader.SurfaceFor(p.Surface), p)
}
