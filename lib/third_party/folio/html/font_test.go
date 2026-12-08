package html

import (
	"testing"
)

// inkIn counts the pixels of page i of d darker than mid grey.
func inkIn(t *testing.T, d *Document, i int) int {
	t.Helper()
	img := pageImage(t, d, i)
	n := 0
	for k := 0; k+3 < len(img.Pix); k += 4 {
		if int(img.Pix[k])+int(img.Pix[k+1])+int(img.Pix[k+2]) < 3*128 {
			n++
		}
	}
	return n
}

// A character the run's font has no glyph for, Greek, Cyrillic or
// Hebrew in Arial (whose bundled stand-in has none of them), draws from
// a face folio carries that has it, whatever the machine's fonts, rather
// than not at all; a run of no characters draws nothing.
func TestACharacterItsFontLacksDrawsFromAFaceThatHasIt(t *testing.T) {
	page := func(text string) *Document {
		d, err := Load([]byte(`<html><body><p style="font-family:Arial;font-size:64px">` + text + `</p></body></html>`))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	if n := inkIn(t, page("&#160;"), 0); n != 0 {
		t.Fatalf("a page of a space draws %d dark pixels, want none", n)
	}
	for _, text := range []string{"Ω", "Δ", "αβγ", "Привет", "שלום"} {
		d := page(text)
		if n := inkIn(t, d, 0); n < 100 {
			t.Errorf("%q in Arial draws %d dark pixels, want its glyph", text, n)
		}
		if plain, _ := pageText(t, d, 0); plain == "" || []rune(plain)[0] != []rune(text)[0] {
			t.Errorf("the page reads %q, want %q", plain, text)
		}
	}
}
