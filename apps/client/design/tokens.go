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
	Base, Layer, Ink, Muted, Line s.Color
	Dark                          bool
}

var Light = Palette{s.Hex("#FFFFFF"), s.Hex("#F7F7F5"), s.Hex("#17181A"), s.Hex("#696B70"), s.Hex("#E5E5E3"), false}
var Dark = Palette{s.Hex("#0A0A0B"), s.Hex("#141416"), s.Hex("#EEEEF0"), s.Hex("#A2A2AB"), s.Hex("#29292C"), true}

const (
	Caption = 12
	Body    = 15
	Title   = 32
	Grid    = 8
	TurnFPS = 120
)

var Papers = []model.ReadingSurface{model.SurfacePurePaper, model.SurfaceSoftIvory, model.SurfaceQuietSlate, model.SurfaceTrueNight}
var Presets = []model.TypographyPreset{model.PresetClassicSerif, model.PresetModernSans, model.PresetVertical}
var Colors = []string{"amber", "sage", "rose", "sky", "ink"}

func Paper(id model.ReadingSurface) Palette {
	v := reader.SurfaceFor(id)
	return Palette{s.Hex(v.Background), s.Hex(v.GlassTint), s.Hex(v.PrimaryInk), s.Hex(v.SecondaryInk), s.Hex(v.Hairline), id == model.SurfaceTrueNight || id == model.SurfaceQuietSlate}
}

func Spring() reader.Spring { return reader.NewSpring(0, 1) }

func Ambient(b model.Book) s.Color {
	c, err := s.ParseHex(b.AmbientColor)
	if err != nil {
		return Light.Muted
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
		{Color: c.Alpha(.16)}, {Color: c.Alpha(.065), At: .56}, {Color: c.Alpha(0), At: 1},
	}}
}
