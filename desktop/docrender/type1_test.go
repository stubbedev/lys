package docrender

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/folio/raster"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font/cff"
	ot "github.com/stubbedev/lys/lib/third_party/typesetting/font/opentype"

	"github.com/stubbedev/lys/desktop/dochelper"
	. "github.com/stubbedev/lys/desktop/docrender/specimentest"
)

// standardSubrs are Subrs 0 to 3 as the Type 1 format fixes them (flex
// end, flex start, flex point and hint replacement's fallback), then a
// subroutine drawing a line and one replacing hints.
var standardSubrs = [][]byte{
	Charstring(N(3), N(0), CallOtherSubr, Pop, Pop, SetCurrentPoint, Return),
	Charstring(N(0), N(1), CallOtherSubr, Return),
	Charstring(N(0), N(2), CallOtherSubr, Return),
	Charstring(Return),
	Charstring(N(100), N(0), RLineTo, Return),
	Charstring(N(0), N(50), HStem, N(500), N(60), VStem, Return),
}

// testType1 is a Type 1 font of a glyph for each thing a charstring
// draws with: lines, each kind of curve, a subroutine, flex, hint
// replacement, an accented character, div and sbw, and a small capital
// listed before the capital it is suffixed after.
func testType1(lenIV int) Type1 {
	return Type1{
		FontName: "TestSans-Bold", FamilyName: "Test Sans", FullName: "Test Sans Bold", Weight: "Bold",
		Subrs: standardSubrs,
		LenIV: lenIV,
		Glyphs: []Glyph{
			{Name: "A.sc", Charstring: Charstring(N(0), N(400), HSBW, N(0), N(0), RMoveTo, N(1), N(1), RLineTo, ClosePath, EndChar)},
			{Name: "A", Charstring: Charstring(N(50), N(600), HSBW, N(0), N(0), RMoveTo, N(250), N(700), RLineTo, N(250), N(-700), RLineTo, ClosePath, EndChar)},
			{Name: ".notdef", Charstring: Charstring(N(0), N(500), HSBW, EndChar)},
			{Name: "O", Charstring: Charstring(N(40), N(700), HSBW, N(300), VMoveTo, N(150), N(100), N(150), N(150), VHCurveTo,
				N(150), N(100), N(-150), N(-150), HVCurveTo, N(10), N(-10), N(20), N(-20), N(-30), N(-140), RRCurveTo,
				N(-50), HLineTo, N(20), VLineTo, N(5), HMoveTo, N(1), N(1), RLineTo, ClosePath, EndChar)},
			{Name: "B", Charstring: Charstring(N(0), N(500), HSBW, N(10), N(10), RMoveTo, N(4), CallSubr, N(0), N(100), RLineTo, ClosePath, EndChar)},
			{Name: "C", Charstring: Charstring(N(0), N(500), HSBW, N(0), N(0), RMoveTo, N(1), CallSubr,
				N(100), N(0), RMoveTo, N(2), CallSubr,
				N(10), N(20), RMoveTo, N(2), CallSubr, N(30), N(40), RMoveTo, N(2), CallSubr, N(60), N(-20), RMoveTo, N(2), CallSubr,
				N(10), N(-20), RMoveTo, N(2), CallSubr, N(30), N(-40), RMoveTo, N(2), CallSubr, N(60), N(20), RMoveTo, N(2), CallSubr,
				N(50), N(300), N(0), N(0), CallSubr, N(0), N(100), RLineTo, ClosePath, EndChar)},
			{Name: "D", Charstring: Charstring(N(0), N(500), HSBW, N(0), N(0), RMoveTo, N(5), N(1), N(3), CallOtherSubr, Pop, CallSubr, N(200), N(0), RLineTo, ClosePath, EndChar)},
			{Name: "acute", Charstring: Charstring(N(150), N(300), HSBW, N(0), N(750), RMoveTo, N(100), N(100), RLineTo, N(50), N(-50), RLineTo, ClosePath, EndChar)},
			{Name: "Aacute", Charstring: Charstring(N(50), N(600), HSBW, N(150), N(120), N(100), N(65), N(194), Seac)},
			{Name: "E", Charstring: Charstring(N(0), N(700), N(2), Div, HSBW, N(0), N(0), RMoveTo, N(700), N(2), Div, N(0), RLineTo, ClosePath, EndChar)},
			{Name: "F", Charstring: Charstring(N(20), N(30), N(400), N(0), SBW, N(0), N(0), RMoveTo, N(0), N(100), RLineTo, ClosePath, EndChar)},
		},
	}
}

// The outlines of testType1's glyphs as the OpenType font draws them,
// each subpath closed back to its start.
var testType1Outlines = map[string]string{
	"A":      "M50,0 L300,700 L550,0 L50,0",
	"O":      "M40,300 C40,450 140,600 290,600 C440,600 540,450 540,300 C550,290 570,270 540,130 L490,130 L490,150 L40,300 M495,150 L496,151 L495,150",
	"B":      "M10,10 L110,10 L110,110 L10,10",
	"C":      "M0,0 C110,20 140,60 200,40 C210,20 240,-20 300,0 L300,100 L0,0",
	"D":      "M0,0 L200,0 L0,0",
	"Aacute": "M50,0 L300,700 L550,0 L50,0 M170,850 L270,950 L320,900 L170,850",
	"E":      "M0,0 L350,0 L0,0",
	"F":      "M20,30 L20,130 L20,30",
}

// glyphOutline is the outline of glyph gid of face, as
// testType1Outlines writes it.
func glyphOutline(face *font.Face, gid font.GID) string {
	o, ok := face.GlyphDataOutline(gid)
	if !ok {
		return "no outline"
	}
	return segmentsText(o.Segments)
}

// segmentsText is segs as testType1Outlines writes an outline.
func segmentsText(segs []ot.Segment) string {
	var s []string
	for _, seg := range segs {
		op := map[ot.SegmentOp]string{ot.SegmentOpMoveTo: "M", ot.SegmentOpLineTo: "L", ot.SegmentOpQuadTo: "Q", ot.SegmentOpCubeTo: "C"}[seg.Op]
		var pts []string
		for _, p := range seg.ArgsSlice() {
			pts = append(pts, fmt.Sprintf("%g,%g", p.X, p.Y))
		}
		s = append(s, op+strings.Join(pts, " "))
	}
	return strings.Join(s, " ")
}

// A segment walked after a closed subpath with no move first starts a
// subpath where the close left the current point, the subpath's start,
// as the walked path draws it; Type 2 would draw it on from the last
// point.
func TestASegmentAfterACloseStartsWhereTheCloseLeftThePoint(t *testing.T) {
	var p raster.Path
	p.MoveTo(10, 10)
	p.LineTo(110, 10)
	p.LineTo(110, 110)
	p.Close()
	p.LineTo(10, 110)
	p.Close()
	w := type2Writer{m: affine{a: 1, d: 1}, box: emptyExtent(), width: 500}
	p.Walk(&w)
	glyphs := []type1Glyph{{name: notdef, charstring: type2Endchar(0), box: emptyExtent()}, {name: "x", charstring: w.finish(), advance: 500, box: w.box}}
	c, err := cff.Parse(cffOf("Test", glyphs))
	if err != nil {
		t.Fatal(err)
	}
	segs, _, err := c.LoadGlyph(1)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := segmentsText(segs), "M10,10 L110,10 L110,110 L10,10 M10,10 L10,110 L10,10"; got != want {
		t.Errorf("the path draws %s, want %s", got, want)
	}
}

// testText is what the tests set in a Type 1 font: a character for
// each of testType1's glyphs but .notdef, acute and A.sc.
const testText = "AOBCDÁEF"

// type1Face is the face the OpenType font openType1 makes of data for
// text.
func type1Face(t *testing.T, data []byte, text string) *font.Face {
	t.Helper()
	otf, err := openType1(data, text)
	if err != nil {
		t.Fatal(err)
	}
	face, err := font.ParseTTF(bytes.NewReader(otf))
	if err != nil {
		t.Fatalf("the OpenType font of a Type 1 font does not parse: %v", err)
	}
	return face
}

// A Type 1 font, as a PFB or a PFA, its charstrings encrypted with
// leading bytes or stored in the clear, reads as an OpenType font
// drawing each glyph as the Type 1 interpreter does: lines and every
// kind of curve and move, subroutines, flex as its two curves, hint
// replacement drawing nothing, an accented character as its base and
// its accent moved by seac, div, and sbw's side bearing point. Each
// character reaches the glyph its name says, a plain name before a
// suffixed one, its advance the glyph's width; .notdef is glyph 0, and
// the face is named by its FontInfo.
func TestAType1FontReadsAsTheOpenTypeFontItDraws(t *testing.T) {
	runes := map[string]rune{"A": 'A', "O": 'O', "B": 'B', "C": 'C', "D": 'D', "Aacute": 'Á', "E": 'E', "F": 'F'}
	advances := map[string]float32{"A": 600, "O": 700, "Aacute": 600, "E": 350, "F": 400}
	for name, data := range map[string][]byte{"PFB": testType1(4).PFB(), "PFA": testType1(4).PFA(), "PFA of lenIV 0": testType1(0).PFA(), "PFB in the clear": testType1(-1).PFB()} {
		face := type1Face(t, data, testText)
		if d := face.Describe(); d.Family != "Test Sans" || face.StyleName() != "Bold" {
			t.Errorf("%s: the face is %q %q, want Test Sans Bold", name, d.Family, face.StyleName())
		}
		if got := face.GlyphName(0); got != ".notdef" {
			t.Errorf("%s: glyph 0 is %q, want .notdef", name, got)
		}
		for glyph, want := range testType1Outlines {
			gid, ok := face.NominalGlyph(runes[glyph])
			if !ok {
				t.Errorf("%s: %q reaches no glyph", name, runes[glyph])
				continue
			}
			if got := face.GlyphName(gid); got != glyph {
				t.Errorf("%s: %q reaches %s, want %s", name, runes[glyph], got, glyph)
			}
			if got := glyphOutline(face, gid); got != want {
				t.Errorf("%s: %s draws\n%s\nwant\n%s", name, glyph, got, want)
			}
			if want, ok := advances[glyph]; ok && face.HorizontalAdvance(gid) != want {
				t.Errorf("%s: %s advances %v, want %v", name, glyph, face.HorizontalAdvance(gid), want)
			}
		}
	}
}

// A font whose FontMatrix draws on another em is drawn on the
// OpenType font's em of 1000, and a glyph its name does not say is
// reached from the code its built-in encoding gives it.
func TestAType1FontIsDrawnThroughItsMatrixAndEncoding(t *testing.T) {
	f := Type1{
		FontName: "Odd", FamilyName: "Odd", FullName: "Odd", Weight: "Medium", LenIV: 4,
		Matrix:   [6]float64{0.002, 0, 0, 0.002, 0, 0},
		Encoding: map[int]string{65: "gl1"},
		Glyphs: []Glyph{
			{Name: ".notdef", Charstring: Charstring(N(0), N(250), HSBW, EndChar)},
			{Name: "gl1", Charstring: Charstring(N(10), N(300), HSBW, N(0), N(0), RMoveTo, N(100), N(200), RLineTo, ClosePath, EndChar)},
		},
	}
	face := type1Face(t, f.PFB(), "A")
	gid, ok := face.NominalGlyph('A')
	if !ok || face.GlyphName(gid) != "gl1" {
		t.Fatalf("'A' reaches glyph %d (%v), want gl1 from the encoding", gid, ok)
	}
	if got, want := glyphOutline(face, gid), "M20,0 L220,400 L20,0"; got != want {
		t.Errorf("gl1 draws %s, want %s", got, want)
	}
	if got := face.HorizontalAdvance(gid); got != 600 {
		t.Errorf("gl1 advances %v, want 600", got)
	}
	if face.StyleName() != "Medium" {
		t.Errorf("a font whose full name is its family is styled %q, want its weight", face.StyleName())
	}
}

// The OpenType font of a text holds .notdef and the glyphs of its
// characters alone, each once: a glyph no character of the text reaches
// is never drawn, so one past the em's operands does not fail the font.
func TestAType1FontReadsAsTheGlyphsOfItsText(t *testing.T) {
	f := testType1(4)
	f.Glyphs = append(f.Glyphs, Glyph{Name: "Z", Charstring: Charstring(N(0), N(300), HSBW, N(0), N(0), RMoveTo, N(20000), N(0), RLineTo, N(20000), N(0), RLineTo, EndChar)})
	face := type1Face(t, f.PFB(), "ABBA")
	if n := face.NumGlyphs(); n != 3 {
		t.Errorf("the font of ABBA holds %d glyphs, want .notdef, A and B", n)
	}
	for r, want := range map[rune]bool{'A': true, 'B': true, 'O': false, 'Z': false} {
		if _, ok := face.NominalGlyph(r); ok != want {
			t.Errorf("the font of ABBA reaches a glyph for %q: %v, want %v", r, ok, want)
		}
	}
	if _, err := openType1(f.PFB(), "Z"); !errors.Is(err, errType1) {
		t.Errorf("a glyph reaching 20000 units reads as %v, want %v", err, errType1)
	}
}

// Glyphs whose outlines, each as long as the interpreter lets one be,
// come to more than type1MaxCharstrings fail the font; the same glyphs
// for a shorter text read.
func TestAType1FontOfOutlinesTooLongFails(t *testing.T) {
	subrs := slices.Clone(standardSubrs)
	for k := len(subrs); k < 12; k++ {
		calls := make([]Token, 0, 17)
		for range 8 {
			calls = append(calls, N(k+1), CallSubr)
		}
		subrs = append(subrs, Charstring(append(calls, Return)...))
	}
	subrs = append(subrs, Charstring(N(200), N(0), RLineTo, N(-200), N(0), RLineTo, Return))
	f := Type1{FontName: "Long", FamilyName: "Long", LenIV: 4, Subrs: subrs, Glyphs: []Glyph{{Name: ".notdef", Charstring: Charstring(N(0), N(500), HSBW, EndChar)}}}
	var text []rune
	for r := rune(0x4e00); r < 0x4e00+120; r++ {
		text = append(text, r)
		f.Glyphs = append(f.Glyphs, Glyph{Name: fmt.Sprintf("uni%04X", r), Charstring: Charstring(N(0), N(1000), HSBW, N(0), N(0), RMoveTo, N(6), CallSubr, ClosePath, EndChar)})
	}
	if _, err := openType1(f.PFB(), string(text)); !errors.Is(err, errType1) {
		t.Errorf("120 glyphs of the longest outlines read as %v, want %v", err, errType1)
	}
	if _, err := openType1(f.PFB(), string(text[:10])); err != nil {
		t.Errorf("10 glyphs of the longest outlines read as %v", err)
	}
}

// A file that begins as a Type 1 font and holds no encrypted part, or
// no charstrings, is no font: the specimen says it is damaged.
func TestAType1FontWithoutItsProgramIsDamaged(t *testing.T) {
	noGlyphs := testType1(4)
	noGlyphs.Glyphs = nil
	for name, data := range map[string][]byte{
		"cut.pfa":      []byte("%!PS-AdobeFont-1.0: Cut 001.000\n/FontName /Cut def\n"),
		"noglyphs.pfb": noGlyphs.PFB(),
	} {
		if _, _, err := openFont(t, name, data); !errors.Is(err, dochelper.ErrDamaged) {
			t.Errorf("opening %s = %v, want %v", name, err, dochelper.ErrDamaged)
		}
	}
}

// A Type 1 font opens as its specimen, as a PFB and a PFA, its family
// heading its one page and its sample set in it; so does a Mac
// suitcase of fonts, a page for each.
func TestAType1FontAndASuitcaseOpenAsTheirSpecimens(t *testing.T) {
	for name, data := range map[string][]byte{"Test.pfb": testType1(4).PFB(), "Test.pfa": testType1(4).PFA()} {
		r, info, err := openFont(t, name, data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		page := specimenOf(t, r).pages[0]
		if info.Pages() != 1 || page.rows[0].text != "Test Sans" || page.rows[1].face.Family() != "Test Sans" {
			t.Errorf("%s opens as %d pages headed %q, sample set in %s", name, info.Pages(), page.rows[0].text, page.rows[1].face.Family())
		}
	}
	r, info, err := openFont(t, "Fonts.dfont", Dfont(fixtureFont(t, "render", "Cantarell-Regular.ttf"), fixtureFont(t, "render", "Quicksand-VF.ttf")))
	if err != nil {
		t.Fatal(err)
	}
	if info.Pages() != 6 || info.Outline[0].Title != "Cantarell Regular" || info.Outline[1].Title != "Quicksand Light" {
		t.Errorf("a suitcase of Cantarell and Quicksand opens as %d pages, outlined %+v", info.Pages(), info.Outline)
	}
	_ = r
}

// FuzzType1 holds openType1 to any bytes a Type 1 font begins with:
// it reads them or fails, never panics or hangs, and what it reads
// parses as an OpenType font every glyph of which draws.
func FuzzType1(f *testing.F) {
	f.Add(testType1(4).PFB())
	f.Add(testType1(4).PFA())
	f.Add(testType1(-1).PFB())
	f.Fuzz(func(t *testing.T, data []byte) {
		otf, err := openType1(data, testText)
		if err != nil {
			return
		}
		face, err := font.ParseTTF(bytes.NewReader(otf))
		if err != nil {
			t.Fatalf("the OpenType font of a Type 1 font does not parse: %v", err)
		}
		for gid := range face.NumGlyphs() {
			if _, ok := face.GlyphDataOutline(font.GID(gid)); !ok {
				t.Fatalf("glyph %d draws no outline", gid)
			}
		}
	})
}
