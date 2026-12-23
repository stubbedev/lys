package render

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestDrawingLinksNoLegacyCharset(t *testing.T) {
	for _, pkg := range []string{
		"github.com/stubbedev/lys/lib/render",
		"github.com/stubbedev/lys/splash/cmd/lys-splash",
		"github.com/stubbedev/lys/wm/cmd/lys-wm",
	} {
		deps := testbuild.Dependencies(t, pkg)
		if !slices.Contains(deps, "github.com/stubbedev/lys/lib/third_party/oksvg") {
			t.Errorf("%s does not link the SVG reader: the check below proves nothing", pkg)
		}
		for _, dep := range deps {
			if strings.HasPrefix(dep, "golang.org/x/text/encoding") {
				t.Errorf("%s links %s", pkg, dep)
			}
		}
	}
}

func TestAnSVGInAnotherCharsetIsRefusedByName(t *testing.T) {
	const doc = `<?xml version="1.0" encoding="%"?><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4 4"><rect width="4" height="4" fill="#f00"/></svg>`
	in := func(charset string) []byte { return []byte(strings.Replace(doc, "%", charset, 1)) }
	for _, charset := range []string{"UTF-8", "utf-8"} {
		icon, err := LoadSVG(in(charset), 4, 4)
		if err != nil {
			t.Errorf("an SVG declared as %s: %v", charset, err)
		} else if got := icon.Image().RGBAAt(2, 2); got != (color.RGBA{R: 0xff, A: 0xff}) {
			t.Errorf("an SVG declared as %s draws %v, want red", charset, got)
		}
	}
	for _, charset := range []string{"Shift_JIS", "ISO-8859-1", "nonsense"} {
		if _, err := LoadSVG(in(charset), 4, 4); err == nil || !strings.Contains(err.Error(), charset) {
			t.Errorf("an SVG declared as %s: %v, want an error naming the charset", charset, err)
		}
	}
}
