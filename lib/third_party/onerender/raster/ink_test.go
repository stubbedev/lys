package raster_test

import (
	"image"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goitalic"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"github.com/stubbedev/lys/lib/third_party/onerender"
	"github.com/stubbedev/lys/lib/third_party/onerender/raster"
)

// paintedRun is html's first glyph run as a page set in Go's italic paints
// it, ready to be drawn into another list.
func paintedRun(t *testing.T, html string) onerender.GlyphRunSpec {
	t.Helper()
	fonts := onerender.NewFonts()
	if err := fonts.AddFace(goitalic.TTF, onerender.FaceOptions{Family: "italic"}); err != nil {
		t.Fatal(err)
	}
	fonts.SetGeneric("serif", "italic")
	doc, err := onehtml.Parse(strings.NewReader("<!DOCTYPE html>" + html))
	if err != nil {
		t.Fatal(err)
	}
	p := onerender.NewPage(onerender.Options{Width: 300, Height: 300, Fonts: fonts})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	var l onerender.DisplayList
	if err := p.Paint(&l, onerender.PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	for i := range l.Len() {
		if l.Item(i).Kind == onerender.ItemGlyphRun {
			rd := l.RunOf(i)
			ids, xs, ys, _ := l.GlyphsOf(i)
			return onerender.GlyphRunSpec{Face: rd.Face, Size: rd.Size, Color: rd.Color, Glyphs: ids, X: xs, Y: ys}
		}
	}
	t.Fatalf("%q paints no text", html)
	return onerender.GlyphRunSpec{}
}

// third is a third of the side of a picture turned draws, and far puts a
// glyph outside its middle third.
const (
	third = 120
	far   = 150
)

// turned is a list that draws s about the middle of a picture, turned by m,
// and where the list says the run reaches.
func turned(t *testing.T, s onerender.GlyphRunSpec, m onerender.Matrix) (*onerender.DisplayList, onerender.Rect) {
	t.Helper()
	m[4], m[5] = 1.5*third, 1.5*third
	var l onerender.DisplayList
	if err := l.PushTransform(1, m); err != nil {
		t.Fatal(err)
	}
	if err := l.DrawGlyphRun(2, s); err != nil {
		t.Fatal(err)
	}
	if err := l.PopTransform(); err != nil {
		t.Fatal(err)
	}
	return &l, l.Item(1).Root
}

func rendered(t *testing.T, l *onerender.DisplayList) *image.NRGBA {
	t.Helper()
	img, err := raster.Render(l, 3*third, 3*third, raster.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// amongFarGlyphs is s with its first glyph again far off on either side, so
// that nothing within reach of s bounds what is drawn of it.
func amongFarGlyphs(s onerender.GlyphRunSpec) onerender.GlyphRunSpec {
	s.Glyphs = append(slices.Clone(s.Glyphs), s.Glyphs[0], s.Glyphs[0])
	s.X = append(slices.Clone(s.X), -far, far)
	s.Y = append(slices.Clone(s.Y), -far, far)
	return s
}

func TestARunIsDrawnWholeWithinItsBounds(t *testing.T) {
	upright := onerender.Matrix{1, 0, 0, 1, 0, 0}
	for _, tc := range []struct {
		name string
		turn onerender.Matrix
		set  func(*onerender.GlyphRunSpec)
	}{
		{"as it stands", upright, func(*onerender.GlyphRunSpec) {}},
		{"turned a quarter", onerender.Matrix{0, 1, -1, 0, 0, 0}, func(*onerender.GlyphRunSpec) {}},
		{"turned over", onerender.Matrix{-1, 0, 0, -1, 0, 0}, func(*onerender.GlyphRunSpec) {}},
		{"as a blurred shadow", upright, func(s *onerender.GlyphRunSpec) { s.Blur = 6 }},
		{"in a large synthesised bold", upright, func(s *onerender.GlyphRunSpec) { s.SynthBold, s.Size, s.Y = true, 110, []float64{40, 40} }},
		{"leaning far to the right", upright, func(s *onerender.GlyphRunSpec) { s.SynthSlant = 0.6 }},
		{"leaning to the left", upright, func(s *onerender.GlyphRunSpec) { s.SynthSlant = -0.6 }},
		{"with a mark above it", upright, func(s *onerender.GlyphRunSpec) { s.Y = []float64{0, -30} }},
	} {
		s := paintedRun(t, `<p style="font-size:40px">fj</p>`)
		tc.set(&s)
		alone, bounds := turned(t, s, tc.turn)
		among, _ := turned(t, amongFarGlyphs(s), tc.turn)
		got, want := rendered(t, alone), rendered(t, among)
		paper := want.NRGBAAt(third, third)
		inked, cut, outside := 0, 0, 0
		for y := third; y < 2*third; y++ {
			for x := third; x < 2*third; x++ {
				w := want.NRGBAAt(x, y)
				if w != got.NRGBAAt(x, y) {
					cut++
				}
				if w == paper {
					continue
				}
				inked++
				if fx, fy := float64(x), float64(y); fx < bounds.X || fy < bounds.Y || fx+1 > bounds.X+bounds.W || fy+1 > bounds.Y+bounds.H {
					outside++
				}
			}
		}
		if inked == 0 || cut != 0 || outside != 0 {
			t.Errorf("a run %s: of its %d pixels %d are cut off and %d lie outside the bounds %+v", tc.name, inked, cut, outside, bounds)
		}
	}
}
