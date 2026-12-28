package views

import (
	"bytes"
	"image/color"
	"image/png"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/design"
)

var (
	fill   = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	wide   = s.Width(s.Fill)
	grow   = s.Of(s.Grow(1), s.MinWidth(0))
	middle = s.Align(s.Center)
	icons  = map[string]string{
		"search":   "M17 17l4 4 M19 11a8 8 0 1 1-16 0a8 8 0 1 1 16 0",
		"sliders":  "M3 7h4m6 0h8M3 17h10m6 0h2M13 7a3 3 0 1 1-6 0a3 3 0 1 1 6 0M19 17a3 3 0 1 1-6 0a3 3 0 1 1 6 0",
		"close":    "M6 6l12 12M6 18L18 6",
		"right":    "M9 5l7 7-7 7",
		"left":     "M15 5l-7 7 7 7",
		"next":     "M3 12h17m-7-7 7 7-7 7",
		"plus":     "M12 4v16M4 12h16",
		"book":     "M12 6Q7 3 2 5v14q5-2 10 1 5-3 10-1V5q-5-2-10 1v14",
		"toc":      "M3 6h1m4 0h13M3 12h1m4 0h13M3 18h1m4 0h13",
		"audio":    "M3 16v-4a9 9 0 0 1 18 0v4M3 13h4v8H5a2 2 0 0 1-2-2zM21 13h-4v8h2a2 2 0 0 0 2-2z",
		"more":     "M4 12h1M11.5 12h1M19 12h1",
		"download": "M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4",
		"card":     "M3 4h18v16H3zM3 16l5-5 5 4 4-3 4 4M16 8h1",
		"check":    "M4 13l5 5L20 6",
		"globe":    "M22 12a10 10 0 1 1-20 0a10 10 0 1 1 20 0M2 12h20M12 2q-9 10 0 20M12 2q9 10 0 20",
		"library":  "M4 4v16M9 4v16M14 4l6 16",
		"note":     "M15 5l4 4M4 20l5-1 12-12-4-4L5 15z",
	}
)

func icon(name string, size float32, c s.Color) {
	svg := ui.MustParseSVG([]byte(`<svg width="24" height="24" viewBox="0 0 24 24"><path stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" fill="none" d="` + icons[name] + `"/></svg>`))
	ui.Icon(svg).Style(s.Size(size), s.TextColor(c))
}
func txt(label string, size float32, c s.Color) ui.Element {
	return ui.Text(label).Style(s.FontSize(size), s.TextColor(c), s.SingleLine(true))
}
func kicker(label string, c s.Color) {
	txt(label, 11, c).Style(s.FontWeight(s.Semibold), s.LetterSpacing(1.8))
}
func line(p design.Palette) {
	ui.Box().Style(wide, s.Height(1), s.Background(p.Line), s.NoShrink(true))
}
func gap(height float32) { ui.Box().Style(s.Height(height), s.NoShrink(true)) }
func action(label string, click func()) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(click).Style(s.NoShrink(true), s.Cursor(s.CursorPointer), s.Pressed(s.Opacity(.62)))
}
func (v *View) iconButton(label, name string, fn func()) {
	action(label, fn).Style(s.Size(36), s.Radius(18), s.Hover(s.Background(v.pal.Line.Alpha(.55)))).Tooltip(label).Children(func() { icon(name, 19, v.pal.Ink) })
}
func (v *View) chip(label string, on bool, fn func()) {
	p := v.pal
	fg, bg := p.Muted, s.Transparent
	if on {
		fg, bg = p.Ink, p.Line.Alpha(.62)
	}
	action(label, fn).Style(s.Height(35), s.PaddingX(14), s.Radius(20), s.Background(bg), s.Hover(s.Background(p.Line))).Children(func() { txt(label, 14, fg).Style(s.FontWeight(s.Medium)) })
}
func (v *View) button(label, name string, primary bool, fn func()) {
	p := v.pal
	fg, bg := p.Ink, p.Layer
	if primary {
		fg, bg = p.Base, p.Ink
	}
	action(label, fn).Style(s.Height(42), s.PaddingX(20), s.Radius(22), s.Gap(9), s.Background(bg), s.Hover(s.Opacity(.8))).Children(func() {
		if name != "" {
			icon(name, 17, fg)
		}
		txt(label, 14, fg).Style(s.FontWeight(s.Semibold))
	})
}

func (v *View) field(sig *ui.Signal[string], hint string, secure bool) *ui.TextInputElement {
	t := ui.TextInputBase(sig).Password(secure).Placeholder(hint)
	t.Style(s.Height(42), wide, s.Background(v.pal.Layer), s.Radius(11), s.Padding(9, 13), s.BorderWidth(1), s.BorderColor(v.pal.Line), s.FontSize(15), s.TextColor(v.pal.Ink), s.PlaceholderColor(v.pal.Muted), s.Focused(s.BorderColor(v.pal.Muted))).Label(hint)
	return t
}
func (v *View) glass(el ui.Element, radius float32) ui.Element {
	p := v.pal
	if p.Base == s.Hex("#FFFFFF") && p.Ink == s.Hex("#000000") {
		return el.Style(s.Background(p.Base), s.BorderWidth(1), s.BorderColor(p.Ink))
	}
	return el.Material(glass.Glass{Native: true, Tint: p.Base.Alpha(.58)}).Style(s.Radius(radius), s.BorderWidth(1), s.BorderColor(p.Ink.Alpha(.11)), s.Shadow(s.BoxShadow{Blur: 26, Y: 8, Color: s.RGBA(0, 0, 0, .11)}))
}
func (v *View) sheet(w float32, fn func()) {
	v.backdrop(v.Back)
	w = min(w, v.w)
	ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(0), s.Width(w), s.Background(v.pal.Base), s.Shadow(s.BoxShadow{X: -5, Blur: 36, Color: s.RGBA(0, 0, 0, .1)})).Children(func() {
		ui.ScrollView().Style(fill).Children(func() {
			ui.Column().Style(wide, s.Padding(min(36, w*.065)), s.Gap(19)).Children(fn)
		})
	})
}

func TabIcon(i int) []byte {
	path := icons[[]string{"book", "library", "note"}[i]]
	svg := ui.MustParseSVG([]byte(`<svg width="24" height="24" viewBox="0 0 24 24"><path stroke="currentColor" stroke-width="1.8" fill="none" d="` + path + `"/></svg>`))
	var b bytes.Buffer
	if png.Encode(&b, svg.Image(72, 72, color.Black)) != nil {
		return nil
	}
	return b.Bytes()
}
