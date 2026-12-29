package design

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestKubaiIconsParseCleanly(t *testing.T) {
	check := func(group, name, raw string) {
		t.Helper()
		svg, err := ui.ParseSVG([]byte(raw))
		if err != nil {
			t.Fatalf("%s/%s: parse error: %v", group, name, err)
		}
		if u := svg.Unsupported(); len(u) > 0 {
			t.Errorf("%s/%s: unsupported SVG features: %v", group, name, u)
		}
	}
	for k, v := range kubaiOutlineSVG {
		check("outline", k, v)
	}
	for pk, m := range kubaiLineDuoSVG {
		for k, v := range m {
			check("line-duo/"+pk, k, v)
		}
	}
	for pk, m := range kubaiSolidTintSVG {
		for k, v := range m {
			check("solid-tint/"+pk, k, v)
		}
	}
	for pk, m := range kubaiDuotoneSVG {
		for k, v := range m {
			check("duotone/"+pk, k, v)
		}
	}
	for k, v := range kubaiLayeredColorSVG {
		check("layered-color", k, v)
	}
	for k, v := range kubaiLayeredSoftSVG {
		check("layered-soft", k, v)
	}
}
