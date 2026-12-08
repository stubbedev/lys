package font

import "testing"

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
