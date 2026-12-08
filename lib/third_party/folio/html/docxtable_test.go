package html

import (
	"image/color"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// tableDoc is a Word document on a 384 pixel wide page with margins of
// 24: a table of the style Grid, whose borders are red and whose inside
// borders are blue, two rows of 48 pixels, the first cell merged down
// across both rows and shaded green, its last cell with a thick black
// bottom border of its own; a table of no style and no borders; a
// paragraph boxed in a border and shaded yellow; and a highlighted and
// a shaded run.
func tableDoc(t *testing.T) []byte {
	t.Helper()
	text := func(s string) string { return `<w:r><w:t xml:space="preserve">` + s + `</w:t></w:r>` }
	cell := func(tcPr, s string) string {
		return `<w:tc><w:tcPr>` + tcPr + `</w:tcPr><w:p>` + text(s) + `</w:p></w:tc>`
	}
	border := func(side, val, sz, col string) string {
		return `<w:` + side + ` w:val="` + val + `" w:sz="` + sz + `" w:color="` + col + `"/>`
	}
	styles := `<w:styles ` + wordNS + `><w:style w:type="table" w:styleId="Grid"><w:name w:val="Grid"/><w:tblPr><w:tblBorders>` +
		border("top", "single", "16", "FF0000") + border("left", "single", "16", "FF0000") + border("bottom", "single", "16", "FF0000") +
		border("right", "single", "16", "FF0000") + border("insideH", "single", "16", "0000FF") + border("insideV", "single", "16", "0000FF") +
		`</w:tblBorders></w:tblPr></w:style></w:styles>`
	row := `<w:trPr><w:trHeight w:val="720"/></w:trPr>`
	grid := `<w:tbl><w:tblPr><w:tblStyle w:val="Grid"/><w:tblW w:w="4320" w:type="dxa"/></w:tblPr>` +
		`<w:tr>` + row + cell(`<w:tcW w:w="1440" w:type="dxa"/><w:vMerge w:val="restart"/><w:shd w:val="clear" w:fill="00FF00"/>`, "Merged") +
		cell(`<w:tcW w:w="2880" w:type="dxa"/>`, "Top") + `</w:tr>` +
		`<w:tr>` + row + cell(`<w:tcW w:w="1440" w:type="dxa"/><w:vMerge/>`, "") +
		cell(`<w:tcW w:w="2880" w:type="dxa"/><w:tcBorders>`+border("bottom", "single", "48", "000000")+`</w:tcBorders>`, "Bottom") + `</w:tr></w:tbl>`
	plain := `<w:tbl><w:tblPr/><w:tr>` + cell("", "Bare one") + cell("", "Bare two") + `</w:tr></w:tbl>`
	boxed := `<w:p><w:pPr><w:pBdr>` + border("top", "single", "8", "000000") + border("left", "single", "8", "000000") +
		border("bottom", "single", "8", "000000") + border("right", "single", "8", "000000") +
		`</w:pBdr><w:shd w:val="clear" w:fill="FFFF00"/></w:pPr>` + text("Boxed") + `</w:p>`
	runs := `<w:p><w:r><w:rPr><w:highlight w:val="darkYellow"/></w:rPr><w:t>Marked</w:t></w:r>` + text(" and ") +
		`<w:r><w:rPr><w:shd w:val="clear" w:fill="00FFFF"/></w:rPr><w:t>Shaded</w:t></w:r></w:p>`
	sect := `<w:sectPr><w:pgSz w:w="5760" w:h="5040"/><w:pgMar w:top="360" w:right="360" w:bottom="360" w:left="360"/></w:sectPr>`
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":   `<w:document ` + wordNS + `><w:body>` + grid + `<w:p/>` + plain + boxed + runs + sect + `</w:body></w:document>`,
		"word/styles.xml":     styles,
	})
}

// A Word table takes its style's borders, the inside ones between its
// cells, a cell's own over them; a cell merged down spans the rows it
// merges, shaded; rows keep their heights; a table of no borders draws
// none; an empty paragraph keeps its line; a paragraph draws its borders
// and shading, and runs their highlight and shading. The page draws as its golden.
func TestAWordTableTakesItsBordersAndMerges(t *testing.T) {
	d, err := Load(tableDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	img := pageImage(t, d, 0)
	at := wordsAt(t, d, 0)
	red, blue, green, black := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 0, 255, 255}, color.NRGBA{0, 255, 0, 255}, color.NRGBA{0, 0, 0, 255}
	find := func(want color.NRGBA, x0, y0, x1, y1 int) bool {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if img.NRGBAAt(x, y) == want {
					return true
				}
			}
		}
		return false
	}
	merged, top, bottom := at["Merged"], at["Top"], at["Bottom"]
	if !find(red, int(merged.X0)-12, int(merged.Y0)-8, int(merged.X0), int(merged.Y1)) {
		t.Error("the table's left border is not its style's red")
	}
	if !find(blue, int(merged.X1)+4, int(top.Y1), int(top.X0), int(bottom.Y0)) && !find(blue, int(top.X0), int(top.Y1), int(top.X1), int(bottom.Y0)) {
		t.Error("no blue inside border between the cells")
	}
	if c := img.NRGBAAt(int(merged.X0)+2, int(bottom.Y0)); c != green {
		t.Errorf("the merged cell beside the second row is %v, want it green, spanning both rows", c)
	}
	if bottom.Y0-top.Y0 < 47 {
		t.Errorf("the rows are %g apart, want their 48 pixel height", bottom.Y0-top.Y0)
	}
	if !find(black, int(bottom.X0), int(bottom.Y1)+2, int(bottom.X1), int(bottom.Y1)+30) {
		t.Error("the last cell's own thick black bottom border is not drawn")
	}
	bare, two := at["Bare"], at["two"]
	if find(black, int(bare.X1)+2, int(bare.Y0), int(two.X0)-12, int(bare.Y1)) {
		t.Error("the table of no borders draws a border between its cells")
	}
	if gap := bare.Y0 - bottom.Y1; gap < 24 {
		t.Errorf("the table of no borders starts %g below the first, want the empty paragraph's line between them", gap)
	}
	plain, _ := pageText(t, d, 0)
	if !strings.Contains(plain, "Merged") || strings.Count(plain, "Merged") != 1 {
		t.Errorf("the page reads %q, want the merged cell once", plain)
	}
	boxed := at["Boxed"]
	if !find(color.NRGBA{255, 255, 0, 255}, int(boxed.X1)+4, int(boxed.Y0), int(boxed.X1)+40, int(boxed.Y1)) {
		t.Error("the boxed paragraph is not shaded across its line")
	}
	if !find(black, 24, int(boxed.Y0)-6, 360, int(boxed.Y0)) {
		t.Error("the boxed paragraph's top border is not drawn")
	}
	if m := at["Marked"]; !find(color.NRGBA{128, 128, 0, 255}, int(m.X0), int(m.Y0), int(m.X1), int(m.Y1)) {
		t.Error("the dark yellow highlight is not drawn")
	}
	if s := at["Shaded"]; !find(color.NRGBA{0, 255, 255, 255}, int(s.X0), int(s.Y0), int(s.X1), int(s.Y1)) {
		t.Error("the run's shading is not drawn")
	}
	golden.Check(t, "testdata", "docx-tables", img, golden.Tolerance{})
}

// bandedDoc is a Word document of two four-row tables of the style
// Fancy: a blue first row in white bold, light blue odd bands and a
// green last column; the first table shows its first row and row bands,
// the second's legacy look turns them off (noHBand) and shows its last
// column.
func bandedDoc(t *testing.T) []byte {
	t.Helper()
	part := func(kind, tcPr, rPr string) string {
		return `<w:tblStylePr w:type="` + kind + `"><w:rPr>` + rPr + `</w:rPr><w:tcPr>` + tcPr + `</w:tcPr></w:tblStylePr>`
	}
	shd := func(fill string) string { return `<w:shd w:val="clear" w:fill="` + fill + `"/>` }
	styles := `<w:styles ` + wordNS + `><w:style w:type="table" w:styleId="Fancy"><w:name w:val="Fancy"/>` +
		part("firstRow", shd("4472C4"), `<w:b/><w:color w:val="FFFFFF"/>`) + part("band1Horz", shd("D9E2F3"), "") +
		part("lastCol", shd("00FF00"), "") + `</w:style></w:styles>`
	table := func(look, tag string) string {
		var rows strings.Builder
		for r := range 4 {
			rows.WriteString(`<w:tr>`)
			for c := range 2 {
				rows.WriteString(`<w:tc><w:tcPr><w:tcW w:w="1440" w:type="dxa"/></w:tcPr><w:p><w:r><w:t>` + tag + string(rune('a'+r)) + string(rune('1'+c)) + `</w:t></w:r></w:p></w:tc>`)
			}
			rows.WriteString(`</w:tr>`)
		}
		return `<w:tbl><w:tblPr><w:tblStyle w:val="Fancy"/>` + look + `</w:tblPr>` + rows.String() + `</w:tbl><w:p/>`
	}
	body := table(`<w:tblLook w:firstRow="1" w:lastRow="0" w:firstColumn="0" w:lastColumn="0" w:noHBand="0" w:noVBand="1"/>`, "p") +
		table(`<w:tblLook w:val="0700"/>`, "q")
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":   `<w:document ` + wordNS + `><w:body>` + body + `<w:sectPr><w:pgSz w:w="4320" w:h="4320"/><w:pgMar w:top="0" w:right="0" w:bottom="0" w:left="0"/></w:sectPr></w:body></w:document>`,
		"word/styles.xml":     styles,
	})
}

// A table takes the parts of its style its look shows: its first row's
// shading and text, its row bands, the first row left out of them, its
// last column; and not the parts its look turns off.
func TestAWordTableTakesItsStylesConditionalFormatting(t *testing.T) {
	d, err := Load(bandedDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	img := pageImage(t, d, 0)
	at := wordsAt(t, d, 0)
	fill := func(word string) color.NRGBA {
		r := at[word]
		return img.NRGBAAt(int(r.X1)+3, int((r.Y0+r.Y1)/2))
	}
	white := color.NRGBA{255, 255, 255, 255}
	for word, want := range map[string]color.NRGBA{
		"pa1": {68, 114, 196, 255}, "pb1": {217, 226, 243, 255}, "pc1": white, "pd1": {217, 226, 243, 255}, "pb2": {217, 226, 243, 255},
		"qa1": white, "qb1": white, "qc1": white, "qa2": {0, 255, 0, 255}, "qd2": {0, 255, 0, 255},
	} {
		if got := fill(word); got != want {
			t.Errorf("the cell of %s is %v, want %v", word, got, want)
		}
	}
	p, _ := d.Page(0)
	st, err := p.StructuredText()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range st.Blocks {
		for _, l := range b.Lines {
			text := lineString(l)
			header := text == "pa1" || text == "pa2"
			if white := l.Chars[0].Color == [3]uint8{255, 255, 255}; white != header {
				t.Errorf("%q is drawn white: %v, want %v: the first row's text alone is", text, white, header)
			}
		}
	}
}
