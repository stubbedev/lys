package onerender

import (
	"bytes"
	"encoding/binary"
	"maps"
	"slices"
	"strings"
	"testing"

	"recursiveai.org/go/onefont"
)

// reaxed is Quicksand, whose one axis is wght, with that axis made tag, from
// lo over def to hi.
func reaxed(t *testing.T, tag string, lo, def, hi int32) []byte {
	t.Helper()
	font := fontFixture(t, "Quicksand-VF.ttf")
	record := bytes.Index(font, binary.BigEndian.AppendUint32([]byte("wght"), 300<<16))
	if record < 0 {
		t.Fatal("Quicksand has no wght axis from 300")
	}
	copy(font[record:], tag)
	for i, v := range []int32{lo, def, hi} {
		if _, err := binary.Encode(font[record+4+4*i:], binary.BigEndian, v<<16); err != nil {
			t.Fatal(err)
		}
	}
	return font
}

// drawnText is how a run's text is drawn: the axis values of its face, and
// what is synthesised on top.
type drawnText struct {
	axes  map[string]float32
	bold  bool
	slant bool
}

func drawnTexts(t *testing.T, html string, fonts *Fonts) map[string]drawnText {
	t.Helper()
	l := paintedList(t, html, fonts)
	out := map[string]drawnText{}
	for i := range l.Len() {
		if l.Item(i).Kind != ItemGlyphRun {
			continue
		}
		rd := l.RunOf(i)
		d := drawnText{axes: map[string]float32{}, bold: rd.SynthBold, slant: rd.SynthSlant != 0}
		if in, ok := rd.Face.inst.(*onefont.Instance); ok {
			for _, v := range in.Variations() {
				d.axes[v.Tag.String()] = v.Value
			}
		}
		out[strings.TrimSpace(rd.Text)] = d
	}
	return out
}

func TestAnInstalledFontIsDrawnAtTheAxisValuesAskedFor(t *testing.T) {
	const weights = `<p style="font-weight:300">light</p><p>regular</p><p style="font-weight:700">bold</p><p style="font-weight:900">black</p><p style="font-weight:100">thin</p>`
	const slopes = `<p>upright</p><p style="font-style:italic">italic</p><p style="font-style:oblique 5deg">oblique</p>`
	wght := func(v float32) drawnText { return drawnText{axes: map[string]float32{"wght": v}} }
	slnt := func(v float32) drawnText { return drawnText{axes: map[string]float32{"slnt": v}} }
	for _, tc := range []struct {
		name string
		font []byte
		opts FaceOptions
		html string
		want map[string]drawnText
	}{
		{"weights of a variable font", fontFixture(t, "Quicksand-VF.ttf"), FaceOptions{}, weights, map[string]drawnText{
			"light": wght(300), "regular": wght(400), "bold": wght(700), "black": wght(700), "thin": wght(300),
		}},
		{"weights of a variable font that stops short of bold", reaxed(t, "wght", 100, 100, 500), FaceOptions{}, weights, map[string]drawnText{
			"light": wght(300), "regular": wght(400), "bold": {axes: map[string]float32{"wght": 500}, bold: true}, "black": {axes: map[string]float32{"wght": 500}, bold: true}, "thin": wght(100),
		}},
		{"weights of a variable font registered at one", fontFixture(t, "Quicksand-VF.ttf"), FaceOptions{Weight: 500}, weights, map[string]drawnText{
			"light": wght(500), "regular": wght(500), "bold": {axes: map[string]float32{"wght": 500}, bold: true}, "black": {axes: map[string]float32{"wght": 500}, bold: true}, "thin": wght(500),
		}},
		{"weights of a font without axes", fontFixture(t, "Cantarell-Regular.ttf"), FaceOptions{}, weights, map[string]drawnText{
			"light": {}, "regular": {}, "bold": {bold: true}, "black": {bold: true}, "thin": {},
		}},
		{"widths", reaxed(t, "wdth", 75, 100, 125), FaceOptions{}, `<p>normal</p><p style="font-stretch:80%">narrow</p><p style="font-stretch:200%">wide</p>`, map[string]drawnText{
			"normal": {axes: map[string]float32{"wdth": 100}}, "narrow": {axes: map[string]float32{"wdth": 80}}, "wide": {axes: map[string]float32{"wdth": 125}},
		}},
		{"slopes of a slnt axis", reaxed(t, "slnt", -10, 0, 0), FaceOptions{}, slopes, map[string]drawnText{
			"upright": slnt(0), "italic": slnt(-10), "oblique": slnt(-5),
		}},
		{"slopes of an ital axis", reaxed(t, "ital", 0, 0, 1), FaceOptions{}, slopes, map[string]drawnText{
			"upright": {}, "italic": {axes: map[string]float32{"ital": 1}}, "oblique": {axes: map[string]float32{"ital": 1}},
		}},
	} {
		tc.opts.Family = "list"
		fonts := NewFonts()
		if err := fonts.AddFace(tc.font, tc.opts); err != nil {
			t.Fatal(err)
		}
		fonts.SetGeneric("serif", "list")
		got := drawnTexts(t, tc.html, fonts)
		for text, want := range tc.want {
			if g := got[text]; !maps.Equal(g.axes, want.axes) || g.bold != want.bold || g.slant != want.slant {
				t.Errorf("%s: %s text is drawn as %+v, want %+v", tc.name, text, g, want)
			}
		}
	}
}

func TestAFallbackFontIsDrawnAtTheWeightAskedFor(t *testing.T) {
	const sign = "\u2726"
	variable := recoded(t, "Quicksand-VF.ttf", map[rune]rune{'\u2726': 'x'})
	fonts := listFonts(t, &systemFiles{files: map[string][]byte{sign: variable}}, fontFixture(t, "Cantarell-Regular.ttf"))
	for weight, want := range map[string]float32{"400": 400, "700": 700} {
		got := drawnTexts(t, `<p style="font-weight:`+weight+`">`+sign+`</p>`, fonts)[sign]
		if got.axes["wght"] != want || got.bold {
			t.Errorf("a sign of a fallback font at %s is drawn as %+v", weight, got)
		}
	}
}

func TestAnInstalledFamilyOfOneVariableFontHasEveryWeightOfIt(t *testing.T) {
	const page = `<p style="font-family:Desk">text<b>bold</b><i style="font-weight:950">black</i></p>`
	sys := &installed{}
	sys.families = map[string][]*SystemFace{"desk": {sys.face("variable", fontFixture(t, "Quicksand-VF.ttf"), FaceOptions{Weight: 300})}}
	fonts := NewFonts()
	fonts.SetSystemFonts(sys)
	got := drawnTexts(t, page, fonts)
	for text, want := range map[string]drawnText{
		"text":  {axes: map[string]float32{"wght": 400}},
		"bold":  {axes: map[string]float32{"wght": 700}},
		"black": {axes: map[string]float32{"wght": 700}, slant: true},
	} {
		if g := got[text]; !maps.Equal(g.axes, want.axes) || g.bold != want.bold || g.slant != want.slant {
			t.Errorf("%s text is drawn as %+v, want %+v", text, g, want)
		}
	}
	if !slices.Equal(sys.opened, []string{"variable"}) {
		t.Errorf("three weights opened %q, want the one file once", sys.opened)
	}
}
