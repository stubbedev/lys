package html

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// tableWorkbook is a sheet of three tables: A1:D6 in TableStyleMedium2
// with a header, banded rows, a total row and a filter whose third
// button is hidden; F1:H5 in the workbook's own style, its columns
// banded two at a time and its first column bold; and J1:K3 in a style
// the workbook does not have.
func tableWorkbook(t *testing.T) []byte {
	t.Helper()
	var rows strings.Builder
	rows.WriteString(`<sheetData>`)
	for r := 1; r <= 6; r++ {
		fmt.Fprintf(&rows, `<row r="%d">`, r)
		for i, col := range "ABCDFGHJK" {
			if r == 1 {
				fmt.Fprintf(&rows, `<c r="%c1" t="inlineStr"><is><t>H%d</t></is></c>`, col, i)
				continue
			}
			fmt.Fprintf(&rows, `<c r="%c%d"><v>%d</v></c>`, col, r, r*10+i)
		}
		rows.WriteString(`</row>`)
	}
	rows.WriteString(`</sheetData>`)
	const table = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`
	files := map[string]string{
		"xl/theme/theme1.xml": officeTheme,
		"xl/styles.xml": `<styleSheet ` + xlsxMain + `><fonts><font/></fonts><fills><fill/></fills><borders><border/></borders><cellXfs><xf/></cellXfs>` +
			`<dxfs><dxf><fill><patternFill><bgColor rgb="FFFFE699"/></patternFill></fill></dxf><dxf><font><b/><color rgb="FFC00000"/></font></dxf>` +
			`<dxf><border><bottom style="medium"><color rgb="FF000000"/></bottom><vertical style="thin"><color rgb="FF808080"/></vertical></border></dxf></dxfs>` +
			`<tableStyles count="1"><tableStyle name="Mine" count="3"><tableStyleElement type="wholeTable" dxfId="2"/>` +
			`<tableStyleElement type="firstColumnStripe" dxfId="0" size="2"/><tableStyleElement type="firstColumn" dxfId="1"/></tableStyle></tableStyles></styleSheet>`,
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships ` + relsNS + `>` +
			`<Relationship Id="t1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/table" Target="../tables/table1.xml"/>` +
			`<Relationship Id="t2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/table" Target="../tables/table2.xml"/>` +
			`<Relationship Id="t3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/table" Target="../tables/table3.xml"/></Relationships>`,
		"xl/tables/table1.xml": `<table ` + table + ` id="1" name="Sales" ref="A1:D6" totalsRowCount="1"><autoFilter ref="A1:D5"><filterColumn colId="2" hiddenButton="1"/></autoFilter>` +
			`<tableStyleInfo name="TableStyleMedium2" showFirstColumn="0" showLastColumn="0" showRowStripes="1" showColumnStripes="0"/></table>`,
		"xl/tables/table2.xml": `<table ` + table + ` id="2" name="Own" ref="F1:H5"><tableStyleInfo name="Mine" showFirstColumn="1" showColumnStripes="1"/></table>`,
		"xl/tables/table3.xml": `<table ` + table + ` id="3" name="Lost" ref="J1:K3"><tableStyleInfo name="NoSuchStyle" showRowStripes="1"/></table>`,
	}
	rels := `<Relationship Id="th" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>`
	sheet := rows.String() + `<tableParts count="3"><tablePart r:id="t1"/><tablePart r:id="t2"/><tablePart r:id="t3"/></tableParts>`
	return workbookWith(t, files, rels, [2]string{"Tables", sheet})
}

// A table dresses its cells in its style: TableStyleMedium2's header in
// bold white on the first accent, its rows banded in the accent's tint,
// its total row bold over a double line, and filter buttons on its
// header but for the column that hides its own; the workbook's own
// style bands columns two at a time, sets its first column in bold red
// and draws a thick line under the table and thin ones between its
// columns; a table of a style there is none of stays plain. The page
// draws as its golden.
func TestATableDressesItsCellsInItsStyle(t *testing.T) {
	d, err := Load(tableWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	cells := cellStyles(string(b))
	columns := map[rune]string{}
	for i, col := range "ABCDEFGHIJK" {
		columns[col] = string(rune('A' + i))
	}
	at := func(ref string) string { return cells[columns[rune(ref[0])]+ref[1:]] }
	has := func(ref string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(at(ref), w) {
				t.Errorf("%s is %q, want %s in it", ref, at(ref), w)
			}
		}
	}
	lacks := func(ref string, gone ...string) {
		t.Helper()
		for _, g := range gone {
			if strings.Contains(at(ref), g) {
				t.Errorf("%s is %q, want no %s", ref, at(ref), g)
			}
		}
	}
	has("A1", "font-weight:bold", "color:#ffffff")
	has("B2", "background-color:#dae3f3")
	lacks("B3", "background-color")
	has("B4", "background-color:#dae3f3")
	has("A6", "font-weight:bold", "border-top:3px double #4472c4")
	lacks("A6", "background-color")
	pics := sparkPictures(t, d, string(b))
	for _, ref := range []string{"A1", "B1", "D1"} {
		if pic := pics[columns[rune(ref[0])]+ref[1:]]; !strings.Contains(pic, `fill="#f0f0f0"`) || !strings.Contains(pic, `fill="#4472c4"`) {
			t.Errorf("%s shows no filter button over the header's fill: %s", ref, pic)
		}
	}
	has("C1", "background-color:#4472c4")
	if _, ok := pics["C1"]; ok {
		t.Error("C1 shows the filter button its column hides")
	}
	has("F2", "font-weight:bold", "color:#c00000", "background-color:#ffe699", "border-right:1px solid #808080")
	has("G3", "background-color:#ffe699")
	lacks("H3", "background-color")
	has("H5", "border-bottom:2px solid #000000")
	lacks("H4", "border-bottom")
	for _, ref := range []string{"J1", "J2", "K3"} {
		lacks(ref, "background", "border", "font-weight")
	}
	golden.Check(t, "testdata", "xlsx-tables", pageImage(t, d, 0), golden.Tolerance{})
}

// Every built-in table style reads, and dresses a header unlike a body
// row, and a name no style has reads as none.
func TestTheBuiltInTableStylesRead(t *testing.T) {
	c := &xlsx{tableStyles: map[string]tableStyleParts{}, theme: ooxmlTheme{colors: map[string]string{"lt1": "#ffffff", "dk1": "#000000", "accent1": "#4472c4"}}}
	n := 0
	for _, family := range []struct {
		name string
		last int
	}{{"Light", 21}, {"Medium", 28}, {"Dark", 11}} {
		for i := 1; i <= family.last; i++ {
			name := fmt.Sprintf("TableStyle%s%d", family.name, i)
			s, ok := c.tableStyle(name)
			if !ok || len(s) == 0 {
				t.Errorf("%s reads as %v", name, s)
				continue
			}
			tb := styledTable{area: xlsxArea{0, 1, 2, 4}, header: 1, style: s, rowStripes: true}
			if tb.dress(1, 1) == tb.dress(1, 3) {
				t.Errorf("%s dresses its header as a body row: %+v", name, tb.dress(1, 1))
			}
			n++
		}
	}
	if n != 60 {
		t.Errorf("%d built-in table styles read, want 60", n)
	}
	if _, ok := c.tableStyle("TableStyleMedium99"); ok {
		t.Error("TableStyleMedium99 reads as a style")
	}
}

// A workbook with no theme part takes Office's default theme, as Excel
// does: a built-in table style and a font in a theme colour get Office's
// colours.
func TestAWorkbookWithoutAThemeTakesOffices(t *testing.T) {
	const table = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`
	files := map[string]string{
		"xl/styles.xml": `<styleSheet ` + xlsxMain + `><fonts><font/><font><color theme="9"/></font></fonts><fills><fill/></fills><borders><border/></borders>` +
			`<cellXfs><xf/><xf fontId="1"/></cellXfs></styleSheet>`,
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="t1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/table" Target="../tables/table1.xml"/></Relationships>`,
		"xl/tables/table1.xml":                `<table ` + table + ` id="1" name="T" ref="A1:B2"><tableStyleInfo name="TableStyleMedium2" showRowStripes="1"/></table>`,
	}
	sheet := `<sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Head</t></is></c></row><row r="2"><c r="B2"><v>1</v></c><c r="D2" s="1"><v>2</v></c></row></sheetData>` +
		`<tableParts count="1"><tablePart r:id="t1"/></tableParts>`
	d, err := Load(workbookWith(t, files, "", [2]string{"Plain", sheet}))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	cells := cellStyles(string(b))
	for ref, want := range map[string]string{"A1": "background-color:#4472c4", "B2": "background-color:#dae3f3", "D2": "color:#70ad47"} {
		if !strings.Contains(cells[ref], want) {
			t.Errorf("%s is %q, want %s in it", ref, cells[ref], want)
		}
	}
}
