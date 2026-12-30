package views

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type wireframeKind int

const (
	wireHome wireframeKind = iota
	wireSource
	wireRanking
	wireShelf
	wireNotes
	wirePluginMini
)

// wirePalette follows Plotter's achromatic monochrome hierarchy:
// one neutral ink color, uniform 1px stroke width, meaning carried strictly
// by opacity tiers, solid vs. dashed line roles, and clipped −45° hatching.
type wirePalette struct {
	guide      s.Color // Subordinate alignment & construction rays
	centerline s.Color // 8 3 1 3 architectural axis
	hatch      s.Color // Clipped −45° H1 region hatching
	secondary  s.Color // Subordinate structure & hollow tangency/contact rings
	absent     s.Color // 3 4 dashed vacant / awaiting contours
	primary    s.Color // Main geometric form
	node       s.Color // Single moving monochrome focal point
}

func (v *View) wireColors() wirePalette {
	p := v.pal
	if p.Dark {
		return wirePalette{
			guide:      p.Ink.Alpha(.11),
			centerline: p.Ink.Alpha(.15),
			hatch:      p.Ink.Alpha(.16),
			secondary:  p.Ink.Alpha(.30),
			absent:     p.Ink.Alpha(.34),
			primary:    p.Ink.Alpha(.62),
			node:       p.Ink.Alpha(.84),
		}
	}
	return wirePalette{
		guide:      p.Ink.Alpha(.09),
		centerline: p.Ink.Alpha(.14),
		hatch:      p.Ink.Alpha(.14),
		secondary:  p.Ink.Alpha(.28),
		absent:     p.Ink.Alpha(.32),
		primary:    p.Ink.Alpha(.58),
		node:       p.Ink.Alpha(.80),
	}
}

func wirePhaseSeconds(pa *ui.Painter) float64 {
	if pa.ReduceMotion() {
		return 0
	}
	pa.AnimationFrameRate(30)
	now := pa.Now()
	return float64(now.UnixNano()%int64(24*time.Hour)) / float64(time.Second)
}

// wireframeSchematic renders a silent, zero-text, zero-color Noctua reading-domain
// geometric construction directly on the GPU with subtle 30fps micro-motion.
func (v *View) wireframeSchematic(kind wireframeKind, w, h float32) {
	wp := v.wireColors()
	ui.Box().Style(s.Width(w), s.Height(h), s.NoShrink(true)).Draw(func(pa *ui.Painter, r ui.Rect) {
		sec := wirePhaseSeconds(pa)
		switch kind {
		case wireHome:
			drawNoctuaHomeSpread(pa, r, wp, sec)
		case wireSource:
			drawNoctuaUnbridgedSource(pa, r, wp, sec)
		case wireRanking:
			drawNoctuaRankingSteps(pa, r, wp, sec)
		case wireShelf:
			drawNoctuaShelfMatrix(pa, r, wp, sec)
		case wireNotes:
			drawNoctuaExcerptMargin(pa, r, wp, sec)
		case wirePluginMini:
			drawNoctuaPluginMini(pa, r, wp, sec)
		}
	})
}

// emptyState renders a serene engineering empty state:
// silent domain-specific geometric schematic + restrained status label + concise single-line caption + actions.
func (v *View) emptyState(kind wireframeKind, w, h float32, title, caption string, actions func()) {
	p := v.pal
	ui.Column().Style(wide, middle, s.Justify(s.Center), s.Gap(8)).Children(func() {
		v.wireframeSchematic(kind, w, h)
		gap(4)
		txt(title, 14, p.Ink).Style(s.FontWeight(s.Medium))
		if caption != "" {
			ui.Text(caption).Style(
				s.MaxWidth(440), s.FontSize(12), s.TextColor(p.Muted),
				s.LineHeight(1.58), s.TextAlign(s.Center),
			)
		}
		if actions != nil {
			gap(6)
			ui.Row().Style(middle, s.Gap(8)).Children(actions)
		}
	})
}

// --- Drafting primitives (strictly 1px monochrome, analytically clipped H1 hatching) ---

func draftDashLine(pa *ui.Painter, x0, y0, x1, y1 float32, c s.Color, offset float32, pattern ...float32) {
	var path ui.Path
	path.MoveTo(x0, y0).LineTo(x1, y1).Dash(offset, pattern...)
	pa.StrokePath(&path, 1, c)
}

func draftCenterline(pa *ui.Painter, x0, y0, x1, y1 float32, c s.Color) {
	draftDashLine(pa, x0, y0, x1, y1, c, 0, 7, 3, 1, 3)
}

func draftDashRect(pa *ui.Painter, r ui.Rect, c s.Color, offset, on, off float32) {
	var path ui.Path
	path.MoveTo(r.X, r.Y).
		LineTo(r.X+r.W, r.Y).
		LineTo(r.X+r.W, r.Y+r.H).
		LineTo(r.X, r.Y+r.H).
		Close().
		Dash(offset, on, off)
	pa.StrokePath(&path, 1, c)
}

func draftRing(pa *ui.Painter, cx, cy, rad float32, c s.Color) {
	var path ui.Path
	path.Circle(cx, cy, rad)
	pa.StrokePath(&path, 1, c)
}

func draftDot(pa *ui.Painter, cx, cy, rad float32, c s.Color) {
	var path ui.Path
	path.Circle(cx, cy, rad)
	pa.FillPath(&path, c)
}

func draftCross(pa *ui.Painter, cx, cy, arm float32, c s.Color) {
	pa.Line(cx-arm, cy, cx+arm, cy, 1, c)
	pa.Line(cx, cy-arm, cx, cy+arm, 1, c)
}

// draftHatchRect draws analytically clipped −45° parallel H1 hatch segments inside r.
func draftHatchRect(pa *ui.Painter, r ui.Rect, pitch float32, c s.Color) {
	if r.W <= 0 || r.H <= 0 || pitch <= 0 {
		return
	}
	x0, y0 := r.X, r.Y
	x1, y1 := r.X+r.W, r.Y+r.H
	var path ui.Path
	for d := pitch; d < r.W+r.H; d += pitch {
		sum := x0 + y0 + d
		var pts [2][2]float32
		n := 0
		if y := sum - x0; y >= y0 && y <= y1 {
			pts[n] = [2]float32{x0, y}
			n++
		}
		if x := sum - y0; x > x0 && x < x1 && n < 2 {
			pts[n] = [2]float32{x, y0}
			n++
		}
		if y := sum - x1; y >= y0 && y <= y1 && n < 2 {
			pts[n] = [2]float32{x1, y}
			n++
		}
		if x := sum - y1; x > x0 && x < x1 && n < 2 {
			pts[n] = [2]float32{x, y1}
			n++
		}
		if n == 2 {
			path.MoveTo(pts[0][0], pts[0][1]).LineTo(pts[1][0], pts[1][1])
		}
	}
	pa.StrokePath(&path, 1, c)
}

func dashPhase(sec, speed, period float64) float32 {
	if period <= 0 {
		return 0
	}
	return float32(math.Mod(sec*speed, period))
}

func cosineEase(sec, period float64) float32 {
	return float32(0.5 - 0.5*math.Cos(sec*(2*math.Pi/period)))
}

// =============================================================================
// 1. HOME (书库为空) — Canonical Open Spread & Unwritten Folio
// Two 2:3 vertical leaves share one central spine axis; equal canonical margins
// locate two absent dashed text blocks, with a whisper-quiet breathing reading
// caret at the opening line position.
// =============================================================================
func drawNoctuaHomeSpread(pa *ui.Painter, r ui.Rect, wp wirePalette, sec float64) {
	cx := r.X + r.W/2
	cy := r.Y + r.H/2

	leafW := float32(58)
	spreadH := float32(84)
	spreadW := leafW * 2 // 116
	xL := cx - leafW
	xR := cx + leafW
	yT := cy - spreadH/2
	yB := cy + spreadH/2

	inset := float32(10)
	colW := leafW - inset*2 // 38
	colH := spreadH - inset*2
	colY := yT + inset
	lColX := xL + inset
	rColX := cx + inset

	// Vertical spine centerline (8 3 1 3) and quiet horizontal baseline extensions
	draftCenterline(pa, cx, yT-13, cx, yT-4, wp.centerline)
	draftCenterline(pa, cx, yB+4, cx, yB+13, wp.centerline)
	pa.Line(xL-12, yT, xL-5, yT, 1, wp.guide)
	pa.Line(xR+5, yT, xR+12, yT, 1, wp.guide)
	pa.Line(xL-12, yB, xL-5, yB, 1, wp.guide)
	pa.Line(xR+5, yB, xR+12, yB, 1, wp.guide)

	// Canonical page-margin diagonals connecting outer corners to text-block corners
	pa.Line(xL, yT, lColX, colY, 1, wp.guide)
	pa.Line(xR, yB, rColX+colW, colY+colH, 1, wp.guide)

	// Subtle H1 −45° hatch solely on the 6px inner spine gutter strip
	draftHatchRect(pa, ui.Rect{X: cx - 6, Y: yT, W: 6, H: spreadH}, 7, wp.hatch)

	// Primary open spread silhouette + single shared central spine seam
	pa.Border(ui.Rect{X: xL, Y: yT, W: spreadW, H: spreadH}, wp.primary, 1, 0)
	pa.Line(cx, yT, cx, yB, 1, wp.secondary)
	pa.Line(cx-6, yT, cx-6, yB, 1, wp.guide)

	// Left & right absent text columns (3 4 dashed); right column drifts imperceptibly slowly
	draftDashRect(pa, ui.Rect{X: lColX, Y: colY, W: colW, H: colH}, wp.absent, 0, 3, 4)
	draftDashRect(pa, ui.Rect{X: rColX, Y: colY, W: colW, H: colH}, wp.absent, dashPhase(sec, 2.8, 7.0), 3, 4)

	// Subtle hollow spine-intersection rings at top & bottom of gutter
	draftRing(pa, cx, yT, 2.0, wp.secondary)
	draftRing(pa, cx, yB, 2.0, wp.secondary)

	// Whisper-calm breathing reading caret at the canonical opening line of the right leaf (3.8s cycle)
	caretX := rColX + 7
	caretY := colY + 9
	breath := 0.24 + 0.64*cosineEase(sec, 3.8)
	pa.Line(caretX, caretY, caretX, caretY+13, 1, wp.node.Alpha(breath))
	draftDot(pa, lColX, colY, 1.3, wp.secondary)
}

// =============================================================================
// 2. SOURCE / STORE (未连接外部书源) — Converging Feeds, Open Gap & Absent Folio
// Three external source feeds converge smoothly via true R14 arcs to a single
// flat port, halting cleanly across an open gap before a 2:3 dashed book slot.
// =============================================================================
func drawNoctuaUnbridgedSource(pa *ui.Painter, r ui.Rect, wp wirePalette, sec float64) {
	cx := r.X + r.W/2
	cy := r.Y + r.H/2

	srcX := cx - 72
	juncX := cx - 22
	portX := cx - 2
	gapW := float32(22)
	folioX := portX + gapW // cx + 20
	folioW := float32(48)
	folioH := float32(72) // exact 2:3 book ratio
	folioY := cy - folioH/2

	pitch := float32(26)
	rad := float32(13) // exact circular quarter-arc bends (2 * rad == pitch)

	// Horizontal datum axis beyond outer ends
	draftCenterline(pa, srcX-12, cy, srcX-5, cy, wp.centerline)
	draftCenterline(pa, folioX+folioW+5, cy, folioX+folioW+12, cy, wp.centerline)

	// Top & bottom converging feed curves (secondary, smooth R13 circular arcs via cubic approximation)
	const k = float32(0.55228475)
	rk := rad * k
	turnX := juncX - rad // cx - 35

	var topFeed ui.Path
	topFeed.MoveTo(srcX, cy-pitch).
		LineTo(turnX-rad, cy-pitch).
		CubeTo(turnX-rad+rk, cy-pitch, turnX, cy-pitch+rad-rk, turnX, cy-pitch+rad).
		CubeTo(turnX, cy-rad+rk, turnX+rad-rk, cy, juncX, cy)
	pa.StrokePath(&topFeed, 1, wp.secondary)

	var botFeed ui.Path
	botFeed.MoveTo(srcX, cy+pitch).
		LineTo(turnX-rad, cy+pitch).
		CubeTo(turnX-rad+rk, cy+pitch, turnX, cy+pitch-rad+rk, turnX, cy+pitch-rad).
		CubeTo(turnX, cy+rad-rk, turnX+rad-rk, cy, juncX, cy)
	pa.StrokePath(&botFeed, 1, wp.secondary)

	// Primary horizontal feed ending in crisp open terminal bracket at portX
	pa.Line(srcX, cy, portX, cy, 1, wp.primary)
	var port ui.Path
	port.MoveTo(portX-5, cy-9).LineTo(portX, cy-9).LineTo(portX, cy+9).LineTo(portX-5, cy+9)
	pa.StrokePath(&port, 1, wp.primary)

	// Hollow origin rings and merge junction ring
	draftRing(pa, srcX, cy-pitch, 2.0, wp.secondary)
	draftRing(pa, srcX, cy, 2.0, wp.primary)
	draftRing(pa, srcX, cy+pitch, 2.0, wp.secondary)
	draftRing(pa, juncX, cy, 2.0, wp.secondary)

	// Open gap dashed transfer shaft + crisp solid 45° open arrowhead stopping 4px before folio
	arrowStart := portX + 5
	arrowEnd := folioX - 5
	draftDashLine(pa, arrowStart, cy, arrowEnd, cy, wp.absent, -dashPhase(sec, 4.0, 6.0), 3, 3)
	var head ui.Path
	head.MoveTo(arrowEnd-3.5, cy-3.5).LineTo(arrowEnd, cy).LineTo(arrowEnd-3.5, cy+3.5)
	pa.StrokePath(&head, 1, wp.secondary)

	// Right absent 2:3 catalog folio slot with H1-hatched 8px spine strip
	folioR := ui.Rect{X: folioX, Y: folioY, W: folioW, H: folioH}
	draftHatchRect(pa, ui.Rect{X: folioX, Y: folioY, W: 8, H: folioH}, 7, wp.hatch)
	pa.Line(folioX+8, folioY+3, folioX+8, folioY+folioH-3, 1, wp.guide)
	draftDashRect(pa, folioR, wp.absent, dashPhase(sec, 3.0, 7.0), 3, 4)

	// Calm monochrome signal point travelling along the primary feed and pausing at the open port (5.5s cycle)
	u := cosineEase(sec, 5.5)
	px := srcX + 2 + (portX-srcX-4)*u
	draftDot(pa, px, cy, 2.0, wp.node)
}

// =============================================================================
// 3. SHELF (书架为空) — 3×2 Vertical 2:3 Book-Proportion Matrix
// Six equal 2:3 folio cells sit between horizontal shelf datum rails:
// three solid reference cells (first with hatched spine strip & ratio diagonal)
// and three dashed open slots awaiting imported volumes.
// =============================================================================
func drawNoctuaShelfMatrix(pa *ui.Painter, r ui.Rect, wp wirePalette, sec float64) {
	cols, rows := 3, 2
	cellW, cellH := float32(26), float32(39) // exact 2:3 book cover ratio
	gx, gy := float32(11), float32(11)
	totW := float32(cols)*cellW + float32(cols-1)*gx
	totH := float32(rows)*cellH + float32(rows-1)*gy
	x0 := r.X + (r.W-totW)/2
	y0 := r.Y + (r.H-totH)/2

	// Subtle horizontal shelf-plane datum extensions past both ends
	pa.Line(x0-14, y0, x0-5, y0, 1, wp.guide)
	pa.Line(x0+totW+5, y0, x0+totW+14, y0, 1, wp.guide)
	pa.Line(x0-14, y0+cellH, x0-5, y0+cellH, 1, wp.guide)
	pa.Line(x0+totW+5, y0+cellH, x0+totW+14, y0+cellH, 1, wp.guide)
	pa.Line(x0-14, y0+totH, x0-5, y0+totH, 1, wp.guide)
	pa.Line(x0+totW+5, y0+totH, x0+totW+14, y0+totH, 1, wp.guide)

	solidMap := [2][3]bool{
		{true, true, false},
		{true, false, false},
	}
	march := dashPhase(sec, 3.6, 7.0)

	for row := range rows {
		for col := range cols {
			cr := ui.Rect{
				X: x0 + float32(col)*(cellW+gx),
				Y: y0 + float32(row)*(cellH+gy),
				W: cellW,
				H: cellH,
			}
			if solidMap[row][col] {
				pa.Border(cr, wp.primary, 1, 0)
				if row == 0 && col == 0 {
					// Reference book module: 5px H1-hatched spine strip + 2:3 ratio diagonal
					draftHatchRect(pa, ui.Rect{X: cr.X, Y: cr.Y, W: 5.5, H: cr.H}, 6.5, wp.hatch)
					pa.Line(cr.X+5.5, cr.Y, cr.X+5.5, cr.Y+cr.H, 1, wp.guide)
					pa.Line(cr.X+5.5, cr.Y+cr.H, cr.X+cr.W, cr.Y, 1, wp.guide)
				}
			} else if row == 0 && col == 2 {
				// Focal open slot: slow drifting dashed border + calm breathing center registration
				draftDashRect(pa, cr, wp.primary.Alpha(.48), march, 3, 4)
				mcx, mcy := cr.X+cr.W/2, cr.Y+cr.H/2
				draftCross(pa, mcx, mcy, 4, wp.secondary)
				pulse := 0.35 + 0.55*cosineEase(sec, 4.6)
				draftDot(pa, mcx, mcy, 1.8, wp.node.Alpha(pulse))
			} else {
				draftDashRect(pa, cr, wp.absent, 0, 3, 4)
			}
		}
	}
}

// =============================================================================
// 4. RANKING (暂无榜单数据) — Descending Wireframe Rank Steps & Envelope Curve
// Four descending rank columns along a calibrated baseline: #1 H1-hatched solid,
// #2 solid, #3–#4 dashed absent, beneath a drifting quadratic envelope curve.
// =============================================================================
func drawNoctuaRankingSteps(pa *ui.Painter, r ui.Rect, wp wirePalette, sec float64) {
	baseY := r.Y + r.H - 14
	leftX := r.X + 16
	rightX := r.X + r.W - 16

	// Baseline datum
	pa.Line(leftX-6, baseY, rightX+6, baseY, 1, wp.primary)

	heights := []float32{42, 31, 21, 13}
	n := len(heights)
	gapW := float32(7)
	barW := (rightX - leftX - gapW*float32(n-1)) / float32(n)

	var tops [4][2]float32
	for i, bh := range heights {
		x := leftX + float32(i)*(barW+gapW)
		y := baseY - bh
		br := ui.Rect{X: x, Y: y, W: barW, H: bh}
		if i == 0 {
			draftHatchRect(pa, br, 7, wp.hatch)
			// Draw top & vertical edges only so baseline isn't double-owned
			var open ui.Path
			open.MoveTo(x, baseY).LineTo(x, y).LineTo(x+barW, y).LineTo(x+barW, baseY)
			pa.StrokePath(&open, 1, wp.primary)
		} else if i == 1 {
			var open ui.Path
			open.MoveTo(x, baseY).LineTo(x, y).LineTo(x+barW, y).LineTo(x+barW, baseY)
			pa.StrokePath(&open, 1, wp.primary)
		} else {
			var open ui.Path
			open.MoveTo(x, baseY).LineTo(x, y).LineTo(x+barW, y).LineTo(x+barW, baseY).Dash(0, 3, 3)
			pa.StrokePath(&open, 1, wp.absent)
		}
		pa.Line(x+barW/2, baseY+1, x+barW/2, baseY+4, 1, wp.guide)
		tops[i] = [2]float32{x + barW/2, y - 7}
	}

	// Smooth quadratic envelope curve above descending bars (slow marching dash)
	x0, y0 := tops[0][0], tops[0][1]
	x2, y2 := tops[3][0], tops[3][1]
	ctrlX := (x0 + x2) * 0.45
	ctrlY := (y0+y2)*0.5 + 5
	var env ui.Path
	env.MoveTo(x0, y0).QuadTo(ctrlX, ctrlY, x2, y2).Dash(-dashPhase(sec, 3.6, 6.0), 3, 3)
	pa.StrokePath(&env, 1, wp.secondary)

	draftRing(pa, x0, y0, 1.8, wp.secondary)
	draftRing(pa, x2, y2, 1.8, wp.secondary)

	// One monochrome point gliding gently along the quadratic envelope (8s sweep)
	t := cosineEase(sec, 8.0)
	mt := 1 - t
	qx := mt*mt*x0 + 2*mt*t*ctrlX + t*t*x2
	qy := mt*mt*y0 + 2*mt*t*ctrlY + t*t*y2
	draftDot(pa, qx, qy, 1.9, wp.node)
}

// =============================================================================
// 5. NOTES (暂无笔记) — Excerpt Passage Band & Orthogonal Margin Callout
// A flat 2:3 page wireframe holds fine horizontal text lines; one selected
// passage band (H1-hatched, zero color fill) links via a 90° orthogonal leader
// to a vacant dashed margin-note frame.
// =============================================================================
func drawNoctuaExcerptMargin(pa *ui.Painter, r ui.Rect, wp wirePalette, sec float64) {
	cx := r.X + r.W/2
	cy := r.Y + r.H/2

	pageW, pageH := float32(58), float32(84) // exact 2:3 page proportion
	noteW, noteH := float32(54), float32(34)
	bridgeW := float32(22)
	totW := pageW + bridgeW + noteW // 134
	pageX := cx - totW/2
	pageY := cy - pageH/2
	noteX := pageX + pageW + bridgeW
	noteY := cy - noteH/2 + 2

	// Subtle horizontal datum axis through the excerpt-callout centerline
	draftCenterline(pa, pageX-10, cy+2, pageX-4, cy+2, wp.centerline)

	// Left solid 2:3 page outline + internal left margin guide
	pa.Border(ui.Rect{X: pageX, Y: pageY, W: pageW, H: pageH}, wp.primary, 1, 0)
	pa.Line(pageX+9, pageY+5, pageX+9, pageY+pageH-5, 1, wp.guide)

	// Fine typographic measure lines
	lineX := pageX + 13
	lineW := pageW - 21
	lineYs := []float32{pageY + 15, pageY + 24, pageY + 37, pageY + 46, pageY + 59, pageY + 68}
	fracs := []float32{0.62, 0.96, 0.94, 0.80, 0.92, 0.56}

	// Selected excerpt band spanning lines 2..3 (indices 2..3): H1 −45° hatch + crisp left bar
	bandR := ui.Rect{X: lineX - 2, Y: lineYs[2] - 4.5, W: lineW + 4, H: (lineYs[3] - lineYs[2]) + 9}
	draftHatchRect(pa, bandR, 6, wp.hatch)
	pa.Line(bandR.X, bandR.Y, bandR.X, bandR.Y+bandR.H, 1, wp.primary)

	for i, y := range lineYs {
		col := wp.secondary
		if i == 2 || i == 3 {
			col = wp.primary
		}
		pa.Line(lineX, y, lineX+lineW*fracs[i], y, 1, col)
	}

	// Orthogonal leader connecting highlighted excerpt to dashed margin-note card
	leadY0 := bandR.Y + bandR.H/2
	leadY1 := noteY + noteH/2
	elbowX := pageX + pageW + bridgeW/2
	var leader ui.Path
	leader.MoveTo(pageX+pageW, leadY0).
		LineTo(elbowX, leadY0).
		LineTo(elbowX, leadY1).
		LineTo(noteX, leadY1)
	pa.StrokePath(&leader, 1, wp.secondary)
	draftRing(pa, elbowX, leadY1, 2.0, wp.secondary)

	// Vacant dashed margin-note rectangle (slow drifting dash) + ghost note lines
	noteR := ui.Rect{X: noteX, Y: noteY, W: noteW, H: noteH}
	draftDashRect(pa, noteR, wp.absent, dashPhase(sec, 3.0, 7.0), 3, 4)
	draftDashLine(pa, noteX+8, noteY+12, noteX+noteW-10, noteY+12, wp.guide, 0, 2.5, 2.5)
	draftDashLine(pa, noteX+8, noteY+21, noteX+noteW-18, noteY+21, wp.guide, 0, 2.5, 2.5)

	// Calm monochrome point travelling from excerpt edge across the orthogonal leader into the margin note (6.5s cycle)
	u := cosineEase(sec, 6.5)
	seg1 := elbowX - (pageX + pageW)
	seg2 := float32(math.Abs(float64(leadY1 - leadY0)))
	seg3 := noteX - elbowX
	dist := u * (seg1 + seg2 + seg3)
	var px, py float32
	switch {
	case dist <= seg1:
		px, py = pageX+pageW+dist, leadY0
	case dist <= seg1+seg2:
		f := (dist - seg1) / max(seg2, 0.001)
		px, py = elbowX, leadY0+(leadY1-leadY0)*f
	default:
		px, py = elbowX+(dist-seg1-seg2), leadY1
	}
	draftDot(pa, px, py, 1.9, wp.node)
}

// =============================================================================
// 6. SETTINGS MINI SOCKET — Unbridged Module & 2:3 Mini Folio
// =============================================================================
func drawNoctuaPluginMini(pa *ui.Painter, r ui.Rect, wp wirePalette, sec float64) {
	cy := r.Y + r.H/2
	left := ui.Rect{X: r.X + 2, Y: cy - 5, W: 10, H: 10}
	right := ui.Rect{X: r.X + r.W - 11, Y: cy - 6, W: 9, H: 12} // 2:3 mini folio
	pa.Border(left, wp.primary, 1, 0)
	draftDashRect(pa, right, wp.absent, dashPhase(sec, 3.0, 5.0), 2.5, 2.5)
	draftDashLine(pa, left.X+left.W+2, cy, right.X-2, cy, wp.secondary, -dashPhase(sec, 3.0, 4.0), 2, 2)
	draftDot(pa, (left.X+left.W+right.X)/2, cy, 1.5, wp.node)
}
