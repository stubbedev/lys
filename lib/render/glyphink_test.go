package render

import (
	"testing"

	"golang.org/x/image/font/gofont/goitalic"

	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
)

// drawnBox is the box of the pixels p draws, its pen in the middle of a
// picture 160 pixels wide; empty when it draws none.
func drawnBox(p GlyphPen) Rect {
	const side = 160
	buf := make([]byte, Stride(side)*side)
	cv := New(buf, Stride(side), side, side)
	pen := p
	pen.X, pen.Y = p.X+side/2, p.Y+side/2
	cv.DrawGlyph(pen, RGB(255, 255, 255))
	box := Rect{}
	for i := 3; i < len(buf); i += 4 {
		if buf[i] != 0 {
			box = box.Union(Rect{X: i / 4 % side, Y: i / 4 / side, W: 1, H: 1})
		}
	}
	return box.Shifted(-side/2, -side/2)
}

func TestAGlyphsInkHoldsEveryPixelItDraws(t *testing.T) {
	italic, err := LoadFont(goitalic.TTF)
	if err != nil {
		t.Fatal(err)
	}
	for name, upright := range map[string]*Typeface{
		"outlines":        loadFixtureFont(t, "Cantarell-Regular.ttf"),
		"italic outlines": italic,
		"a variable font": loadFixtureFont(t, "Quicksand-VF.ttf"),
		"COLR layers":     loadFixtureFont(t, "color/twemoji_smiley-glyf_colr_1.ttf"),
		"SVG documents":   loadFixtureFont(t, "color/twemoji_smiley-picosvg.ttf"),
		"bitmaps":         loadFixtureFont(t, "color/twemoji_smiley-sbix.ttf"),
	} {
		for _, tf := range []*Typeface{upright, upright.Oblique()} {
			for _, px := range []float64{11, 33.5} {
				scale, drawn := px/tf.upem, 0
				for gid := range font.GID(min(200, tf.face.NumGlyphs())) {
					painted := drawnBox(GlyphPen{Face: tf, GID: gid, Scale: scale})
					if painted.Empty() {
						continue
					}
					drawn++
					ink, ok := tf.GlyphInk(gid)
					held := Insets{2, 2, 2, 2}.Grow(Affine{A: scale, D: -scale}.MapBounds(ink))
					if !ok || painted.Intersect(held) != painted {
						t.Errorf("%s, slant %.2f, at %v px: glyph %d draws %+v, more than 2 pixels outside its ink (%+v, known %v)", name, tf.slant, px, gid, painted, held, ok)
					}
				}
				if drawn == 0 {
					t.Errorf("%s draws no glyph", name)
				}
			}
		}
	}
}

func TestAGlyphThatDrawsNothingHasNoInk(t *testing.T) {
	tf := loadFixtureFont(t, "Cantarell-Regular.ttf")
	if ink, ok := tf.GlyphInk(glyphOf(t, tf, ' ')); !ok || !ink.Empty() {
		t.Errorf("a space's ink is %+v, known %v, want none", ink, ok)
	}
}

func TestTheInkOverhangHoldsAColorGlyph(t *testing.T) {
	for _, file := range []string{"glyf_colr_1", "picosvg", "sbix"} {
		s := loadFixtureFont(t, "color/twemoji_smiley-"+file+".ttf").Shape("\U0001f601", 40)
		const x, baseline, w, h = 60, 90, 200, 160
		painted := paintedBox(t, s, x, baseline, w, h)
		reach, ok := s.InkOverhang()
		line := Rect{X: x, Y: baseline - int(s.Ascent()), W: int(s.Advance()) + 1, H: s.LineHeight() + 1}
		if painted.Empty() || !ok || painted.Intersect(reach.Grow(line)) != painted {
			t.Errorf("the %s smiley painted %+v, outside its line box %+v grown by %+v (known %v)", file, painted, line, reach, ok)
		}
	}
}
