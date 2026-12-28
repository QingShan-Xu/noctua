// Package reader lays out BookIR chapters in logical pixels. Text ranges are
// half-open and count Unicode code points in ChapterText, even in vertical mode.
package reader

import "github.com/heartleo/zlib/core/model"

// Surface holds sRGB colors. GlassTint includes alpha. Multiply inks are
// composited with the text layer on dark surfaces so black stays black.
type Surface struct {
	ID                                                        model.ReadingSurface
	Background, PrimaryInk, SecondaryInk, Hairline, GlassTint string
	Multiply                                                  map[string]string
}

func palette(amber, sage, rose, sky, ink string) map[string]string {
	return map[string]string{"amber": amber, "sage": sage, "rose": rose, "sky": sky, "ink": ink}
}

// SurfaceFor returns a fresh palette so local overrides cannot affect other readers.
func SurfaceFor(id model.ReadingSurface) Surface {
	switch id {
	case model.SurfaceSoftIvory:
		return Surface{id, "#F5F1E8", "#23201B", "#756D61", "#D9D2C3", "#F5F1E8DC",
			palette("#FFE099", "#CBE4BE", "#FAC8C5", "#C6E3F8", "#D3D1C9")}
	case model.SurfaceQuietSlate:
		return Surface{id, "#252629", "#CFCFD4", "#A1A3AC", "#424347", "#303135DC",
			palette("#FFE093", "#B6ECB9", "#FFB1BF", "#ADE0FF", "#C9CBD7")}
	case model.SurfaceTrueNight:
		return Surface{id, "#000000", "#C4C4C8", "#96969E", "#29292D", "#141417DB",
			palette("#FFE5A4", "#BCEBC2", "#FFBEC8", "#B8E2FF", "#CDCEDA")}
	case model.SurfaceEInk:
		return Surface{id, "#FFFFFF", "#000000", "#000000", "#000000", "#FFFFFFFF",
			palette("#000000", "#000000", "#000000", "#000000", "#000000")}
	default:
		return Surface{model.SurfacePurePaper, "#FDFDFB", "#1A1A1A", "#6C6D70", "#E3E3DE", "#FDFDFBD9",
			palette("#FFE8A2", "#D4EAC9", "#FFD1D6", "#CDE9FF", "#DCDDE1")}
	}
}

// Preset returns editable settings. LineHeight is a multiplier. Margins and
// paragraph spacing are logical pixels, and the first-line indent is in em.
func Preset(id model.TypographyPreset) model.ReaderPreferences {
	p := model.DefaultReaderPreferences()
	p.FontFamilyCJK = "Songti SC, Source Han Serif SC, Noto Serif CJK SC, SimSun, serif"
	p.FontFamilyLatin = "Times New Roman, Liberation Serif, serif"
	p.FontFamilyMono = "Menlo, Consolas, monospace"
	p.OverridePublisherCSS = true
	switch id {
	case model.PresetModernSans:
		p.Preset = id
		p.FontFamilyCJK = "PingFang SC, Source Han Sans SC, Noto Sans CJK SC, Microsoft YaHei, sans-serif"
		p.FontFamilyLatin = "Helvetica Neue, Arial, sans-serif"
		p.FontSize, p.LineHeight, p.ParagraphIndentEm = 17, 1.7, 0
		p.ParagraphSpacing = 14
	case model.PresetVertical:
		p.Preset, p.PageMode, p.Surface = id, model.PageModeVertical, model.SurfaceSoftIvory
		p.FontFamilyCJK = "Songti TC, Source Han Serif TC, Noto Serif CJK TC, PMingLiU, serif"
		p.FontSize, p.LineHeight, p.ParagraphIndentEm = 20, 1.85, 1
		p.ParagraphSpacing = 8
	}
	return p
}

func preferences(p model.ReaderPreferences) model.ReaderPreferences {
	d := Preset(p.Preset)
	if p == (model.ReaderPreferences{}) {
		return d
	}
	if p.FontFamilyCJK == "" {
		p.FontFamilyCJK = d.FontFamilyCJK
		if p.PageMode == model.PageModeVertical {
			p.FontFamilyCJK = Preset(model.PresetVertical).FontFamilyCJK
		}
	}
	if p.FontFamilyLatin == "" {
		p.FontFamilyLatin = d.FontFamilyLatin
	}
	if p.FontFamilyMono == "" {
		p.FontFamilyMono = d.FontFamilyMono
	}
	if p.PageMode == "" {
		p.PageMode = d.PageMode
	}
	if p.Surface == "" {
		p.Surface = d.Surface
	}
	if p.Surface == model.SurfaceEInk {
		p.PageTurn = model.PageTurnNone
	}
	if p.FontSize <= 0 {
		p.FontSize = d.FontSize
	}
	if p.LineHeight < 1 {
		p.LineHeight = d.LineHeight
	}
	return p
}
