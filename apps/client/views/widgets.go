package views

import (
	"bytes"
	"image/color"
	"image/png"
	"math"
	"time"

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

	// Critically-damped ("润、克制") native MyGo GPU motion presets (Bounce: 0).
	microAnim = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut, Oklab: true}
	microTr   = ui.Animate(&ui.Transition{Animation: microAnim})

	coverLiftTr = ui.Animate(&ui.Transition{
		Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0}},
		Pose:      true,
		Shadow:    true,
	})

	glideSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0}, Oklab: true}

	washAnim = ui.Animation{Duration: 420 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true, Oklab: true}

	numericRoll = ui.ContentTransition{
		Numeric:   true,
		Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0}},
	}

	softCrossfade = ui.ContentTransition{
		Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut},
	}

	sheetTr = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0}},
		ExitDuration: 150 * time.Millisecond,
		ExitEase:     ui.EaseIn,
	})

	modalTr = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0}},
		ExitDuration: -1,
	})

	backdropTr = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut},
		ExitDuration: 120 * time.Millisecond,
		ExitEase:     ui.EaseIn,
	})

	modalBackdropTr = ui.Animate(&ui.Transition{
		Animation:    ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut},
		ExitDuration: -1,
	})
)

// Shared-element geometry match keys for smooth native GPU indicator glides.
type (
	navPillMatch         struct{}
	heroDotMatch         struct{}
	storeChannelBarMatch struct{}
	rankTabBarMatch      struct{}
	shelfTabBarMatch     struct{}
	settingsNavMatch     struct{}
	noteBookNavMatch     struct{}
)

// iconMotion holds lightweight per-slot Kubai hover progress for native GPU playback.
type iconMotion struct {
	from, to float64
	start    time.Time
}

func (m *iconMotion) toward(target float64, now time.Time) {
	if target == m.to {
		return
	}
	m.from = m.at(now)
	m.to = target
	m.start = now
}

func (m *iconMotion) at(now time.Time) float64 {
	v, _ := m.sample(now)
	return v
}

func (m *iconMotion) sample(now time.Time) (float64, bool) {
	const dur = 380 * time.Millisecond
	if m.from == m.to || m.start.IsZero() {
		return m.to, false
	}
	t := float64(now.Sub(m.start)) / float64(dur)
	if t >= 1 {
		return m.to, false
	}
	if t < 0 {
		t = 0
	}
	// Smooth ease-out-cubic matching Kubai Icons' tactile snap.
	e := 1 - math.Pow(1-t, 3)
	return m.from + (m.to-m.from)*e, true
}

// icon draws a Kubai Icon natively on MyGo GPU matching the active IconStyle.
// When IconLayered is active on landmark icons (size >= 16), hovering smoothly
// plays Kubai's native GPU keyframe animation without any WebView.
func (v *View) icon(name string, size float32, c s.Color) {
	tone := design.ClassifyTone(v.pal, c)
	if v.IconStyle == design.IconLayered && tone != design.ToneInverted && size >= 16 {
		soft := tone == design.ToneMuted && !v.pal.Dark
		if frames := design.LayeredFrames(name, soft); len(frames) > 1 {
			m := v.iconMotionFor(name, soft)
			ui.Box().Style(s.Size(size), s.NoShrink(true)).OnHover(func(in bool) {
				if in {
					m.toward(1, time.Now())
				} else {
					m.toward(0, time.Now())
				}
			}).Draw(func(pa *ui.Painter, r ui.Rect) {
				p, moving := m.sample(pa.Now())
				if moving {
					pa.AnimationFrame()
				}
				idx := int(math.Round(p * float64(len(frames)-1)))
				idx = max(0, min(len(frames)-1, idx))
				pa.Image(frames[idx], r, ui.Contain)
			})
			return
		}
	}
	svg, multi := design.StyledIcon(v.IconStyle, name, size, tone, v.pal.Dark)
	if multi {
		ui.Image(svg).Style(s.Size(size), s.NoShrink(true))
		return
	}
	ui.Icon(svg).Style(s.Size(size), s.TextColor(c), s.NoShrink(true))
}

func (v *View) iconMotionFor(name string, soft bool) *iconMotion {
	if v.iconMotions == nil {
		v.iconMotions = map[string]*iconMotion{}
	}
	key := name
	if soft {
		key += ":s"
	}
	if m, ok := v.iconMotions[key]; ok {
		return m
	}
	m := &iconMotion{}
	v.iconMotions[key] = m
	return m
}

func txt(label string, size float32, c s.Color) ui.Element {
	return ui.Text(label).Style(s.FontSize(size), s.TextColor(c), s.SingleLine(true))
}

func kicker(label string, c s.Color) {
	txt(label, 11, c).Style(s.FontWeight(s.Semibold), s.LetterSpacing(1.2))
}

// pillBadge draws a pill badge with exact horizontal and vertical centering.
// Uses ui.Row (horizontal main axis) with Align(Center) and Justify(Center) so
// labels never drift to the top edge of a column-oriented Box.
func pillBadge(label string, fontSize, height, padX float32, bg, fg s.Color, extra ...s.Attr) {
	attrs := make([]s.Attr, 0, 8+len(extra))
	attrs = append(attrs,
		s.Height(height), s.PaddingX(padX), s.Radius(height/2),
		middle, s.Justify(s.Center), s.NoShrink(true),
		s.Background(bg),
	)
	attrs = append(attrs, extra...)
	ui.Row().Style(attrs...).Children(func() {
		txt(label, fontSize, fg).Style(s.FontWeight(s.Semibold))
	})
}

func (v *View) magPillColors(m magBook) (bg, fg s.Color) {
	p := v.pal
	if p.Dark {
		if m.AccentHex != "" {
			return m.accentColor().Alpha(.16), m.accentColor()
		}
		return p.Accent.Alpha(.16), p.AccentInk
	}
	return m.ambientColor().Alpha(.10), m.ambientColor()
}

func line(p design.Palette) {
	ui.Box().Style(wide, s.Height(1), s.Background(p.Line), s.NoShrink(true))
}

func vline(p design.Palette) {
	ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(p.Line), s.NoShrink(true))
}

func gap(height float32) { ui.Box().Style(s.Height(height), s.NoShrink(true)) }

func action(label string, click func()) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(click).Style(
		s.NoShrink(true), s.Cursor(s.CursorPointer),
		s.Pressed(s.Opacity(.72)),
		microTr,
	)
}

func (v *View) iconButton(label, name string, fn func()) {
	p := v.pal
	action(label, fn).Style(
		s.Size(32), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(p.Elevated)),
		s.Pressed(s.Scale(0.95)),
	).Tooltip(label).Children(func() {
		v.icon(name, 16, p.Muted)
	})
}

func (v *View) circleIconButton(label, name string, active bool, fn func()) {
	p := v.pal
	bg := p.Elevated
	fg := p.Ink.Alpha(.88)
	border := p.Line
	if active {
		bg = p.Active
		fg = p.AccentInk
		border = p.LineStrong
	}
	action(label, fn).Style(
		s.Size(36), s.Radius(18), s.Align(s.Center), s.Justify(s.Center),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
		s.Hover(s.Background(p.Active)),
		s.Pressed(s.Scale(0.95)),
	).Tooltip(label).Children(func() {
		v.icon(name, 16, fg)
	})
}

func (v *View) chip(label string, on bool, fn func()) {
	p := v.pal
	fg, bg, border := p.Muted, p.Layer, p.Line
	if on {
		fg = p.Base
		bg = p.Ink
		border = s.Transparent
	}
	action(label, fn).Style(
		s.Height(30), s.PaddingX(12), s.Radius(15),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
		s.Hover(s.Background(p.Elevated)),
		s.Pressed(s.Scale(0.97)),
	).Children(func() {
		weight := s.Medium
		if on {
			weight = s.Semibold
		}
		txt(label, 12.5, fg).Style(s.FontWeight(weight))
	})
}

func (v *View) button(label, name string, primary bool, fn func()) {
	p := v.pal
	fg, bg, border := p.Ink, p.Layer, p.LineStrong
	if primary {
		fg, bg, border = p.Base, p.Ink, s.Transparent
	}
	el := action(label, fn).Style(
		s.Height(36), s.PaddingX(16), s.Radius(11), s.Gap(7),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
		s.Hover(s.Opacity(.90), s.Y(-1)),
		s.Pressed(s.Scale(0.975), s.Y(0)),
	)
	if primary {
		el = el.Style(s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, .14)}))
	}
	el.Children(func() {
		if name != "" {
			v.icon(name, 15, fg)
		}
		txt(label, 13.5, fg).Style(s.FontWeight(s.Semibold))
	})
}

func (v *View) compactButton(label, name string, primary bool, fn func()) {
	p := v.pal
	fg, bg, border := p.Ink, p.Base, p.LineStrong
	if p.Dark {
		bg = p.Elevated
	}
	if primary {
		fg, bg, border = p.Base, p.Ink, s.Transparent
	}
	action(label, fn).Style(
		s.Height(30), s.PaddingX(12), s.Radius(10), s.Gap(6),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
		s.Hover(s.Opacity(.90)),
		s.Pressed(s.Scale(0.975)),
	).Children(func() {
		if name != "" {
			v.icon(name, 14, fg)
		}
		txt(label, 12.5, fg).Style(s.FontWeight(s.Semibold))
	})
}

func (v *View) field(sig *ui.Signal[string], hint string, secure bool) *ui.TextInputElement {
	p := v.pal
	t := ui.TextInputBase(sig).Password(secure).Placeholder(hint)
	t.Style(
		s.Height(36), wide, s.Background(p.Layer), s.Radius(9),
		s.Padding(8, 12), s.BorderWidth(1), s.BorderColor(p.LineStrong),
		s.FontSize(14), s.TextColor(p.Ink), s.PlaceholderColor(p.Subtle),
		s.Focused(s.BorderColor(p.Accent)),
		microTr,
	).Label(hint)
	return t
}

func (v *View) glass(el ui.Element, radius float32) ui.Element {
	p := v.pal
	if p.Base == s.Hex("#FFFFFF") && p.Ink == s.Hex("#000000") {
		return el.Style(s.Background(p.Base), s.BorderWidth(1), s.BorderColor(p.Ink))
	}
	return el.Material(glass.Glass{Native: true, Tint: p.Chrome.Alpha(.72)}).Style(
		s.Radius(radius), s.BorderWidth(1), s.BorderColor(p.LineStrong),
		s.Shadow(s.BoxShadow{Blur: 28, Y: 10, Color: s.RGBA(0, 0, 0, .28)}),
	)
}

func (v *View) sheet(w float32, fn func()) {
	p := v.pal
	v.backdrop(v.Back)
	w = min(w, v.w)
	bg := p.Base
	if p.Dark {
		bg = s.Hex("#141418")
	}
	ui.Row().Style(
		s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(0), s.Width(w),
		s.Background(bg),
		s.Shadow(s.BoxShadow{X: -8, Blur: 40, Color: s.RGBA(0, 0, 0, .42)}),
		s.Enter(s.X(22), s.Opacity(0)),
		s.Exit(s.X(18), s.Opacity(0)),
		sheetTr,
	).Children(func() {
		ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(p.LineStrong), s.NoShrink(true))
		ui.ScrollView().Style(grow, s.Height(s.Fill), s.MinHeight(0)).Children(func() {
			ui.Column().Style(wide, s.Padding(24, 26), s.Gap(18)).Children(fn)
		})
	})
}

func TabIcon(i int) []byte {
	svg := design.Icon(spaceIcons[i%len(spaceIcons)])
	var b bytes.Buffer
	if png.Encode(&b, svg.Image(72, 72, color.Black)) != nil {
		return nil
	}
	return b.Bytes()
}
