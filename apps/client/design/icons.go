// Package design owns client chrome and icons.
//
// Icon geometry is generated from Kubai Icons v3.11.1 (https://icons.kubai.design/, MIT License).
package design

import (
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// IconStyle selects which Kubai Icons aesthetic family the client renders.
type IconStyle int

const (
	IconOutline   IconStyle = iota // 24-grid monochrome rounded line
	IconLineDuo                    // 24-grid two-tone line (primary + derived soft accent)
	IconSolidTint                  // 24-grid crisp stroke + soft tinted interior fill
	IconDuotone                    // 16-grid solid two-tone (Kubai Duotone)
	IconLayered                    // Signature Kubai Layered 3D landmarks + crisp line controls
)

// IconTone classifies the semantic contrast level of an icon slot.
type IconTone uint8

const (
	ToneMuted IconTone = iota
	ToneInk
	ToneAccent
	ToneInverted
)

var (
	iconMu    sync.RWMutex
	iconCache = map[string]*ui.SVG{}
)

func parseCached(cacheKey, raw string) *ui.SVG {
	iconMu.RLock()
	svg := iconCache[cacheKey]
	iconMu.RUnlock()
	if svg != nil {
		return svg
	}
	parsed := ui.MustParseSVG([]byte(raw))
	iconMu.Lock()
	iconCache[cacheKey] = parsed
	iconMu.Unlock()
	return parsed
}

// Icon returns a cached monochrome Kubai Line SVG by its canonical web name.
func Icon(name string) *ui.SVG {
	raw, ok := kubaiOutlineSVG[name]
	if !ok {
		raw = kubaiOutlineSVG["book-open"]
	}
	return parseCached("outline:"+name, raw)
}

func paletteKey(dark bool, tone IconTone) string {
	prefix := "l-"
	if dark {
		prefix = "d-"
	}
	switch tone {
	case ToneAccent:
		return prefix + "accent"
	case ToneInk:
		return prefix + "ink"
	default:
		return prefix + "muted"
	}
}

// ClassifyTone maps a UI color against the active Palette into an IconTone.
func ClassifyTone(p Palette, c s.Color) IconTone {
	switch c {
	case p.Base:
		return ToneInverted
	case p.Accent, p.AccentInk:
		return ToneAccent
	case p.Ink:
		return ToneInk
	default:
		return ToneMuted
	}
}

// StyledIcon returns the cached Kubai SVG for (style, name, size, tone, dark).
// When multicolor is true, callers should paint it with ui.Image (preserving its own colors);
// when false, callers should paint it with ui.Icon tinted to the slot's text color.
func StyledIcon(style IconStyle, name string, size float32, tone IconTone, dark bool) (svg *ui.SVG, multicolor bool) {
	if tone == ToneInverted || style == IconOutline {
		return Icon(name), false
	}

	pk := paletteKey(dark, tone)
	switch style {
	case IconLineDuo:
		if raw, ok := kubaiLineDuoSVG[pk][name]; ok {
			return parseCached("lineduo:"+pk+":"+name, raw), true
		}
	case IconSolidTint:
		if raw, ok := kubaiSolidTintSVG[pk][name]; ok {
			return parseCached("solidtint:"+pk+":"+name, raw), true
		}
	case IconDuotone:
		if raw, ok := kubaiDuotoneSVG[pk][name]; ok {
			return parseCached("duotone:"+pk+":"+name, raw), true
		}
		// Directional 1-stroke glyphs fall back to monochrome line stroke.
		return Icon(name), false
	case IconLayered:
		// Use signature Kubai Layered icons on focal landmarks (navigation spine, folders,
		// headers, empty states, theme toggle) while keeping tiny inline controls crisp line.
		if size >= 16 {
			// In dark mode, full Color layered icons stay vibrant and legible against #101012;
			// in light mode, muted/inactive landmarks use Kubai's Soft variant.
			if tone == ToneMuted && !dark {
				if raw, ok := kubaiLayeredSoftSVG[name]; ok {
					return parseCached("layered-soft:"+name, raw), true
				}
			}
			if raw, ok := kubaiLayeredColorSVG[name]; ok {
				return parseCached("layered-color:"+name, raw), true
			}
		}
		if raw, ok := kubaiLineDuoSVG[pk][name]; ok {
			return parseCached("lineduo:"+pk+":"+name, raw), true
		}
	}
	return Icon(name), false
}

// LayeredFrames returns the cached hover animation keyframes for a Kubai Layered icon.
func LayeredFrames(name string, soft bool) []*ui.SVG {
	src := kubaiLayeredColorFrames
	prefix := "lf-c:"
	if soft {
		src = kubaiLayeredSoftFrames
		prefix = "lf-s:"
	}
	raws, ok := src[name]
	if !ok || len(raws) == 0 {
		return nil
	}
	out := make([]*ui.SVG, len(raws))
	for i, raw := range raws {
		out[i] = parseCached(prefix+name+":"+string(rune('0'+i)), raw)
	}
	return out
}
