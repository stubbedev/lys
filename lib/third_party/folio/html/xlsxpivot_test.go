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
	return pivotSheet(t, 3, [][]string{{"Region", "Sum of Sales"}, {"North", "120"}, {"South", "80"}, {"East total", "200"}, {"West", "50"}, {"Grand Total", "250"}},
		`<location ref="A3:B8" firstHeaderRow="1" firstDataRow="1" firstDataCol="1"/><rowItems count="5"><i><x/></i><i><x v="1"/></i><i t="default"><x/></i><i><x v="2"/></i><i t="grand"><x/></i></rowItems>`+
			`<pivotTableStyleInfo name="PivotStyleLight16" showRowHeaders="1" showColHeaders="1" showRowStripes="0" showColStripes="0" showLastColumn="1"/>`)
}

// pivotSheet is a sheet whose cells, from row top on, hold a pivot
// table's cached values, its definition's content def.
func pivotSheet(t *testing.T, top int, values [][]string, def string) []byte {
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
	for i, r := range values {
		at := itoa(i + top)
		rows.WriteString(`<row r="` + at + `">`)
		for j, v := range r {
			rows.WriteString(cell(string(rune('A'+j))+at, v))
		}
		rows.WriteString(`</row>`)
	}
	rows.WriteString(`</sheetData>`)
	files := map[string]string{
		"xl/theme/theme1.xml":                 officeTheme,
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rIdP" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotTable" Target="../pivotTables/pivotTable1.xml"/></Relationships>`,
		"xl/pivotTables/pivotTable1.xml":      `<pivotTableDefinition xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" name="PivotTable1" cacheId="1" dataCaption="Values">` + def + `</pivotTableDefinition>`,
	}
	rels := `<Relationship Id="th" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>`
	return workbookWith(t, files, rels, [2]string{"Pivot", rows.String()})
}

// pivotLinesWorkbook is a pivot table in PivotStyleDark16 at A4:E12
// under its two page fields (A1:B2): two column fields, year over
// quarter, the year's subtotal column (D) and the grand total (E); two
// row fields in compact form, region over city, the regions' rows (7,
// 10) subheadings; the grand total row; its column stripes shown.
func pivotLinesWorkbook(t *testing.T) []byte {
	t.Helper()
	return pivotSheet(t, 1, [][]string{
		{"Product", "(All)"}, {"Channel", "(All)"}, {},
		{"Sum of Sales", "Column Labels"}, {"", "2025"}, {"Row Labels", "Q1", "Q2", "2025 Total", "Grand Total"},
		{"North", "30", "40", "70", "70"}, {"Oslo", "10", "20", "30", "30"}, {"Bergen", "20", "20", "40", "40"},
		{"South", "5", "6", "11", "11"}, {"Lund", "5", "6", "11", "11"}, {"Grand Total", "35", "46", "81", "81"},
	}, `<location ref="A4:E12" firstHeaderRow="1" firstDataRow="3" firstDataCol="1" rowPageCount="2" colPageCount="1"/>`+
		`<rowFields count="2"><field x="0"/><field x="1"/></rowFields><rowItems count="6"><i><x/></i><i r="1"><x/></i><i r="1"><x v="1"/></i><i><x v="1"/></i><i r="1"><x v="2"/></i><i t="grand"><x/></i></rowItems>`+
		`<colFields count="2"><field x="2"/><field x="3"/></colFields><colItems count="4"><i><x/><x/></i><i r="1"><x v="1"/></i><i t="default"><x/></i><i t="grand"><x/></i></colItems>`+
		`<pageFields count="2"><pageField fld="4" hier="-1"/><pageField fld="5" hier="-1"/></pageFields>`+
		`<pivotTableStyleInfo name="PivotStyleDark16" showRowHeaders="1" showColHeaders="1" showRowStripes="0" showColStripes="1" showLastColumn="1"/>`)
}

// A pivot table's lines take the elements of its style their place in
// it calls for: its page fields' labels, its year's column subheading
// over its data columns, its regions' row subheadings, its subtotal
// column, and its column stripes from its first data column, not its
// row headers. Its city rows and its quarters' header row take none of
// them. The page draws as its golden.
func TestAPivotTablesLinesTakeTheirElements(t *testing.T) {
	d, err := Load(pivotLinesWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	cells := cellStyles(string(b))
	const darker, lighter = "#2f5597", "#8faadc"
	for ref, wants := range map[string][]string{
		"A1":  {"font-weight:bold", "color:#ffffff"},
		"B5":  {"border-bottom:1px solid " + lighter},
		"A7":  {"font-weight:bold", "background-color:" + darker},
		"C10": {"font-weight:bold", "background-color:" + darker},
		"D7":  {"background-color:" + darker, "border-top:1px solid " + lighter},
		"D8":  {"background-color:" + darker, "border-left:1px solid " + lighter},
		"B8":  {"border-left:1px solid " + lighter, "border-right:1px solid " + lighter},
	} {
		for _, want := range wants {
			if !strings.Contains(cells[ref], want) {
				t.Errorf("%s is %q, want %s in it", ref, cells[ref], want)
			}
		}
	}
	for ref, unwanted := range map[string]string{
		"B1": "font-weight", "A8": "border-left", "C8": "border-left", "B6": "border-bottom:1px solid " + lighter, "B8": "background-color:" + darker,
	} {
		if strings.Contains(cells[ref], unwanted) {
			t.Errorf("%s is %q, want no %s in it", ref, cells[ref], unwanted)
		}
	}
	golden.Check(t, "testdata", "xlsx-pivot-lines", pageImage(t, d, 0), golden.Tolerance{})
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
