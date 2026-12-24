package htmlview

import (
	"context"
	"image"
	"log"
	"math"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/goitalic"

	"github.com/stubbedev/lys/desktop/htmlview/htmlviewtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/onerender"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	"github.com/stubbedev/lys/ui/fontfiles"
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
		if rd.SynthSlant != 0 {
			tf = tf.Oblique()
		}
		ids, xs, ys, _ := d.list.GlyphsOf(i)
		dpr := d.laid.DPR
		for gi, g := range ids {
			cv.DrawGlyph(render.GlyphPen{
				Face: tf, GID: font.GID(g), Scale: rd.Size * dpr / float64(rd.Face.Face.UnitsPerEm()),
				X: (rd.Origin[0] + xs[gi]) * dpr, Y: math.Round((rd.Origin[1] + ys[gi]) * dpr),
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
		if diff := bytesApart(tile, labelDrawn(t, d, tile.Rect.Size())); diff != 0 {
			t.Errorf("at %v device pixels per px %d bytes of the text differ from lys's own drawing of its glyphs", dpr, diff)
		}
	}
}

func bytesApart(a, b *image.RGBA) int {
	diff := 0
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			diff++
		}
	}
	return diff
}

// drawnFonts is a face by family, and one for the clusters no family has.
type drawnFonts struct {
	htmlviewtest.Geist
	families map[string]fontfiles.Face
	fallback fontfiles.Face
}

func (f drawnFonts) Family(name string) ([]fontfiles.Face, error) {
	if face, ok := f.families[name]; ok {
		return []fontfiles.Face{face}, nil
	}
	return f.Geist.Family(name)
}

func (f drawnFonts) Fallback(string) (fontfiles.Face, bool, error) { return f.fallback, true, nil }

func fontFixture(t *testing.T, path ...string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(append([]string{"..", "..", "lib"}, path...)...))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestNoPartOfAGlyphIsCutOff(t *testing.T) {
	files := drawnFonts{
		families: map[string]fontfiles.Face{
			"upright": htmlviewtest.Face(t, fontFixture(t, "render", "testdata", "Cantarell-Regular.ttf")),
			"italic":  htmlviewtest.Face(t, goitalic.TTF),
			"marks":   htmlviewtest.Face(t, fontFixture(t, "third_party", "folio", "font", "fallback", "NotoSans-GreekCyrillic.ttf")),
		},
		fallback: htmlviewtest.Face(t, fontFixture(t, "render", "testdata", "color", "twemoji_smiley-sbix.ttf")),
	}
	for _, tc := range []struct{ name, html string }{
		{"an italic f at the end of its run", `<p style="font-family:italic">fjord f</p>`},
		{"a slanted f", `<p style="font-family:upright;font-style:italic">fjord f</p>`},
		{"marks above and below", `<p style="font-family:marks">` + "\u03b1\u0301\u0306\u0301\u0306 \u03b1\u0323\u0353\u0323</p>"},
		{"an emoji of another font", `<p style="font-family:upright">x` + "\U0001f601</p>"},
	} {
		for _, dpr := range []float64{1, 1.5, 2} {
			host := testHost(t)
			host.Fonts = NewFonts(files, func() Families { return Families{Sans: htmlviewtest.Family, Mono: htmlviewtest.Family} }, log.New(&logtest.Log{}, "", 0))
			html := `<body style="margin:40px;font-size:21px;color:#202020">` + tc.html
			d, err := Prepare(context.Background(), Source{HTML: []byte(html), Look: lightTheme}, host, Viewport{Width: 300, DPR: dpr})
			if err != nil {
				t.Fatal(err)
			}
			tile, err := d.Tile(0)
			if err != nil {
				t.Fatal(err)
			}
			if diff := bytesApart(tile, labelDrawn(t, d, tile.Rect.Size())); diff != 0 {
				t.Errorf("%s at %v device pixels per px: %d bytes differ from its glyphs drawn whole", tc.name, dpr, diff)
			}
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
