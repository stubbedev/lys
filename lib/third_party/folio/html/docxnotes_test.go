package html

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// notesDoc is a Word document on 576 by 384 pixel pages with margins of
// 48: a paragraph with a footnote; filler lines; near the first page's
// foot a paragraph whose footnote is four lines long, too long to fit
// there with it; more filler; and a paragraph with an endnote.
func notesDoc(t *testing.T) []byte {
	t.Helper()
	text := func(s string) string { return `<w:r><w:t xml:space="preserve">` + s + `</w:t></w:r>` }
	ref := func(kind, id string) string {
		return `<w:r><w:rPr><w:vertAlign w:val="superscript"/></w:rPr><w:` + kind + `Reference w:id="` + id + `"/></w:r>`
	}
	var body strings.Builder
	body.WriteString(`<w:p>` + text("First claim") + ref("footnote", "1") + `</w:p>`)
	for i := range 9 {
		body.WriteString(`<w:p>` + text("Filler line "+strconv.Itoa(i+1)) + `</w:p>`)
	}
	body.WriteString(`<w:p>` + text("Second claim") + ref("footnote", "2") + `</w:p>`)
	for i := range 3 {
		body.WriteString(`<w:p>` + text("More filler "+strconv.Itoa(i+1)) + `</w:p>`)
	}
	body.WriteString(`<w:p>` + text("Last claim") + ref("endnote", "1") + `</w:p>`)
	note := func(kind, id, s string) string {
		return `<w:` + kind + ` w:id="` + id + `"><w:p><w:r><w:` + kind + `Ref/></w:r>` + text(" "+s) + `</w:p></w:` + kind + `>`
	}
	long := "A long note. " + strings.Repeat("It goes on and on across the column. ", 8)
	footnotes := `<w:footnotes ` + wordNS + `><w:footnote w:type="separator" w:id="-1"><w:p/></w:footnote>` +
		note("footnote", "1", "The first note.") + note("footnote", "2", long) + `</w:footnotes>`
	endnotes := `<w:endnotes ` + wordNS + `>` + note("endnote", "1", "The end note.") + `</w:endnotes>`
	sect := `<w:sectPr><w:pgSz w:w="8640" w:h="5760"/><w:pgMar w:top="720" w:right="720" w:bottom="720" w:left="720"/></w:sectPr>`
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":   `<w:document ` + wordNS + `><w:body>` + body.String() + sect + `</w:body></w:document>`,
		"word/footnotes.xml":  footnotes,
		"word/endnotes.xml":   endnotes,
	})
}

// A Word document's footnotes lie at the foot of the page their
// reference lands on, under a rule, numbered from 1, and the page's text
// stops above them: a paragraph whose note would not fit with it on its
// page goes to the next with its note. An endnote follows the text,
// numbered i, its reference a link to it. The first page draws as its
// golden.
func TestAWordDocumentsFootnotesLieAtTheirPagesFoot(t *testing.T) {
	d, err := Load(notesDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	if n := d.NumPages(); n != 2 {
		t.Fatalf("the document lays out as %d pages, want 2", n)
	}
	first, second := wordsAt(t, d, 0), wordsAt(t, d, 1)
	plain1, _ := pageText(t, d, 0)
	plain2, _ := pageText(t, d, 1)
	if !strings.Contains(plain1, "1 The first note.") || strings.Contains(plain1, "long note") {
		t.Errorf("the first page reads %q, want its own note and not the second's", plain1)
	}
	if !strings.Contains(plain2, "Second claim") || !strings.Contains(plain2, "2 A long note.") {
		t.Errorf("the second page reads %q, want the second claim with its note", plain2)
	}
	if note := first["first"]; note.Y1 > 336+1 || note.Y0 < first["line"].Y1 {
		t.Errorf("the first note lies %v, want it at the column's foot, below the text", note)
	}
	if claim, note := second["Second"], second["long"]; note.Y0 < claim.Y1 || note.Y1 > 336+1 {
		t.Errorf("on the second page the claim lies %v and its note %v, want the note below it at the column's foot", claim, note)
	}
	for word, at := range first {
		if strings.HasPrefix(word, "Filler") && at.Y1 > first["first"].Y0 {
			t.Errorf("%s lies %v, over the note", word, at)
		}
	}
	if !strings.Contains(plain2, "i The end note.") {
		t.Errorf("the second page reads %q, want the endnote after the text", plain2)
	}
	p2, _ := d.Page(1)
	var to []string
	for _, l := range p2.Links() {
		to = append(to, l.Fragment)
	}
	if len(to) != 1 || to[0] != "lys-en-i" {
		t.Errorf("the second page links %q, want the endnote reference to its note", to)
	}
	golden.Check(t, "testdata", "docx-footnotes", pageImage(t, d, 0), golden.Tolerance{})
}
