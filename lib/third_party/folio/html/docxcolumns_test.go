package html

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// columnsDoc is a Word document on 576 by 384 pixel pages with margins
// of 48: a title in one column; ten lines in two columns 48 pixels
// apart with a rule between them, which a continuous section follows, so
// they balance; that section's line in one column; then, from a new page,
// a section of two columns filled in turn, forty lines, a column break
// after the third.
func columnsDoc(t *testing.T) []byte {
	t.Helper()
	para := func(s string) string { return `<w:p><w:r><w:t>` + s + `</w:t></w:r></w:p>` }
	page := `<w:pgSz w:w="8640" w:h="5760"/><w:pgMar w:top="720" w:right="720" w:bottom="720" w:left="720"/>`
	end := func(s, cols, kind string) string {
		typ := ""
		if kind != "" {
			typ = `<w:type w:val="` + kind + `"/>`
		}
		return `<w:p><w:pPr><w:sectPr>` + typ + cols + page + `</w:sectPr></w:pPr><w:r><w:t>` + s + `</w:t></w:r></w:p>`
	}
	two := `<w:cols w:num="2" w:space="720" w:sep="1"/>`
	var body strings.Builder
	body.WriteString(end("Title", `<w:cols w:num="1"/>`, ""))
	for i := 1; i < 10; i++ {
		body.WriteString(para("L" + strconv.Itoa(i)))
	}
	body.WriteString(end("L10", two, "continuous"))
	body.WriteString(end("After", `<w:cols w:num="1"/>`, "continuous"))
	for i := 1; i <= 40; i++ {
		if i == 3 {
			body.WriteString(`<w:p><w:r><w:t>M3</w:t></w:r><w:r><w:br w:type="column"/></w:r></w:p>`)
			continue
		}
		body.WriteString(para("M" + strconv.Itoa(i)))
	}
	sect := `<w:sectPr>` + two + page + `</w:sectPr>`
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":   `<w:document ` + wordNS + `><w:body>` + body.String() + sect + `</w:body></w:document>`,
	})
}

// A Word section lays its text out in its columns: one a continuous
// section follows balanced, a rule between them where it asks for one,
// the next section's text below them; one no section follows on its
// page filled a column at a time across pages, a column break starting
// the next column. The first page draws as its golden.
func TestAWordSectionLaysOutInItsColumns(t *testing.T) {
	d, err := Load(columnsDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	if n := d.NumPages(); n != 3 {
		t.Fatalf("the document lays out as %d pages, want 3", n)
	}
	first := wordsAt(t, d, 0)
	right := float32(48 + 216 + 48)
	for word, want := range map[string]float32{"Title": 48, "L1": 48, "L5": 48, "L6": right, "L10": right, "After": 48} {
		if got := first[word].X0; got < want-1 || got > want+1 {
			t.Errorf("%s starts %g across, want %g", word, got, want)
		}
	}
	if d := first["L1"].Y0 - first["L6"].Y0; d < -0.5 || d > 0.5 {
		t.Errorf("the second column starts %g down, want level with the first at %g", first["L6"].Y0, first["L1"].Y0)
	}
	if first["After"].Y0 < first["L5"].Y1 {
		t.Errorf("the next section's text starts %g down, over the balanced columns ending %g down", first["After"].Y0, first["L5"].Y1)
	}
	img := pageImage(t, d, 0)
	y := int((first["L2"].Y0 + first["L2"].Y1) / 2)
	if c := img.NRGBAAt(288, y); c.R > 160 {
		t.Errorf("between the columns is %v, want the rule", c)
	}
	if c := img.NRGBAAt(288, int(first["After"].Y1)+8); c.R < 255 {
		t.Errorf("below the columns is %v, want no rule past them", c)
	}
	second := wordsAt(t, d, 1)
	if m3, m4 := second["M3"], second["M4"]; m3.X0 > 49 || m4.X0 < right-1 || m4.Y0 > m3.Y0+1 {
		t.Errorf("M3 is at %v and M4 at %v, want M4 atop the second column after the column break", m3, m4)
	}
	if m5 := second["M5"]; m5.X0 < right-1 {
		t.Errorf("M5 is at %v, want it under M4 in the second column", m5)
	}
	third := wordsAt(t, d, 2)
	if m19, m30, m40 := third["M19"], third["M30"], third["M40"]; m19.X0 > 49 || m30.X0 > 49 || m40.X0 < right-1 {
		t.Errorf("on the last page M19 is %g, M30 %g and M40 %g across, want the first column filled before the second: a section no other follows on its page is not balanced", m19.X0, m30.X0, m40.X0)
	}
	golden.Check(t, "testdata", "docx-columns", img, golden.Tolerance{})
}
