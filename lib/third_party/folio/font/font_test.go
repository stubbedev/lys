package font

import "testing"

// A glyph name's conventions read the character or the number they name:
// uniXXXX and uXXXX of a character, gXX, GXX, glyphXX and cidXX of a glyph;
// nothing for one past what a character or a glyph index holds, or for one
// in the surrogate block, which names no character at all.
func TestAGlyphNameReadsWhatItNames(t *testing.T) {
	for name, want := range map[string]rune{"uni20AC": '€', "u20AC": '€', "euro": '€', "u10FFFF": '\U0010FFFF',
		"uD7FF": '\uD7FF', "uE000": '\uE000'} {
		if got := RuneForName(name); got != want {
			t.Errorf("%s reads %U, want %U", name, got, want)
		}
	}
	for _, name := range []string{"u110000", "uFFFFFF", "uD800", "uDFFF", "uniD800", "uniDFFF"} {
		if got := RuneForName(name); got != 0 {
			t.Errorf("%s reads %U, want no character", name, got)
		}
	}
	for name, want := range map[string]int{"g7": 7, "G8": 8, "glyph9": 9, "cid10": 10, "g4294967296": -1, "cid-3": -3, "name": -1} {
		if got := IndexForName(name); got != want {
			t.Errorf("%s reads %d, want %d", name, got, want)
		}
	}
}

// A named font draws a character by any name the Adobe Glyph List gives
// it, a double-mapped name for both of its characters: Symbol's Omega is
// the Greek capital and the ohm sign, its Delta the Greek capital and
// the increment, its mu the micro sign and the Greek small letter. A
// character it has no glyph for is still none.
func TestANamedFontDrawsACharacterByEveryNameItGoesBy(t *testing.T) {
	sym := Standard("Symbol")
	for _, r := range []rune{'Ω', 'Ω', 'Δ', '∆', 'μ', 'µ', 'α'} {
		if sym.GIDForRune(r) <= 0 {
			t.Errorf("Symbol has no glyph for %U", r)
		}
	}
	if g := sym.GIDForRune('一'); g > 0 {
		t.Errorf("Symbol draws %U with glyph %d, want none", '一', g)
	}
	if sym.GIDForRune('Ω') != sym.GIDForRune('Ω') {
		t.Error("Symbol draws the Greek capital omega and the ohm sign with different glyphs, want its one Omega")
	}
}
