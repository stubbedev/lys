package html

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// sparkExt is a sheet's extension list of sparkline groups.
func sparkExt(groups ...string) string {
	return `<extLst><ext uri="{05C60535-1F16-4fd2-B633-F4F36F0B64E0}" xmlns:x14="http://schemas.microsoft.com/office/spreadsheetml/2009/9/main">` +
		`<x14:sparklineGroups xmlns:xm="http://schemas.microsoft.com/office/excel/2006/main">` + strings.Join(groups, "") + `</x14:sparklineGroups></ext></extLst>`
}

// sparkGroupOf is a sparkline group of attrs and colours, its
// sparklines each a range drawn in a cell.
func sparkGroupOf(attrs, colors string, lines ...[2]string) string {
	var b strings.Builder
	b.WriteString(`<x14:sparklineGroup ` + attrs + `>` + colors + `<x14:sparklines>`)
	for _, l := range lines {
		b.WriteString(`<x14:sparkline><xm:f>` + l[0] + `</xm:f><xm:sqref>` + l[1] + `</xm:sqref></x14:sparkline>`)
	}
	b.WriteString(`</x14:sparklines></x14:sparklineGroup>`)
	return b.String()
}

// workbookOf is a workbook of sheets, each a name and its worksheet
// part's markup, those named with a leading "~" hidden.
func workbookOf(t *testing.T, sheets ...[2]string) []byte {
	t.Helper()
	return workbookWith(t, nil, "", sheets...)
}

// workbookWith is workbookOf with the parts files besides, and the
// workbook's relationships rels besides its sheets'.
func workbookWith(t *testing.T, files map[string]string, rels string, sheets ...[2]string) []byte {
	t.Helper()
	const ws = `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"`
	var list strings.Builder
	files = maps.Clone(files)
	if files == nil {
		files = map[string]string{}
	}
	files["[Content_Types].xml"] = `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`
	for i, s := range sheets {
		name, state := s[0], ""
		if strings.HasPrefix(name, "~") {
			name, state = name[1:], ` state="hidden"`
		}
		fmt.Fprintf(&list, `<sheet name="%s" sheetId="%d" r:id="rId%d"%s/>`, name, i+1, i+1, state)
		rels += fmt.Sprintf(`<Relationship Id="rId%d" %s Target="worksheets/sheet%d.xml"/>`, i+1, ws, i+1)
		files[fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)] = `<worksheet ` + xlsxMain + `>` + s[1] + `</worksheet>`
	}
	files["xl/workbook.xml"] = `<workbook ` + xlsxMain + `><sheets>` + list.String() + `</sheets></workbook>`
	files["xl/_rels/workbook.xml.rels"] = `<Relationships ` + relsNS + `>` + rels + `</Relationships>`
	return zipOf(t, files)
}

// rowsOfValues is sheet data of a row for each of rows, its cells from
// column A, a NaN left out.
func rowsOfValues(rows ...[]float64) string {
	var b strings.Builder
	b.WriteString("<sheetData>")
	for r, vals := range rows {
		fmt.Fprintf(&b, `<row r="%d">`, r+1)
		for i, v := range vals {
			if !math.IsNaN(v) {
				fmt.Fprintf(&b, `<c r="%c%d"><v>%g</v></c>`, 'A'+i, r+1, v)
			}
		}
		b.WriteString("</row>")
	}
	b.WriteString("</sheetData>")
	return b.String()
}

// sparkWorkbook is a sheet of four rows of five values, each with a
// sparkline in column G: a line marking its high and low points and its
// negative one, with a gap and its axis; two columns measured over
// their group; win/loss columns; and a line over a hidden sheet's
// values.
func sparkWorkbook(t *testing.T) []byte {
	nan := math.NaN()
	spark := rowsOfValues([]float64{3, -1, nan, -2, 6}, []float64{1, 2, 3, 4, 5}, []float64{2, 4, 6, 8, 10}, []float64{1, -2, 0, 3, -1}) +
		`<cols><col min="7" max="7" width="16" customWidth="1"/></cols>` +
		sparkExt(
			sparkGroupOf(`displayEmptyCellsAs="gap" high="1" low="1" negative="1" displayXAxis="1" lineWeight="1.5"`,
				`<x14:colorSeries rgb="FF376092"/><x14:colorNegative rgb="FFFF0000"/><x14:colorAxis rgb="FF000000"/><x14:colorHigh rgb="FF00B050"/><x14:colorLow rgb="FFFFC000"/>`,
				[2]string{"Spark!A1:E1", "G1"}),
			sparkGroupOf(`type="column" minAxisType="group" maxAxisType="group"`, `<x14:colorSeries rgb="FF4472C4"/>`,
				[2]string{"Spark!A2:E2", "G2"}, [2]string{"Spark!A3:E3", "G3"}),
			sparkGroupOf(`type="stacked" negative="1"`, `<x14:colorSeries rgb="FF00B050"/><x14:colorNegative rgb="FFFF0000"/>`,
				[2]string{"Spark!A4:E4", "G4"}),
			sparkGroupOf(`markers="1"`, `<x14:colorSeries rgb="FF7030A0"/>`, [2]string{"'Hidden Data'!A1:A4", "G5"}))
	return workbookOf(t, [2]string{"Spark", spark}, [2]string{"~Hidden Data", rowsOfValues([]float64{1}, []float64{3}, []float64{2}, []float64{5})})
}

// sparkPictures are the pictures a sheet's page draws its cells' marks
// in, by the cells' references.
func sparkPictures(t *testing.T, d *Document, page string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for ref, markup := range cellStyles(page) {
		m := regexp.MustCompile(`url\((cell\d+\.svg)\)`).FindStringSubmatch(markup)
		if m == nil {
			continue
		}
		pic, err := d.Read(m[1])
		if err != nil {
			t.Fatal(err)
		}
		out[ref] = string(pic)
	}
	return out
}

// A sheet's sparklines draw in their cells: a line broken at its gap,
// its high, low and negative points marked in their colours over its
// axis; columns measured from their group's least value to its most;
// win/loss columns up for each gain and down for each loss, none for no
// change; and a line over a hidden sheet's values. The page draws as
// its golden.
func TestASheetsSparklinesDrawInTheirCells(t *testing.T) {
	d, err := Load(sparkWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	pics := sparkPictures(t, d, string(b))
	line := pics["G1"]
	if strings.Count(line, "<polyline") != 2 {
		t.Errorf("the line with a gap draws %d runs, want 2: %s", strings.Count(line, "<polyline"), line)
	}
	for _, col := range []string{`fill="#00b050"`, `fill="#ffc000"`, `fill="#ff0000"`, `stroke="#000000"`} {
		if !strings.Contains(line, col) {
			t.Errorf("the line marks no point %s: %s", col, line)
		}
	}
	heights := func(pic string) []float64 {
		var out []float64
		for _, m := range regexp.MustCompile(`<rect x="[-0-9.]+" y="[-0-9.]+" width="[0-9.]+" height="([0-9.]+)"`).FindAllStringSubmatch(pic, -1) {
			var h float64
			fmt.Sscan(m[1], &h)
			out = append(out, h)
		}
		return out
	}
	small, big := heights(pics["G2"]), heights(pics["G3"])
	if len(small) != 5 || len(big) != 5 || small[0] != 1 || math.Abs(big[4]-9*big[0]) > 0.5 || math.Abs(9*small[4]-4*big[4]) > 0.5 {
		t.Errorf("the columns over their group stand %v and %v, want them measured from the group's least, 1, to its most, 10", small, big)
	}
	winloss := pics["G4"]
	if n := strings.Count(winloss, `fill="#00b050"`); n != 2 {
		t.Errorf("win/loss draws %d gains, want 2: %s", n, winloss)
	}
	if n := strings.Count(winloss, `fill="#ff0000"`); n != 2 {
		t.Errorf("win/loss draws %d losses, want 2: %s", n, winloss)
	}
	if hidden := pics["G5"]; !strings.Contains(hidden, "<polyline") || strings.Count(hidden, "<circle") != 4 {
		t.Errorf("the line over the hidden sheet draws %s", hidden)
	}
	golden.Check(t, "testdata", "xlsx-sparklines", pageImage(t, d, 0), golden.Tolerance{})
}

// A sparkline over a range it cannot read, a sheet the workbook lacks,
// cells with no numbers, or more points than it reads draws nothing or
// what it reads; a group's custom axis bounds that are no number are
// ignored.
func TestASparklineDrawsOnlyWhatItReads(t *testing.T) {
	spark := rowsOfValues([]float64{1, 2, 3}) + sparkExt(
		sparkGroupOf(``, ``, [2]string{"Spark!A1:Q", "G1"}, [2]string{"Gone!A1:C1", "G2"}, [2]string{"Spark!A9:C9", "G3"}, [2]string{"Spark!A1:DZZ1", "G4"}),
		sparkGroupOf(`minAxisType="custom" manualMin="NaN" maxAxisType="custom" manualMax="Inf"`, ``, [2]string{"Spark!A1:C1", "G5"}))
	c := &xlsx{o: &ooxml{mem: map[string][]byte{}}, parts: map[string]string{"spark": "s.xml"}, names: map[string]string{}, values: map[string]map[[2]int]xlsxValue{}}
	root, err := parseXML([]byte(`<worksheet ` + xlsxMain + `>` + spark + `</worksheet>`))
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := rowsOf(root)
	c.values["s.xml"] = c.sheetValues(rows)
	lines := c.sparklines(root, c.values["s.xml"])
	for _, ref := range []string{"G1", "G2"} {
		x, y := cellRef(ref)
		if s := lines[[2]int{x, y}]; s != nil && len(s.vals) > 0 {
			t.Errorf("%s reads %v, want nothing", ref, s.vals)
		}
	}
	if s := lines[[2]int{6, 3}]; s == nil || len(s.vals) != 3 || s.vals[0] != 0 {
		t.Errorf("a sparkline over empty cells shown as zero reads %+v", s)
	}
	if s := lines[[2]int{6, 4}]; s == nil || len(s.vals) != xlsxMaxSparkPoints {
		t.Errorf("a sparkline over a whole row reads %d points, want %d", len(s.vals), xlsxMaxSparkPoints)
	}
	if s := lines[[2]int{6, 5}]; s == nil || s.lo != 1 || s.hi != 3 {
		t.Errorf("custom bounds of NaN and Inf read %v to %v, want the values' own 1 to 3", s.lo, s.hi)
	}
	var b strings.Builder
	(&xlsxSparkline{g: &xlsxSparkGroup{kind: "line"}, vals: []float64{math.NaN()}, lo: math.NaN(), hi: math.NaN()}).draw(&b, 40, 20)
	if b.Len() != 0 {
		t.Errorf("a sparkline of no values draws %s", b.String())
	}
}
