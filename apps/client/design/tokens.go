// Package design owns client chrome. Reading inks and metrics belong to the book engine.
package design

import (
	"runtime"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/reader"
)

type Palette struct {
	Base       s.Color // Main canvas background
	Chrome     s.Color // Sidebar & topbar background
	Layer      s.Color // Card / panel surface
	Elevated   s.Color // Raised pills / inputs / hover chips
	Active     s.Color // Active navigation / selected row
	Ink        s.Color // Primary text
	Muted      s.Color // Secondary text
	Subtle     s.Color // Tertiary text
	Line       s.Color // Hairline border
	LineStrong s.Color // Strong hairline border
	Accent     s.Color // Electric focus blue
	AccentInk  s.Color // High-contrast blue text
	Crimson    s.Color // Editorial newspaper kicker red
	Gold       s.Color // Monocle contrast rail gold
	Green      s.Color // Live status green
	Danger     s.Color // Destructive red
	Dark       bool
}

var Light = Palette{
	Base:       s.Hex("#FFFFFF"),
	Chrome:     s.Hex("#F2F1EC"),
	Layer:      s.Hex("#F7F6F2"),
	Elevated:   s.Hex("#ECEAE4"),
	Active:     s.Hex("#E3E1DA"),
	Ink:        s.Hex("#161618"),
	Muted:      s.Hex("#5E5D59"),
	Subtle:     s.Hex("#8B8984"),
	Line:       s.RGBA(22, 22, 24, .075),
	LineStrong: s.RGBA(22, 22, 24, .14),
	Accent:     s.Hex("#0070F3"),
	AccentInk:  s.Hex("#0060D6"),
	Crimson:    s.Hex("#B91C1C"),
	Gold:       s.Hex("#D9A441"),
	Green:      s.Hex("#1F8A4C"),
	Danger:     s.Hex("#C8322A"),
	Dark:       false,
}

var Dark = Palette{
	Base:       s.Hex("#16161A"),
	Chrome:     s.Hex("#101012"),
	Layer:      s.Hex("#1C1C22"),
	Elevated:   s.Hex("#24242C"),
	Active:     s.Hex("#2C2C35"),
	Ink:        s.Hex("#F3F3F5"),
	Muted:      s.Hex("#9A9AA4"),
	Subtle:     s.Hex("#6C6C76"),
	Line:       s.RGBA(255, 255, 255, .075),
	LineStrong: s.RGBA(255, 255, 255, .15),
	Accent:     s.Hex("#3898FF"),
	AccentInk:  s.Hex("#58B2FF"),
	Crimson:    s.Hex("#EF5350"),
	Gold:       s.Hex("#E5B54D"),
	Green:      s.Hex("#4CD963"),
	Danger:     s.Hex("#FF453A"),
	Dark:       true,
}

const (
	Caption = 12
	Body    = 14
	Title   = 26
	Grid    = 8
	TurnFPS = 120
)

var Papers = []model.ReadingSurface{model.SurfacePurePaper, model.SurfaceSoftIvory, model.SurfaceQuietSlate, model.SurfaceTrueNight}
var Presets = []model.TypographyPreset{model.PresetClassicSerif, model.PresetModernSans, model.PresetVertical}
var Colors = []string{"amber", "sage", "rose", "sky", "ink"}

func Paper(id model.ReadingSurface) Palette {
	v := reader.SurfaceFor(id)
	dark := id == model.SurfaceTrueNight || id == model.SurfaceQuietSlate
	p := Light
	if dark {
		p = Dark
	}
	p.Base = s.Hex(v.Background)
	p.Layer = s.Hex(v.GlassTint)
	p.Ink = s.Hex(v.PrimaryInk)
	p.Muted = s.Hex(v.SecondaryInk)
	p.Line = s.Hex(v.Hairline)
	p.Dark = dark
	return p
}

func Spring() reader.Spring { return reader.NewSpring(0, 1) }

func Ambient(b model.Book) s.Color {
	c, err := s.ParseHex(b.AmbientColor)
	if err != nil {
		return s.Hex("#5B8A82")
	}
	return c
}

// MyGo takes one family, then uses platform fallback for unavailable glyphs.
func Font(list string) string {
	choices := strings.Split(list, ", ")
	switch runtime.GOOS {
	case "windows":
		if len(choices) > 2 {
			return choices[len(choices)-2]
		}
	case "android", "linux":
		for _, name := range choices {
			if strings.HasPrefix(name, "Noto") || strings.HasPrefix(name, "Liberation") {
				return name
			}
		}
		return choices[len(choices)-1]
	}
	return choices[0]
}

var Serif = Font(reader.Preset(model.PresetClassicSerif).FontFamilyCJK)
var Roman = Font(reader.Preset(model.PresetClassicSerif).FontFamilyLatin)

func Wash(c s.Color, x, y, radius float32) ui.RadialGradient {
	return ui.RadialGradient{Center: ui.Point{X: x, Y: y}, Radius: radius, Stops: []ui.GradientStop{
		{Color: c.Alpha(.28)}, {Color: c.Alpha(.10), At: .52}, {Color: c.Alpha(0), At: 1},
	}}
}
