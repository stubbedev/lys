package html

import (
	"image/color"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// reviewDoc is a Word document on a 576 by 384 pixel page with margins
// of 48, reviewed by Alice and Bob: a paragraph of Alice's insertion and
// Bob's deletion, one of moved text, a plain one, and two comments on the
// same words, Alice's on a range and Bob's on the reference alone.
func reviewDoc(t *testing.T) []byte {
	t.Helper()
	run := func(s string) string { return `<w:r><w:t xml:space="preserve">` + s + `</w:t></w:r>` }
	del := func(s string) string { return `<w:r><w:delText xml:space="preserve">` + s + `</w:delText></w:r>` }
	body := `<w:p>` + run("Kept ") + `<w:ins w:id="1" w:author="Alice">` + run("inserted ") + `</w:ins>` +
		`<w:del w:id="2" w:author="Bob">` + del("deleted") + `</w:del></w:p>` +
		`<w:p><w:moveFrom w:id="3" w:author="Bob">` + del("gone ") + `</w:moveFrom><w:moveTo w:id="4" w:author="Bob">` + run("arrived") + `</w:moveTo></w:p>` +
		`<w:p>` + run("Plain paragraph") + `</w:p>` +
		`<w:p><w:commentRangeStart w:id="7"/>` + run("Commented words") + `<w:commentRangeEnd w:id="7"/>` +
		`<w:r><w:commentReference w:id="7"/></w:r>` + run(" then") + `<w:r><w:commentReference w:id="8"/></w:r></w:p>`
	comments := `<w:comments ` + wordNS + `>` +
		`<w:comment w:id="7" w:author="Alice" w:initials="A"><w:p><w:r><w:t>First remark</w:t></w:r></w:p></w:comment>` +
		`<w:comment w:id="8" w:author="Bob" w:initials="B"><w:p><w:r><w:t>Second remark</w:t></w:r></w:p></w:comment></w:comments>`
	sect := `<w:sectPr><w:pgSz w:w="8640" w:h="5760"/><w:pgMar w:top="720" w:right="720" w:bottom="720" w:left="720"/></w:sectPr>`
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":   `<w:document ` + wordNS + `><w:body>` + body + sect + `</w:body></w:document>`,
		"word/comments.xml":   comments,
	})
}

// A Word document shows its review as Word does with all markup:
// insertions underlined and deletions struck through in their author's
// colour, moved text in green, a change bar beside each changed
// paragraph and none beside the rest, commented words highlighted, and
// each comment in a balloon in a pane right of the page, beside its
// words, the second below the first. The page draws as its golden.
func TestAWordDocumentShowsItsReview(t *testing.T) {
	d, err := Load(reviewDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	if b := p.Bounds(); b.X1 != (576+commentPane)*pxPerPoint {
		t.Errorf("the page is %g wide, want %d with the comment pane", b.X1/pxPerPoint, 576+commentPane)
	}
	st, err := p.StructuredText()
	if err != nil {
		t.Fatal(err)
	}
	colour := map[string][3]uint8{}
	for _, b := range st.Blocks {
		for _, l := range b.Lines {
			var word strings.Builder
			var first [3]uint8
			for i, ch := range l.Chars {
				if ch.Rune != ' ' {
					if word.Len() == 0 {
						first = ch.Color
					}
					word.WriteRune(ch.Rune)
				}
				if ch.Rune == ' ' || i == len(l.Chars)-1 {
					if word.Len() > 0 {
						colour[word.String()] = first
					}
					word.Reset()
				}
			}
		}
	}
	alice, bob, moved := [3]uint8{0xb5, 0x08, 0x2e}, [3]uint8{0x2e, 0x97, 0xd3}, [3]uint8{0x2e, 0x7d, 0x32}
	for word, want := range map[string][3]uint8{"inserted": alice, "deleted": bob, "gone": moved, "arrived": moved, "Kept": {}, "Plain": {}} {
		if got := colour[word]; got != want {
			t.Errorf("%q is drawn in %v, want %v", word, got, want)
		}
	}
	img := pageImage(t, d, 0)
	at := wordsAt(t, d, 0)
	near := func(want color.NRGBA, x0, y0, x1, y1 int) bool {
		close := func(a, b uint8) bool { return a >= b-24 && a <= b+24 || a < 24 && b < 24 || a > 231 && b > 231 }
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if c := img.NRGBAAt(x, y); close(c.R, want.R) && close(c.G, want.G) && close(c.B, want.B) {
					return true
				}
			}
		}
		return false
	}
	ins, gone := at["inserted"], at["deleted"]
	across := func(hue func(color.NRGBA) bool, x0, x1, y int) bool {
		for x := x0; x < x1; x++ {
			if !hue(img.NRGBAAt(x, y)) && !hue(img.NRGBAAt(x, y+1)) {
				return false
			}
		}
		return true
	}
	reddish := func(c color.NRGBA) bool { return int(c.R) > int(c.G)+60 && int(c.R) > int(c.B)+40 }
	bluish := func(c color.NRGBA) bool { return int(c.B) > int(c.R)+60 }
	underlined := false
	for y := int(ins.Y1) - 4; y < int(ins.Y1)+2; y++ {
		underlined = underlined || across(reddish, int(ins.X0)+2, int(ins.X1)-2, y)
	}
	if !underlined {
		t.Error("the insertion is not underlined across in Alice's colour")
	}
	struck := false
	for y := int(gone.Y0) + 4; y < int(gone.Y1)-4; y++ {
		struck = struck || across(bluish, int(gone.X0)+2, int(gone.X1)-2, y)
	}
	if !struck {
		t.Error("the deletion is not struck through across in Bob's colour")
	}
	black := color.NRGBA{0, 0, 0, 255}
	kept, plain := at["Kept"], at["Plain"]
	if !near(black, 33, int(kept.Y0), 38, int(kept.Y1)) {
		t.Error("no change bar beside the changed paragraph")
	}
	if near(black, 33, int(plain.Y0), 38, int(plain.Y1)) {
		t.Error("a change bar beside the unchanged paragraph")
	}
	words := at["Commented"]
	if c := img.NRGBAAt(int(words.X0)+1, int(words.Y0)+1); c == (color.NRGBA{255, 255, 255, 255}) {
		t.Error("the commented words are not highlighted")
	}
	first, second := at["First"], at["Second"]
	if first.X0 < 576 || second.X0 < 576 {
		t.Errorf("the balloons start at %g and %g, want in the pane right of the page's 576", first.X0, second.X0)
	}
	if first.Y0 < words.Y0-8 || first.Y0 > words.Y1 {
		t.Errorf("the first balloon is %g down, want beside its words at %g", first.Y0, words.Y0)
	}
	if second.Y0 < first.Y1 {
		t.Errorf("the second balloon starts %g down, over the first, which ends %g down", second.Y0, first.Y1)
	}
	plainText, _ := pageText(t, d, 0)
	for _, want := range []string{"Alice", "First remark", "Bob", "Second remark", "deleted"} {
		if !strings.Contains(plainText, want) {
			t.Errorf("the page reads %q, want %q in it", plainText, want)
		}
	}
	golden.Check(t, "testdata", "docx-review", img, golden.Tolerance{})
}
