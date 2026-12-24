package onerender

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goitalic"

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

// systemFiles answers for clusters and for families with the font files it maps
// them to, and notes the clusters it was asked for.
type systemFiles struct {
	files    map[string][]byte
	families map[string][]byte
	generic  string
	asked    []string
	listed   [][]string
}

func (s *systemFiles) Family(name string) []*SystemFace {
	if data, ok := s.families[name]; ok {
		return []*SystemFace{regularFace(data)}
	}
	return nil
}

func (s *systemFiles) Fallback(cluster string) *SystemFace {
	s.asked = append(s.asked, cluster)
	if data, ok := s.files[cluster]; ok {
		return regularFace(data)
	}
	return nil
}

func regularFace(data []byte) *SystemFace {
	return &SystemFace{FaceOptions: FaceOptions{Weight: 400, Stretch: 100}, Open: func() ([]byte, error) { return data, nil }}
}

func (s *systemFiles) Default(families []string) string {
	s.listed = append(s.listed, families)
	return s.generic
}

// textRun is a painted glyph run: its text, the file it is drawn with and
// whether the file has every glyph of it.
type textRun struct {
	text  string
	file  *byte
	whole bool
}

func paintedList(t *testing.T, html string, fonts *Fonts) *DisplayList {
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
	return &l
}

func paintedRuns(t *testing.T, html string, fonts *Fonts) []textRun {
	t.Helper()
	l := paintedList(t, html, fonts)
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
		sys := &systemFiles{generic: "serif", files: map[string][]byte{accented: marks}}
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
	sys := &systemFiles{generic: "serif"}
	runs := paintedRuns(t, "cafe\u0301", listFonts(t, sys, letters))
	if len(runs) != 1 || runs[0].file != &letters[0] || !runs[0].whole {
		t.Errorf("a letter the font has composed is drawn as %+v, want one run of the font", runs)
	}
	if len(sys.asked) != 0 {
		t.Errorf("the system was asked for %q", sys.asked)
	}
}

func TestTextOfNoInstalledFamilyIsDrawnWithTheDefaultTheHostNames(t *testing.T) {
	files := map[string][]byte{"serif": fontFixture(t, "Cantarell-Regular.ttf"), "sans-serif": fontFixture(t, "Quicksand-VF.ttf"), "monospace": goitalic.TTF}
	for generic, want := range files {
		sys := &systemFiles{generic: generic}
		fonts := NewFonts()
		for keyword, data := range files {
			if err := fonts.AddFace(data, FaceOptions{Family: "the " + keyword}); err != nil {
				t.Fatal(err)
			}
			fonts.SetGeneric(keyword, "the "+keyword)
		}
		fonts.SetSystemFonts(sys)
		runs := paintedRuns(t, `<p style="font-family:'No Such Family'">a`, fonts)
		if len(runs) != 1 || runs[0].file != &want[0] {
			t.Errorf("with %s the default the text is drawn as %+v", generic, runs)
		}
		if !slices.ContainsFunc(sys.listed, func(l []string) bool { return slices.Equal(l, []string{"No Such Family"}) }) {
			t.Errorf("the host was asked the default for %q, want the one family", sys.listed)
		}
	}
}

func TestAnAliasStandsInOnlyForAFamilyNothingAnswersTo(t *testing.T) {
	aliased, installed := fontFixture(t, "Cantarell-Regular.ttf"), fontFixture(t, "Quicksand-VF.ttf")
	for _, tc := range []struct {
		name string
		sys  *systemFiles
		add  bool
		want []byte
	}{
		{"nowhere", &systemFiles{}, false, aliased},
		{"installed", &systemFiles{families: map[string][]byte{"other ui": installed}}, false, installed},
		{"registered", &systemFiles{}, true, installed},
	} {
		tc.sys.generic = "serif"
		fonts := listFonts(t, tc.sys, goitalic.TTF)
		if err := fonts.AddFace(aliased, FaceOptions{Family: "own ui"}); err != nil {
			t.Fatal(err)
		}
		if tc.add {
			if err := fonts.AddFace(installed, FaceOptions{Family: "Other UI"}); err != nil {
				t.Fatal(err)
			}
		}
		fonts.SetAlias("Other UI", "Own UI")
		runs := paintedRuns(t, `<p style="font-family:'Other UI'">a`, fonts)
		if len(runs) != 1 || runs[0].file != &tc.want[0] {
			t.Errorf("a family with an alias, itself %s, is drawn as %+v", tc.name, runs)
		}
	}
}

func TestAFontThatDrawsAClusterNoBetterIsNotKept(t *testing.T) {
	letters := fontFixture(t, "Cantarell-Regular.ttf")
	const accented = "Z\u0351"
	for name, file := range map[string][]byte{
		"the mark alone":   recoded(t, "Quicksand-VF.ttf", map[rune]rune{'\u0351': '\u0306'}),
		"the letter alone": fontFixture(t, "Quicksand-VF.ttf"),
	} {
		sys := &systemFiles{generic: "serif", files: map[string][]byte{accented: file}}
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

func TestAnEmojiIsDrawnInTheFormItAsksForWhateverComesBeforeIt(t *testing.T) {
	const (
		star  = "\u2726"
		grin  = "\U0001f601"
		smile = "\u263a"
	)
	symbols := recoded(t, "Cantarell-Regular.ttf", map[rune]rune{'\u2726': 'x', '\U0001f601': 'o', '\u263a': 'c'})
	emoji := fontFixture(t, "color/twemoji_smiley-sbix.ttf")
	drawnWith := map[string][]byte{
		star:             symbols,
		grin:             emoji,
		smile:            symbols,
		grin + "\ufe0e":  symbols,
		smile + "\ufe0e": symbols,
		smile + "\ufe0f": emoji,
	}
	clusters := slices.Sorted(maps.Keys(drawnWith))
	for _, first := range clusters {
		for _, second := range clusters {
			fonts := listFonts(t, &systemFiles{generic: "serif", files: drawnWith}, fontFixture(t, "Cantarell-Regular.ttf"))
			runs := paintedRuns(t, "<span>"+first+"</span> <b style=\"font-weight:400\">"+second+"</b>", fonts)
			for i, cluster := range []string{first, second} {
				at := slices.IndexFunc(runs[i:], func(r textRun) bool { return strings.TrimSpace(r.text) == cluster })
				if at < 0 {
					t.Errorf("%+q beside %+q is drawn in no run of its own: %+v", cluster, first+second, runs)
					continue
				}
				if want := drawnWith[cluster]; runs[i+at].file != &want[0] {
					t.Errorf("%+q in %+q is drawn in the other font", cluster, first+" "+second)
				}
			}
		}
	}
}

func TestAnEmojiWithNoEmojiFontIsDrawnAsText(t *testing.T) {
	const grin = "\U0001f601"
	symbols := recoded(t, "Cantarell-Regular.ttf", map[rune]rune{'\U0001f601': 'o'})
	runs := paintedRuns(t, grin, listFonts(t, &systemFiles{generic: "serif"}, fontFixture(t, "Cantarell-Regular.ttf"), symbols))
	if len(runs) != 1 || !runs[0].whole {
		t.Errorf("an emoji only a text font has is drawn as %+v, want its glyph there", runs)
	}
}

func TestAnEmojiFontTheStyleNamesDrawsASmileThatIsTextByDefault(t *testing.T) {
	const smile = "\u263a"
	symbols := recoded(t, "Cantarell-Regular.ttf", map[rune]rune{'\u263a': 'c'})
	emoji := fontFixture(t, "color/twemoji_smiley-sbix.ttf")
	for _, c := range []struct {
		family, cluster string
		want            []byte
	}{
		{"list, emoji", smile, emoji},
		{"list, emoji", smile + "\ufe0e", symbols},
		{"list", smile, symbols},
	} {
		fonts := listFonts(t, &systemFiles{generic: "serif", files: map[string][]byte{smile: symbols, smile + "\ufe0e": symbols}}, fontFixture(t, "Cantarell-Regular.ttf"))
		if err := fonts.AddFace(emoji, FaceOptions{Family: "emoji"}); err != nil {
			t.Fatal(err)
		}
		runs := paintedRuns(t, `<p style="font-family:`+c.family+`">`+c.cluster+`</p>`, fonts)
		if len(runs) != 1 || runs[0].file != &c.want[0] {
			t.Errorf("%+q in %q is drawn in the other font: %+v", c.cluster, c.family, runs)
		}
	}
}
