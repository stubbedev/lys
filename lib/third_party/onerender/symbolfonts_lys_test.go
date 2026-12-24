package onerender

import (
	"slices"
	"testing"
)

// symbolFixtures are a font with the pictures the text of symbol fonts is
// drawn as, one with the letters and private use characters it is written
// with, and one with neither.
func symbolFixtures(t *testing.T) (pictures, letters, bare []byte) {
	t.Helper()
	pictures = recoded(t, "Cantarell-Regular.ttf", map[rune]rune{'•': 'a', '→': 'b', '✓': 'c', '☺': 'd', '▪': 'e', ' ': ' '})
	letters = recoded(t, "Quicksand-VF.ttf", map[rune]rune{
		'J': 'J', '·': 'a', 'à': 'b', 'ü': 'c', '§': 'd', ' ': ' ', '\uf0b7': 'f', '\uf0e0': 'g', '\uf0fc': 'h', '\uf04a': 'i',
	})
	return pictures, letters, recoded(t, "Cantarell-Regular.ttf", map[rune]rune{'x': 'x'})
}

func TestTextInASymbolFontNotInstalledIsDrawnAsItsPictures(t *testing.T) {
	pictures, letters, bare := symbolFixtures(t)
	const (
		asLetters  = "with the letters' font"
		asPictures = "with the pictures' font"
		asBox      = "as a box"
	)
	for _, tc := range []struct{ html, want string }{
		{`<font face="Wingdings">J à § ü</font>`, asPictures},
		{`<p style="font-family:Wingdings">&#xF04A; &#xF0E0; &#xF0FC;`, asPictures},
		{`<p style="font-family:'WINGDINGS',serif">J`, asPictures},
		{`<p style="font-family:Symbol">· &#xF0B7;`, asPictures},
		{`<p style="font-family:Symbol;font-variant:small-caps">·`, asPictures},
		{`<p style="font-family:'No Such Family',Symbol">·`, asPictures},
		{`<p>J à § ü`, asLetters},
		{`<p style="font-family:Letters">J`, asLetters},
		{`<p style="font-family:Letters">&#xF04A;`, asLetters},
		{`<p style="font-family:Letters,Wingdings">J`, asLetters},
		{`<p style="font-family:Bare,Wingdings">&#xF04A;`, asPictures},
		{`<p style="font-family:'No Such Family'">&#xF04A;`, asBox},
	} {
		sys := &systemFiles{generic: "sans-serif", families: map[string][]byte{
			"letters": letters,
			"bare":    bare,
		}}
		fonts := listFonts(t, sys, bare)
		for _, other := range []struct {
			family string
			data   []byte
		}{{"other letters", letters}, {"other pictures", pictures}} {
			if err := fonts.AddFace(other.data, FaceOptions{Family: other.family}); err != nil {
				t.Fatal(err)
			}
		}
		runs := slices.DeleteFunc(paintedRuns(t, tc.html, fonts), func(r textRun) bool { return r.text == " " })
		if len(runs) == 0 {
			t.Errorf("%s draws nothing", tc.html)
		}
		for _, r := range runs {
			got := asBox
			switch {
			case r.whole && r.file == &letters[0]:
				got = asLetters
			case r.whole && r.file == &pictures[0]:
				got = asPictures
			}
			if got != tc.want {
				t.Errorf("%q of %s is drawn %s, want %s", r.text, tc.html, got, tc.want)
			}
		}
	}
}

func TestAnInstalledSymbolFontDrawsWhatItHas(t *testing.T) {
	pictures, letters, _ := symbolFixtures(t)
	installed := recoded(t, "Quicksand-VF.ttf", map[rune]rune{'\uf04a': 'J'})
	sys := &systemFiles{generic: "serif", families: map[string][]byte{"wingdings": installed}}
	fonts := listFonts(t, sys, letters)
	if err := fonts.AddFace(pictures, FaceOptions{Family: "other"}); err != nil {
		t.Fatal(err)
	}
	runs := paintedRuns(t, `<p style="font-family:Wingdings">J&#xF04A;à`, fonts)
	if len(runs) != 2 || runs[0].file != &installed[0] || !runs[0].whole || runs[1].file != &pictures[0] || !runs[1].whole {
		t.Errorf("the smileys the font has and the arrow it lacks are drawn as %+v", runs)
	}
}

func TestTheSystemIsAskedForThePictureAndForNoPrivateUseCharacter(t *testing.T) {
	pictures, _, bare := symbolFixtures(t)
	sys := &systemFiles{generic: "serif", files: map[string][]byte{"→": pictures}}
	runs := paintedRuns(t, `<p>&#xF04A; <span style="font-family:Wingdings">à</span>`, listFonts(t, sys, bare))
	if !slices.Equal(sys.asked, []string{"→"}) {
		t.Errorf("the system was asked for %+q, want the arrow alone", sys.asked)
	}
	if last := runs[len(runs)-1]; last.file != &pictures[0] || !last.whole {
		t.Errorf("the arrow is drawn as %+v", last)
	}
}
