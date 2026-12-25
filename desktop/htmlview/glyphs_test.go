package htmlview

import (
	"image"
	"math"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/onerender"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
)

func labelDrawn(t *testing.T, d *Document, size image.Point) *image.RGBA {
	t.Helper()
	data := make([]byte, size.X*size.Y*4)
	cv := render.New(data, size.X*4, size.X, size.Y)
	cv.ClearDevice(render.Rect{W: size.X, H: size.Y}, render.RGB(d.colours.paper.R, d.colours.paper.G, d.colours.paper.B))
	runs := 0
	for i := range d.list.Len() {
		if d.list.Item(i).Kind != onerender.ItemGlyphRun {
			continue
		}
		runs++
		rd := d.list.RunOf(i)
		tf, err := rd.Face.Typeface()
		if err != nil {
			t.Fatal(err)
		}
		c := rd.Color
		col := render.RGBA(uint8(math.Round(float64(c.R*255))), uint8(math.Round(float64(c.G*255))), uint8(math.Round(float64(c.B*255))), uint8(math.Round(float64(c.A*255))))
		ids, xs, _, _ := d.list.GlyphsOf(i)
		dpr := d.laid.DPR
		for gi, g := range ids {
			cv.DrawGlyph(render.GlyphPen{
				Face: tf, GID: font.GID(g), Scale: rd.Size * dpr / float64(rd.Face.Face.UnitsPerEm()),
				X: (rd.Origin[0] + xs[gi]) * dpr, Y: math.Round(rd.Origin[1] * dpr),
			}, col)
		}
	}
	if runs == 0 {
		t.Fatal("the document painted no glyph runs")
	}
	img := image.NewRGBA(image.Rect(0, 0, size.X, size.Y))
	for i := 0; i < len(img.Pix); i += 4 {
		px := render.ColorFromBytes(data[i : i+4]).Straight()
		copy(img.Pix[i:i+4], px[:])
	}
	return img
}

func TestTextIsDrawnAsLysDrawsALabelsText(t *testing.T) {
	for _, dpr := range []float64{1, 1.5, 2} {
		d := prepare(t, `<body style="margin:0"><p style="margin:3px 0 0 1.3px;font:15px sans-serif;color:#202020">Hamburgefonstiv, quick brown fox</p>`, nil, Viewport{Width: 300, DPR: dpr})
		tile, err := d.Tile(0)
		if err != nil {
			t.Fatal(err)
		}
		want := labelDrawn(t, d, tile.Rect.Size())
		diff := 0
		for i := range tile.Pix {
			if tile.Pix[i] != want.Pix[i] {
				diff++
			}
		}
		if diff != 0 {
			t.Errorf("at %v device pixels per px %d bytes of the text differ from lys's own drawing of its glyphs", dpr, diff)
		}
	}
}

func hasInk(t *testing.T, text, family string) bool {
	t.Helper()
	d := prepare(t, `<body style="margin:0"><pre style="margin:0;font:15px `+family+`">`+text+`</pre>`, nil, Viewport{Width: 300, DPR: 1.5})
	tile, err := d.Tile(0)
	if err != nil {
		t.Fatal(err)
	}
	paper := d.colours.paper.nrgba()
	for i := 0; i < len(tile.Pix); i += 4 {
		if tile.Pix[i] != paper.R || tile.Pix[i+1] != paper.G || tile.Pix[i+2] != paper.B {
			return true
		}
	}
	return false
}

func TestOnlyACharacterThatShowsIsDrawnWhereTheFontHasNoGlyph(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		ink        bool
	}{
		{"tabs", "&#9;&#9;", false},
		{"empty lines", " \n\n\n ", false},
		{"empty lines ended by CRLF", " \r\n\r\n ", false},
		{"a right-to-left line's end", `<span dir="rtl">` + "&#x200F; \n</span>", false},
		{"a word joiner and a direction mark", "&#x2060;&#x200E;", false},
		{"an unassigned character", "&#x0378;", true},
		{"a letter", "a", true},
	} {
		for _, family := range []string{sansSerif, serif, monospace} {
			if got := hasInk(t, tc.text, family); got != tc.ink {
				t.Errorf("%s in %s draws something %v, want %v", tc.name, family, got, tc.ink)
			}
		}
	}
}
