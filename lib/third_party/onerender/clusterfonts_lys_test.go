package onerender

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render/fonttest"
	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

func recoded(t *testing.T, name string, glyphs map[rune]rune) []byte {
	t.Helper()
	data, err := fonttest.Recoded(fontFixture(t, name), glyphs)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// systemFiles answers for clusters with the font files it maps them to, and
// notes the clusters it was asked for.
type systemFiles struct {
	files map[string][]byte
	asked []string
}

func (s *systemFiles) Family(string) []*SystemFace { return nil }

func (s *systemFiles) Fallback(cluster string) *SystemFace {
	s.asked = append(s.asked, cluster)
	data, ok := s.files[cluster]
	if !ok {
		return nil
	}
	return &SystemFace{Open: func() ([]byte, error) { return data, nil }}
}

// textRun is a painted glyph run: its text, the file it is drawn with and
// whether the file has every glyph of it.
type textRun struct {
	text  string
	file  *byte
	whole bool
}

func paintedRuns(t *testing.T, html string, fonts *Fonts) []textRun {
	t.Helper()
	doc, err := onehtml.Parse(strings.NewReader("<!DOCTYPE html><meta charset=utf-8>" + html))
	if err != nil {
		t.Fatal(err)
	}
	p := NewPage(Options{Width: 1000, Height: 100, Fonts: fonts})
	if err := p.LoadDocument(doc); err != nil {
		t.Fatal(err)
	}
	var l DisplayList
	if err := p.Paint(&l, PaintOptions{}); err != nil {
		t.Fatal(err)
	}
	var out []textRun
	for i := range l.Len() {
		if l.Item(i).Kind != ItemGlyphRun {
			continue
		}
		rd := l.RunOf(i)
		ids, _, _, _ := l.GlyphsOf(i)
		out = append(out, textRun{rd.Text, &rd.Face.file.data[0], !slices.Contains(ids, 0)})
	}
	return out
}

func listFonts(t *testing.T, sys SystemFonts, list ...[]byte) *Fonts {
	t.Helper()
	fonts := NewFonts()
	for _, data := range list {
		if err := fonts.AddFace(data, FaceOptions{Family: "list"}); err != nil {
			t.Fatal(err)
		}
	}
	fonts.SetGeneric("serif", "list")
	fonts.SetSystemFonts(sys)
	return fonts
}

func TestALetterAndItsMarksAreDrawnFromOneFontThatHasBoth(t *testing.T) {
	letters := fontFixture(t, "Cantarell-Regular.ttf")
	marks := fontFixture(t, "Quicksand-VF.ttf")
	const accented = "l\u0306"
	for _, html := range []string{accented + " \u0142", "\u0142 " + accented} {
		sys := &systemFiles{files: map[string][]byte{accented: marks}}
		runs := paintedRuns(t, html, listFonts(t, sys, letters))
		found := 0
		for _, r := range runs {
			if !strings.Contains(r.text, accented) {
				continue
			}
			found++
			if r.file != &marks[0] || !r.whole {
				t.Errorf("%q in %q is drawn with the marks' font %v, every glyph in it %v", accented, html, r.file == &marks[0], r.whole)
			}
		}
		if found != 1 {
			t.Errorf("%q is drawn in %d runs, want one: %+v", accented, found, runs)
		}
		if !slices.Equal(sys.asked, []string{accented}) {
			t.Errorf("the system was asked for %q, want the accented letter alone, once", sys.asked)
		}
	}
}

func TestAMarkTheFontDrawsComposedStaysInIt(t *testing.T) {
	letters := fontFixture(t, "Cantarell-Regular.ttf")
	sys := &systemFiles{}
	runs := paintedRuns(t, "cafe\u0301", listFonts(t, sys, letters))
	if len(runs) != 1 || runs[0].file != &letters[0] || !runs[0].whole {
		t.Errorf("a letter the font has composed is drawn as %+v, want one run of the font", runs)
	}
	if len(sys.asked) != 0 {
		t.Errorf("the system was asked for %q", sys.asked)
	}
}

func TestAFontThatDrawsAClusterNoBetterIsNotKept(t *testing.T) {
	letters := fontFixture(t, "Cantarell-Regular.ttf")
	const accented = "Z\u0351"
	for name, file := range map[string][]byte{
		"the mark alone":   recoded(t, "Quicksand-VF.ttf", map[rune]rune{'\u0351': '\u0306'}),
		"the letter alone": fontFixture(t, "Quicksand-VF.ttf"),
	} {
		sys := &systemFiles{files: map[string][]byte{accented: file}}
		fonts := listFonts(t, sys, letters)
		for range 2 {
			runs := paintedRuns(t, accented, fonts)
			if len(runs) != 1 || runs[0].file != &letters[0] {
				t.Errorf("beside a font with %s the letter is drawn as %+v, want it in the font of the list", name, runs)
			}
		}
		if len(sys.asked) != 1 || len(fonts.sysFB) != 0 {
			t.Errorf("the system was asked %d times and gave %d fonts with %s, want once and none kept", len(sys.asked), len(fonts.sysFB), name)
		}
	}
}
