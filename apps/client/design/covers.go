package design

import (
	"hash/fnv"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// CoverArt describes the visual grammar for a procedural editorial book cover
// or magazine spread when no photographic cover bitmap is loaded.
type CoverArt struct {
	Title    string
	Subtitle string
	Author   string
	Motif    string
	Base     s.Color
	Accent   s.Color
	Paper    s.Color
}

var fallbackMotifs = []string{"orbit", "strata", "botanical", "duality", "bauhaus", "lake", "lattice", "dunes", "marble", "compass"}

func pickMotif(title, motif string) string {
	if motif != "" {
		return motif
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(title))
	return fallbackMotifs[int(h.Sum32())%len(fallbackMotifs)]
}

// DrawCoverArtwork paints the illustration layer inside an already-clipped rect.
func DrawCoverArtwork(pa *ui.Painter, r ui.Rect, art CoverArt, spread bool) {
	motif := pickMotif(art.Title, art.Motif)
	base := art.Base
	acc := art.Accent
	paper := art.Paper
	if paper == (s.Color{}) {
		paper = s.Hex("#F7F5EF")
	}

	// Rich deep editorial foundation gradient
	pa.FillGradient(r, ui.LinearGradient{
		From:  base,
		To:    s.Hex("#0B0D13"),
		Angle: 155,
	}, 0)

	w, h := r.W, r.H
	ox, oy := r.X, r.Y
	minDim := min(w, h)

	switch motif {
	case "orbit": // Three-body celestial suns & intersecting orbital ellipses
		pa.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: .74, Y: .32}, Radius: max(w, h) * .62,
			Stops: []ui.GradientStop{{Color: acc.Alpha(.42), At: 0}, {Color: s.Transparent, At: 1}},
		}, 0)
		// Three luminous suns
		pa.Fill(ui.Rect{X: ox + w*.58, Y: oy + h*.18, W: minDim * .26, H: minDim * .26}, s.Hex("#FCE6AD").Alpha(.92), minDim*.13)
		pa.Fill(ui.Rect{X: ox + w*.72, Y: oy + h*.38, W: minDim * .13, H: minDim * .13}, acc.Alpha(.90), minDim*.07)
		pa.Fill(ui.Rect{X: ox + w*.45, Y: oy + h*.33, W: minDim * .08, H: minDim * .08}, s.Hex("#F97316").Alpha(.85), minDim*.04)
		for k := range 4 {
			d := float32(k) * h * .075
			p := new(ui.Path)
			p.MoveTo(ox-w*.08, oy+h*.64+d).CubeTo(
				ox+w*.28, oy+h*.22+d,
				ox+w*.72, oy+h*.82-d*.4,
				ox+w*1.08, oy+h*.34+d*.5,
			)
			pa.StrokePath(p, max(.9, minDim*.012), acc.Alpha(max(.14, .48-float32(k)*.08)))
		}

	case "strata": // Rising warm sun & archaeological topographic strata
		pa.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: .66, Y: .34}, Radius: max(w, h) * .58,
			Stops: []ui.GradientStop{{Color: acc.Alpha(.48), At: 0}, {Color: s.Transparent, At: 1}},
		}, 0)
		sun := minDim * .36
		pa.Fill(ui.Rect{X: ox + w*.54, Y: oy + h*.16, W: sun, H: sun}, s.Hex("#FCD34D").Alpha(.85), sun/2)
		for k := range 6 {
			y0 := oy + h*.50 + float32(k)*h*.082
			p := new(ui.Path)
			p.MoveTo(ox-6, y0).CubeTo(ox+w*.32, y0-h*.07, ox+w*.66, y0+h*.08, ox+w+6, y0-h*.03)
			pa.StrokePath(p, max(1.0, minDim*.015), paper.Alpha(max(.12, .42-float32(k)*.05)))
		}

	case "botanical": // Golden doorway arch & cascading emerald contours
		pa.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: .70, Y: .28}, Radius: max(w, h) * .60,
			Stops: []ui.GradientStop{{Color: acc.Alpha(.44), At: 0}, {Color: s.Transparent, At: 1}},
		}, 0)
		archW := minDim * .42
		archH := h * .56
		pa.Fill(ui.Rect{X: ox + w*.52, Y: oy + h*.26, W: archW, H: archH}, s.Hex("#FDE68A").Alpha(.20), archW/2)
		for k := range 5 {
			off := float32(k) * w * .08
			p := new(ui.Path)
			p.MoveTo(ox+w*.10+off, oy+h+4).CubeTo(
				ox+w*.24+off, oy+h*.62,
				ox+w*.58+off, oy+h*.46,
				ox+w*.92+off*.4, oy+h*.22+float32(k)*h*.07,
			)
			pa.StrokePath(p, max(1.0, minDim*.014), acc.Alpha(max(.16, .52-float32(k)*.07)))
		}

	case "duality": // Bauhaus split-mind geometry (fast intuition vs slow reason)
		pa.Fill(ui.Rect{X: ox + w*.52, Y: oy, W: w * .48, H: h}, acc.Alpha(.18), 0)
		big := minDim * .48
		pa.Fill(ui.Rect{X: ox + w*.52 - big/2, Y: oy + h*.30, W: big, H: big}, paper.Alpha(.16), big/2)
		pa.Fill(ui.Rect{X: ox + w*.52, Y: oy + h*.30, W: big / 2, H: big}, acc.Alpha(.62), 0)
		p := new(ui.Path)
		p.MoveTo(ox+w*.52, oy+h*.08).LineTo(ox+w*.52, oy+h*.92)
		pa.StrokePath(p, max(1.0, minDim*.014), paper.Alpha(.34))

	case "bauhaus": // Dieter Rams Swiss grid + bold vermilion red disc
		disc := minDim * .42
		pa.Fill(ui.Rect{X: ox + w*.52, Y: oy + h*.22, W: disc, H: disc}, acc.Alpha(.88), disc/2)
		pa.Fill(ui.Rect{X: ox + w*.14, Y: oy + h*.56, W: w * .56, H: max(2, h*.025)}, paper.Alpha(.60), 1)
		for k := range 4 {
			x := ox + w*(.24+float32(k)*.18)
			p := new(ui.Path)
			p.MoveTo(x, oy+h*.12).LineTo(x, oy+h*.88)
			pa.StrokePath(p, .8, paper.Alpha(.16))
		}

	case "lake": // Serene forest moon + shimmering lake reflections
		pa.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: .66, Y: .26}, Radius: max(w, h) * .55,
			Stops: []ui.GradientStop{{Color: acc.Alpha(.38), At: 0}, {Color: s.Transparent, At: 1}},
		}, 0)
		moon := minDim * .24
		pa.Fill(ui.Rect{X: ox + w*.60, Y: oy + h*.18, W: moon, H: moon}, paper.Alpha(.86), moon/2)
		// Calm horizontal reflection bars across the lower water plane
		for k := range 7 {
			y := oy + h*.56 + float32(k)*h*.055
			span := w * (.54 - float32(k)*.05)
			pa.Fill(ui.Rect{X: ox + w*.60 + moon/2 - span/2, Y: y, W: max(8, span), H: max(1.2, h*.012)}, acc.Alpha(max(.14, .56-float32(k)*.06)), 2)
		}

	case "lattice": // Architectural isometric lines + glowing system nodes
		pa.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: .76, Y: .28}, Radius: max(w, h) * .60,
			Stops: []ui.GradientStop{{Color: acc.Alpha(.42), At: 0}, {Color: s.Transparent, At: 1}},
		}, 0)
		for k := range 6 {
			off := float32(k) * w * .15
			p := new(ui.Path)
			p.MoveTo(ox+off, oy+h).LineTo(ox+off+w*.42, oy+h*.16)
			pa.StrokePath(p, .9, acc.Alpha(.26))
		}
		nodes := [][2]float32{{.58, .30}, {.74, .44}, {.64, .60}, {.82, .26}}
		for _, pt := range nodes {
			sz := max(4, minDim*.075)
			pa.Fill(ui.Rect{X: ox + w*pt[0], Y: oy + h*pt[1], W: sz, H: sz}, paper.Alpha(.85), sz/2)
		}

	case "dunes": // Sweeping amber desert dunes + twin moons
		pa.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: .72, Y: .24}, Radius: max(w, h) * .62,
			Stops: []ui.GradientStop{{Color: acc.Alpha(.50), At: 0}, {Color: s.Transparent, At: 1}},
		}, 0)
		m1, m2 := minDim*.24, minDim*.11
		pa.Fill(ui.Rect{X: ox + w*.60, Y: oy + h*.16, W: m1, H: m1}, s.Hex("#FEF3C7").Alpha(.88), m1/2)
		pa.Fill(ui.Rect{X: ox + w*.47, Y: oy + h*.28, W: m2, H: m2}, acc.Alpha(.82), m2/2)
		for k := range 5 {
			y := oy + h*.50 + float32(k)*h*.09
			p := new(ui.Path)
			p.MoveTo(ox-8, y).CubeTo(ox+w*.36, y-h*.10, ox+w*.64, y+h*.12, ox+w+8, y-h*.04)
			pa.StrokePath(p, max(1.2, minDim*.018), acc.Alpha(max(.20, .62-float32(k)*.08)))
		}

	case "marble": // Classical fluted column lines + luminous ivory halo
		halo := minDim * .44
		pa.Fill(ui.Rect{X: ox + w*.50, Y: oy + h*.20, W: halo, H: halo}, paper.Alpha(.16), halo/2)
		pa.Fill(ui.Rect{X: ox + w*.56, Y: oy + h*.26, W: halo * .68, H: halo * .68}, base.Alpha(.82), halo*.34)
		for k := range 5 {
			x := ox + w*(.54+float32(k)*.075)
			p := new(ui.Path)
			p.MoveTo(x, oy+h*.44).LineTo(x, oy+h*.94)
			pa.StrokePath(p, max(1.0, minDim*.014), acc.Alpha(.34))
		}

	default: // "compass": Antique cartographic meridian arcs & star
		pa.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: .68, Y: .34}, Radius: max(w, h) * .58,
			Stops: []ui.GradientStop{{Color: acc.Alpha(.42), At: 0}, {Color: s.Transparent, At: 1}},
		}, 0)
		cx, cy := ox+w*.68, oy+h*.42
		for k := range 3 {
			rad := minDim * (.16 + float32(k)*.12)
			p := new(ui.Path)
			for i := 0; i <= 32; i++ {
				ang := float64(i) * 2 * math.Pi / 32
				px := cx + rad*float32(math.Cos(ang))
				py := cy + rad*float32(math.Sin(ang))
				if i == 0 {
					p.MoveTo(px, py)
				} else {
					p.LineTo(px, py)
				}
			}
			pa.StrokePath(p, max(.9, minDim*.012), acc.Alpha(max(.16, .48-float32(k)*.10)))
		}
		cross := minDim * .30
		p := new(ui.Path)
		p.MoveTo(cx-cross, cy).LineTo(cx+cross, cy)
		p.MoveTo(cx, cy-cross).LineTo(cx, cy+cross)
		pa.StrokePath(p, max(.9, minDim*.012), paper.Alpha(.40))
	}

	if spread && art.Subtitle != "" {
		wm := pa.ShapeText(art.Subtitle, s.Of(s.Font(Roman), s.FontSize(32), s.FontWeight(s.Semibold), s.LetterSpacing(4.5), s.SingleLine(true)), w*.86)
		pa.Text(wm, ox+24, oy+h*.24, s.RGBA(255, 255, 255, .07))
	}
}

// DrawEditorialJacket renders a self-contained illustrated book cover (portrait)
// with Swiss/Penguin editorial typography, spine sheen, and subtle rim highlight.
func DrawEditorialJacket(pa *ui.Painter, r ui.Rect, art CoverArt, bm *ui.Bitmap, radius float32) {
	w, h := r.W, r.H
	pa.Clip(r, radius, func() {
		if bm != nil {
			pa.Image(bm, r, ui.Cover)
		} else {
			DrawCoverArtwork(pa, r, art, false)
			// Editorial readability wash on top & bottom for crisp cover typography
			pa.FillGradient(r, ui.LinearGradient{
				Angle: 180,
				Stops: []ui.GradientStop{
					{Color: s.RGBA(8, 10, 15, .58), At: 0},
					{Color: s.RGBA(8, 10, 15, .10), At: .42},
					{Color: s.RGBA(8, 10, 15, .66), At: 1},
				},
			}, 0)

			if w >= 52 {
				// Crisp print-edition rule, serif book title, and bottom author band
				pa.Fill(ui.Rect{X: r.X + w*.12, Y: r.Y + h*.10, W: w * .28, H: 1.5}, art.Accent.Alpha(.92), 1)
				titleSize := max(9.5, min(16.5, w*.18))
				title := pa.ShapeText(art.Title, s.Of(s.Font(Serif), s.FontSize(titleSize), s.FontWeight(s.Semibold), s.MaxLines(2)), w*.76)
				pa.Text(title, r.X+w*.12, r.Y+h*.15, s.Hex("#FAF8F4"))

				if w >= 66 && art.Subtitle != "" {
					sub := pa.ShapeText(art.Subtitle, s.Of(s.Font(Roman), s.FontSize(max(6, w*.075)), s.LetterSpacing(.7), s.SingleLine(true)), w*.76)
					pa.Text(sub, r.X+w*.12, r.Y+h*.71, s.RGBA(255, 255, 255, .52))
				}
				if art.Author != "" {
					pa.Fill(ui.Rect{X: r.X + w*.12, Y: r.Y + h*.79, W: w * .76, H: .75}, s.RGBA(255, 255, 255, .24), 0)
					au := pa.ShapeText(art.Author, s.Of(s.FontSize(max(7.5, w*.105)), s.SingleLine(true)), w*.76)
					pa.Text(au, r.X+w*.12, r.Y+h*.83, s.RGBA(255, 255, 255, .82))
				}
			} else {
				// Crisp miniature book cover thumbnail (title + subtle author rule)
				titleSize := max(7.5, min(11, w*.26))
				title := pa.ShapeText(art.Title, s.Of(s.Font(Serif), s.FontSize(titleSize), s.FontWeight(s.Semibold), s.MaxLines(2)), w*.78)
				pa.Text(title, r.X+w*.11, r.Y+h*.14, s.Hex("#FAF8F4"))
				pa.Fill(ui.Rect{X: r.X + w*.12, Y: r.Y + h*.80, W: w * .42, H: 1.5}, art.Accent.Alpha(.85), 1)
			}
		}

		// Authentic physical book spine lighting on left edge
		spine := ui.Rect{X: r.X, Y: r.Y, W: max(2, w*.07), H: h}
		pa.FillGradient(spine, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
			{Color: s.RGBA(0, 0, 0, .30), At: 0},
			{Color: s.RGBA(255, 255, 255, .18), At: .28},
			{Color: s.RGBA(0, 0, 0, .14), At: .56},
			{Color: s.Transparent, At: 1},
		}}, 0)
	})
}
