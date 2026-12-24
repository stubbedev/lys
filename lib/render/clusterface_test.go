package render

import (
	"slices"
	"strings"
	"testing"
)

// drawnFaces are faces that have glyphs for the characters of a string
// each, a leading '*' marking one with colour glyphs and a leading '+' one
// the text names.
type drawnFaces []string

func (f drawnFaces) Len() int { return len(f) }

func (f drawnFaces) Covers(i int, r rune) bool {
	return strings.ContainsRune(strings.TrimLeft(f[i], "+*"), r)
}

func (f drawnFaces) Color(i int) bool { return strings.HasPrefix(strings.TrimPrefix(f[i], "+"), "*") }

func (f drawnFaces) Named(i int) bool { return strings.HasPrefix(f[i], "+") }

func TestTheFaceThatDrawsAClusterWholeGoesFirst(t *testing.T) {
	for _, c := range []struct {
		name    string
		faces   drawnFaces
		cluster string
		face    int
		whole   bool
	}{
		{"a letter in both", drawnFaces{"ab", "ab"}, "b", 0, true},
		{"a letter in the second", drawnFaces{"ab", "abc"}, "c", 1, true},
		{"a letter in none", drawnFaces{"ab", "abc"}, "d", 0, false},
		{"a mark the first lacks", drawnFaces{"Z", "Z\u0351"}, "Z\u0351", 1, true},
		{"two marks, each in another face", drawnFaces{"Z", "Z\u0351", "Z\u0351\u0353"}, "Z\u0351\u0353", 2, true},
		{"a mark only a face without the letter has", drawnFaces{"Z", "\u0351"}, "Z\u0351", 0, false},
		{"a letter only a later face has, its mark in none", drawnFaces{"Z", "x"}, "x\u0353", 1, false},
		{"a mark the first draws composed", drawnFaces{"e\u00e9", "e\u0301"}, "e\u0301", 0, true},
		{"a mark the first draws composed in part", drawnFaces{"e\u00e9", "e\u0301\u0353"}, "e\u0301\u0353", 1, true},
		{"a selector no face has a glyph for", drawnFaces{"\u2764"}, "\u2764\ufe0e", 0, true},
		{"a keycap whose digit the text font has", drawnFaces{"1", "*1\u20e3"}, "1\ufe0f\u20e3", 1, true},
		{"a heart that wants emoji", drawnFaces{"\u2764", "*\u2764"}, "\u2764\ufe0f", 1, true},
		{"a heart that wants emoji with no emoji font", drawnFaces{"Z", "\u2764"}, "\u2764\ufe0f", 1, false},
		{"an emoji a text font has first", drawnFaces{"\u26a1", "*\u26a1"}, "\u26a1", 1, true},
		{"an emoji with the text selector", drawnFaces{"*\u26a1", "\u26a1"}, "\u26a1\ufe0e", 1, true},
		{"an emoji only a text font has", drawnFaces{"a", "\u26a1"}, "\u26a1", 1, false},
		{"a frown, text by default, a colour font has first", drawnFaces{"*\u2639", "\u2639"}, "\u2639", 1, true},
		{"a frown only a colour font has", drawnFaces{"a", "*\u2639"}, "\u2639", 1, false},
		{"a frown in a colour font the text names", drawnFaces{"+a", "+*\u2639", "\u2639"}, "\u2639", 1, true},
		{"a frown with the text selector in a colour font the text names", drawnFaces{"+*\u2639", "\u2639"}, "\u2639\ufe0e", 1, true},
		{"an emoji in a text font the text names", drawnFaces{"+\u26a1", "*\u26a1"}, "\u26a1", 1, true},
		{"a letter a colour font has first", drawnFaces{"*a", "a"}, "a", 0, true},
		{"a letter a colour font has too", drawnFaces{"a", "*a"}, "a", 0, true},
	} {
		face, fit := FaceFor(c.faces, []rune(c.cluster))
		if face != c.face || (fit == FitWhole) != c.whole {
			t.Errorf("%s: face %d, whole %v, want face %d, whole %v", c.name, face, fit == FitWhole, c.face, c.whole)
		}
	}
}

func TestNoFaceFitsACharacterNoneHas(t *testing.T) {
	for _, faces := range []drawnFaces{nil, {"a"}, {"a", "*b"}} {
		if face, fit := FaceFor(faces, []rune("z")); face != 0 || fit != FitNone {
			t.Errorf("among %d faces without it a character gets face %d, fit %d, want the first and no fit", len(faces), face, fit)
		}
	}
}

func TestAClustersGlyphsLeaveOutWhatShowsNothing(t *testing.T) {
	if got := ClusterGlyphs([]rune("1\ufe0f\u20e3\u200d")); !slices.Equal(got, []rune("1\u20e3")) {
		t.Errorf("the glyphs of a keycap are of %q", string(got))
	}
}
