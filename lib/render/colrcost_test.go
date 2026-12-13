package render

import (
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
)

// glyphOf is the glyph face maps r to.
func glyphOf(t *testing.T, face *Typeface, r rune) font.GID {
	t.Helper()
	gid, ok := face.face.NominalGlyph(r)
	if !ok {
		t.Fatalf("the face has no glyph for %U", r)
	}
	return gid
}

// A COLR glyph that never paints the text color renders once for every
// text color; one that paints it renders again for a new color.
func TestColorGlyphsKeyOnTheTextColorOnlyWhenTheyPaintIt(t *testing.T) {
	smiley := loadFixtureFont(t, "color/twemoji_smiley-glyf_colr_1.ttf")
	tests := loadFixtureFont(t, "color/test_glyphs-glyf_colr_1.ttf")
	fg, ok := foregroundGlyph(tests)
	if !ok {
		t.Fatal("the COLR test font has no glyph painting the text color")
	}
	for _, tc := range []struct {
		name     string
		face     *Typeface
		gid      font.GID
		rerender bool
	}{
		{"smiley", smiley, glyphOf(t, smiley, 0x1F601), false},
		{"foreground", tests, fg, true},
	} {
		colorGlyphs.DropAll()
		colorGlyphs.TakeCounts()
		for _, col := range []Color{RGB(240, 240, 240), RGB(200, 30, 30)} {
			if colorRasterOf(GlyphPen{Face: tc.face, GID: tc.gid, Scale: 32.0 / tc.face.upem, X: 10, Y: 40}, col) == nil {
				t.Fatalf("%s: no color raster", tc.name)
			}
		}
		_, misses := colorGlyphs.TakeCounts()
		if want := map[bool]int{false: 1, true: 2}[tc.rerender]; misses != want {
			t.Errorf("%s in two text colors rendered %d times, want %d", tc.name, misses, want)
		}
	}
}

// foregroundGlyph is a glyph of face whose paint graph uses the text
// color.
func foregroundGlyph(face *Typeface) (font.GID, bool) {
	for gid := range font.GID(face.face.NumGlyphs()) {
		if face.colorOf(gid).foreground {
			return gid, true
		}
	}
	return 0, false
}

// Rendering a 48px COLR smiley allocates its raster and little besides:
// the painter reuses its layers and its glyph masks.
func TestRenderingACOLRGlyphAllocatesLittle(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	face := loadFixtureFont(t, "color/twemoji_smiley-glyf_colr_1.ttf")
	gid := glyphOf(t, face, 0x1F601)
	scale := 48 / face.upem
	render := func() {
		if _, _, _, ok := renderCOLR(GlyphPen{Face: face, GID: gid, Scale: scale}, RGB(255, 255, 255)); !ok {
			t.Fatal("the smiley did not render")
		}
	}
	got := testbuild.AllocatedAfter(render, render)
	img, _, _, _ := renderCOLR(GlyphPen{Face: face, GID: gid, Scale: scale}, RGB(255, 255, 255))
	t.Logf("%d allocations, %d bytes a render, raster %d bytes", got.Mallocs, got.Bytes, len(img.Pix))
	if got.Mallocs > 13 {
		t.Errorf("a render allocates %d times, want at most 13", got.Mallocs)
	}
	if limit := uint64(2 * len(img.Pix)); got.Bytes > limit {
		t.Errorf("a render allocates %d bytes, want at most %d, twice its raster", got.Bytes, limit)
	}
}
