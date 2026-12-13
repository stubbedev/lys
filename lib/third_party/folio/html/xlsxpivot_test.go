package html

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// pivotWorkbook is a sheet whose cells hold a pivot table's cached
// values at A3:B8 (a header row, two regions, a subtotal, a third
// region and the grand total), its definition in PivotStyleLight16 with
// its row and column headers shown.
func pivotWorkbook(t *testing.T) []byte {
	t.Helper()
	cell := func(ref, v string) string {
		if v == "" {
			return ""
		}
		if v[0] >= '0' && v[0] <= '9' {
			return `<c r="` + ref + `"><v>` + v + `</v></c>`
		}
		return `<c r="` + ref + `" t="inlineStr"><is><t>` + v + `</t></is></c>`
	}
	var rows strings.Builder
	rows.WriteString(`<sheetData>`)
	for i, r := range [][2]string{{"Region", "Sum of Sales"}, {"North", "120"}, {"South", "80"}, {"East total", "200"}, {"West", "50"}, {"Grand Total", "250"}} {
		at := itoa(i + 3)
		rows.WriteString(`<row r="` + at + `">` + cell("A"+at, r[0]) + cell("B"+at, r[1]) + `</row>`)
	}
	rows.WriteString(`</sheetData>`)
	files := map[string]string{
		"xl/theme/theme1.xml":                 officeTheme,
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rIdP" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotTable" Target="../pivotTables/pivotTable1.xml"/></Relationships>`,
		"xl/pivotTables/pivotTable1.xml": `<pivotTableDefinition xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" name="PivotTable1" cacheId="1" dataCaption="Values">` +
			`<location ref="A3:B8" firstHeaderRow="1" firstDataRow="1" firstDataCol="1"/><rowItems count="5"><i><x/></i><i><x v="1"/></i><i t="default"><x/></i><i><x v="2"/></i><i t="grand"><x/></i></rowItems>` +
			`<pivotTableStyleInfo name="PivotStyleLight16" showRowHeaders="1" showColHeaders="1" showRowStripes="0" showColStripes="0" showLastColumn="1"/></pivotTableDefinition>`,
	}
	rels := `<Relationship Id="th" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>`
	return workbookWith(t, files, rels, [2]string{"Pivot", rows.String()})
}

// A pivot table's cached values take its pivot table style: its header
// row bold on the accent's tint over a line, its subtotal row bold
// between lines of the accent, its grand total bold on the tint under a
// line, its data rows plain. The page draws as its golden.
func TestAPivotTableTakesItsPivotStyle(t *testing.T) {
	d, err := Load(pivotWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	cells := cellStyles(string(b))
	for ref, wants := range map[string][]string{
		"A3": {"font-weight:bold", "background-color:#dae3f3", "border-bottom:1px solid #8faadc"},
		"B6": {"font-weight:bold", "border-top:1px solid #4472c4", "border-bottom:1px solid #4472c4"},
		"A8": {"font-weight:bold", "background-color:#dae3f3", "border-top:1px solid #8faadc"},
	} {
		for _, want := range wants {
			if !strings.Contains(cells[ref], want) {
				t.Errorf("%s is %q, want %s in it", ref, cells[ref], want)
			}
		}
	}
	if strings.Contains(cells["B4"], "font-weight") || strings.Contains(cells["B4"], "background") {
		t.Errorf("a data row is dressed: %s", cells["B4"])
	}
	golden.Check(t, "testdata", "xlsx-pivot", pageImage(t, d, 0), golden.Tolerance{})
}
