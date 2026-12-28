package design

import (
	"bytes"
	"image/png"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Jacket typesets the two original covers once, before importing the EPUBs.
// Embedding the actual PNG keeps the same edition on OPDS and other devices.
func Jacket(title, by, english string, river bool) ([]byte, error) {
	view := func() {
		ui.Box().Style(s.Width(400), s.Height(600)).Draw(func(p *ui.Painter, r ui.Rect) {
			top, base, ink := s.Hex("#103E78"), s.Hex("#081C45"), s.Hex("#F9FBF5")
			if river {
				top, base, ink = s.Hex("#F56945"), s.Hex("#B12F24"), s.Hex("#FFF6DC")
			}
			p.FillGradient(r, ui.LinearGradient{From: top, To: base, Angle: 170}, 0)
			// A high moon, with the river or sea drawn as contours in the foreground.
			if river {
				p.Fill(ui.Rect{X: 113, Y: 195, W: 356, H: 356}, s.Hex("#FFB575"), 180)
				path := new(ui.Path)
				for i := range 64 {
					d := float32(i) * 5.5
					path.MoveTo(-10, 270+d).CubeTo(145, 315+d, 153, 500+d*.57, 418, 367+d*.78)
				}
				p.StrokePath(path, 2.1, s.Hex("#84251E"))
			} else {
				p.Fill(ui.Rect{X: 244, Y: 199, W: 98, H: 98}, s.Hex("#FCE6AD"), 50)
				for k := range 3 {
					path := new(ui.Path)
					for i := range 50 {
						d := float32(i) / 50
						for j := -1; j < 103; j++ {
							x := float32(4 * j)
							t := float64(x) / 400
							y := float32(339+94*k) + d*126 + float32(60*math.Sin(4.8*t+float64(k)*2.7+float64(d)*1.14)+23*math.Cos(3.9*t+float64(d)*2.4))
							if j == -1 {
								path.MoveTo(x, y)
							} else {
								path.LineTo(x, y)
							}
						}
						if i%10 == 9 {
							p.StrokePath(path, 1.05, []s.Color{s.Hex("#9DDBE2"), s.Hex("#68B5EF"), s.Hex("#97E0D4")}[k].Alpha(.99-d*.6))
							path.Reset()
						}
					}
				}
			}
			label := func(x, y, sz, track float32, v, font string) {
				l := p.ShapeText(v, s.Of(s.Font(font), s.FontSize(sz), s.LetterSpacing(track), s.SingleLine(true)), 400)
				p.Text(l, x, y, ink)
			}
			label(40, 44, 65, 9, title, Serif)
			label(43, 134, 15, 2, english, Roman)
			label(44, 189, 20, 4, by, Serif)
			label(44, 549, 12, 3, "NOCTUA    /    CLASSICS", Roman)
		})
	}
	t := ui.NewTester(view, 400, 600)
	defer t.Close()
	t.SetScale(2)
	t.Frame()
	var buf bytes.Buffer
	err := png.Encode(&buf, t.Image())
	return buf.Bytes(), err
}
