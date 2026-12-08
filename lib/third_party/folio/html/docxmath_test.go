package html

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

const mathNS = `xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math"`

// mr is a math run of text, plain (upright) when plain is set.
func mr(text string, plain bool) string {
	pr := ""
	if plain {
		pr = `<m:rPr><m:sty m:val="p"/></m:rPr>`
	}
	return `<m:r>` + pr + `<w:rPr><w:rFonts w:ascii="Cambria Math"/></w:rPr><m:t>` + text + `</m:t></m:r>`
}

// mathDoc is a Word document of equations: the area of a circle in
// line, the quadratic formula on a line of its own, a sum with its
// limits, a matrix in brackets, a function, an accent and a bar.
func mathDoc(t *testing.T) []byte {
	t.Helper()
	e := func(s string) string { return `<m:e>` + s + `</m:e>` }
	area := `<m:oMath>` + mr("A=π", false) + `<m:sSup>` + e(mr("r", false)) + `<m:sup>` + mr("2", false) + `</m:sup></m:sSup></m:oMath>`
	quadratic := `<m:oMathPara><m:oMath>` + mr("x=", false) + `<m:f><m:num>` + mr("−b±", false) +
		`<m:rad><m:radPr><m:degHide m:val="1"/></m:radPr><m:deg/>` + e(`<m:sSup>`+e(mr("b", false))+`<m:sup>`+mr("2", false)+`</m:sup></m:sSup>`+mr("−4ac", false)) + `</m:rad>` +
		`</m:num><m:den>` + mr("2a", false) + `</m:den></m:f></m:oMath></m:oMathPara>`
	sum := `<m:oMath><m:nary><m:naryPr><m:chr m:val="∑"/></m:naryPr><m:sub>` + mr("i=1", false) + `</m:sub><m:sup>` + mr("n", false) + `</m:sup>` +
		e(mr("i", false)) + `</m:nary></m:oMath>`
	matrix := `<m:oMath><m:d><m:dPr><m:begChr m:val="["/><m:endChr m:val="]"/></m:dPr>` +
		e(`<m:m><m:mr>`+e(mr("1", false))+e(mr("0", false))+`</m:mr><m:mr>`+e(mr("0", false))+e(mr("1", false))+`</m:mr></m:m>`) + `</m:d></m:oMath>`
	rest := `<m:oMath><m:func><m:fName>` + mr("sin", true) + `</m:fName>` + e(mr("θ", false)) + `</m:func>` + mr(",", false) +
		`<m:acc><m:accPr><m:chr m:val="̂"/></m:accPr>` + e(mr("y", false)) + `</m:acc>` + mr(",", false) +
		`<m:bar><m:barPr><m:pos m:val="top"/></m:barPr>` + e(mr("z", false)) + `</m:bar></m:oMath>`
	text := func(s string) string { return `<w:r><w:t xml:space="preserve">` + s + `</w:t></w:r>` }
	body := `<w:p>` + text("Area ") + area + text(" of a circle.") + `</w:p><w:p>` + quadratic + `</w:p>` +
		`<w:p>` + sum + `</w:p><w:p>` + matrix + `</w:p><w:p>` + rest + `</w:p>`
	sect := `<w:sectPr><w:pgSz w:w="5760" w:h="5040"/><w:pgMar w:top="360" w:right="360" w:bottom="360" w:left="360"/></w:sectPr>`
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":   `<w:document ` + wordNS + ` ` + mathNS + `><w:body>` + body + sect + `</w:body></w:document>`,
	})
}

// A Word document's equations draw and read: in line and on a line of
// their own, centred; a fraction's numerator over its denominator, a
// root over its radicand, a sum's limits over and under it, a matrix's
// cells in rows, a function, an accent and a bar; a variable in italic,
// a function's name, digits and operators upright. The page draws as
// its golden.
func TestAWordDocumentsEquationsDraw(t *testing.T) {
	d, err := Load(mathDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := pageText(t, d, 0)
	flat := strings.Join(strings.Fields(plain), "")
	for _, want := range []string{"AreaA=πr2ofacircle.", "x=−b±√b2−4ac2a", "n∑i=1i", "[1001]", "sin θ", "ˆy", "z"} {
		if !strings.Contains(flat, strings.Join(strings.Fields(want), "")) {
			t.Errorf("the page reads %q, want %q in it", flat, want)
		}
	}
	at := wordsAt(t, d, 0)
	num, den := at["−b±√b"], at["2a"]
	if num.Y1 == 0 || den.Y0 == 0 || num.Y1 > den.Y0+1 {
		t.Errorf("the numerator lies %v and the denominator %v, want it over it", num, den)
	}
	if mid, page := (num.X0+num.X1)/2, float32(384); mid < page/2-60 || mid > page/2+60 {
		t.Errorf("the display equation's fraction is centred at %g across, want near the middle of %g", mid, page)
	}
	p, _ := d.Page(0)
	st, err := p.StructuredText()
	if err != nil {
		t.Fatal(err)
	}
	italic, drawn := map[rune]bool{}, map[rune]bool{}
	for _, b := range st.Blocks {
		for _, l := range b.Lines {
			for _, ch := range l.Chars {
				if ch.Font != nil {
					italic[ch.Rune] = italic[ch.Rune] || strings.Contains(strings.ToLower(ch.Font.FontName()), "italic")
					if prog := ch.Font.Program(); prog != nil && prog.GIDForRune(ch.Rune) > 0 {
						drawn[ch.Rune] = true
					}
				}
			}
		}
	}
	for r, want := range map[rune]bool{'A': true, 'r': true, 'x': true, 's': false, '2': false, '=': false} {
		if italic[r] != want {
			t.Errorf("%q is italic: %v, want %v: a variable is, a function name, a digit and an operator are not", r, italic[r], want)
		}
	}
	for _, r := range "π∑√θ" {
		if !drawn[r] {
			t.Errorf("%q is drawn from a font without it, with no fonts of the machine's to fall back on", r)
		}
	}
	golden.Check(t, "testdata", "docx-math", pageImage(t, d, 0), golden.Tolerance{})
}
