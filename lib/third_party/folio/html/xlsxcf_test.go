package html

import (
	"fmt"
	"image"
	"image/draw"
	"regexp"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// ruledWorkbook is a sheet of ten rows under conditional formats: A a
// three-colour scale over 1 to 10, B data bars, C arrows, D values over
// 5 in the first style (stopping the rules after it) and values over 3
// in the second, E text containing "ap", F the top two and G values
// above the average, H duplicates; each row writes its E cell after G,
// out of column order.
func ruledWorkbook(t *testing.T) []byte {
	t.Helper()
	words := []string{"apple", "pear", "grape", "fig", "plum", "apricot", "kiwi", "date", "lime", "papaya"}
	var rows strings.Builder
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&rows, `<row r="%d">`, i)
		for _, col := range "ABCDFG" {
			fmt.Fprintf(&rows, `<c r="%c%d"><v>%d</v></c>`, col, i, i)
		}
		fmt.Fprintf(&rows, `<c r="E%d" t="inlineStr"><is><t>%s</t></is></c><c r="H%d"><v>%d</v></c></row>`, i, words[i-1], i, i%4)
	}
	const styles = `<styleSheet ` + xlsxMain + `><fonts><font/></fonts><fills><fill/></fills><borders><border/></borders><cellXfs><xf/></cellXfs>` +
		`<dxfs><dxf><font><b/><color rgb="FF9C0006"/></font><fill><patternFill><bgColor rgb="FFFFC7CE"/></patternFill></fill></dxf>` +
		`<dxf><fill><patternFill><bgColor rgb="FFC6EFCE"/></patternFill></fill></dxf></dxfs></styleSheet>`
	const ws = `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"`
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"xl/workbook.xml":     `<workbook ` + xlsxMain + `><sheets><sheet name="Rules" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rId1" ` + ws + ` Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`,
		"xl/styles.xml": styles,
		"xl/worksheets/sheet1.xml": `<worksheet ` + xlsxMain + `><sheetData>` + rows.String() + `</sheetData>` +
			`<conditionalFormatting sqref="A1:A10"><cfRule type="colorScale" priority="1"><colorScale><cfvo type="min"/><cfvo type="percentile" val="50"/><cfvo type="max"/>` +
			`<color rgb="FFF8696B"/><color rgb="FFFFEB84"/><color rgb="FF63BE7B"/></colorScale></cfRule></conditionalFormatting>` +
			`<conditionalFormatting sqref="B1:B10"><cfRule type="dataBar" priority="2"><dataBar><cfvo type="min"/><cfvo type="max"/><color rgb="FF638EC6"/></dataBar></cfRule></conditionalFormatting>` +
			`<conditionalFormatting sqref="C1:C10"><cfRule type="iconSet" priority="3"><iconSet iconSet="3Arrows"><cfvo type="percent" val="0"/><cfvo type="percent" val="33"/><cfvo type="percent" val="67"/></iconSet></cfRule></conditionalFormatting>` +
			`<conditionalFormatting sqref="D1:D10"><cfRule type="cellIs" dxfId="0" priority="4" operator="greaterThan" stopIfTrue="1"><formula>5</formula></cfRule>` +
			`<cfRule type="cellIs" dxfId="1" priority="5" operator="between"><formula>3</formula><formula>$G$9</formula></cfRule></conditionalFormatting>` +
			`<conditionalFormatting sqref="E1:E10"><cfRule type="containsText" dxfId="1" priority="6" operator="containsText" text="AP"><formula>NOT(ISERROR(SEARCH("ap",E1)))</formula></cfRule></conditionalFormatting>` +
			`<conditionalFormatting sqref="F1:F10"><cfRule type="top10" dxfId="1" priority="7" rank="2"/></conditionalFormatting>` +
			`<conditionalFormatting sqref="G1:G10"><cfRule type="aboveAverage" dxfId="1" priority="8"/></conditionalFormatting>` +
			`<conditionalFormatting sqref="H1:H10"><cfRule type="duplicateValues" dxfId="0" priority="9"/></conditionalFormatting>` +
			`</worksheet>`,
	})
}

// cellStyles are the style attributes of the cells of a sheet's page by
// their row and column, with the markup each holds.
func cellStyles(page string) map[string]string {
	out := map[string]string{}
	rows := regexp.MustCompile(`<tr id="r(\d+)"[^>]*>(.*?)</tr>`).FindAllStringSubmatch(page, -1)
	cell := regexp.MustCompile(`<td( style="[^"]*")?>(.*?)</td>`)
	for _, r := range rows {
		for i, c := range cell.FindAllStringSubmatch(r[2], -1) {
			out[string(rune('A'+i))+r[1]] = c[1] + ">" + c[2]
		}
	}
	return out
}

// A sheet's conditional formats dress the cells their rules hold for:
// colour scales shade, data bars and icons draw, and rules by value,
// text, rank, average and duplicates take their styles, a rule that
// stops leaving the cell to no rule after it; the page draws as its
// golden.
func TestConditionalFormatsDressTheCellsTheyHoldFor(t *testing.T) {
	d, err := Load(ruledWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	cells := cellStyles(string(b))
	has := func(cell, want string) {
		t.Helper()
		if !strings.Contains(cells[cell], want) {
			t.Errorf("%s is %q, want %s in it", cell, cells[cell], want)
		}
	}
	lacks := func(cell, gone string) {
		t.Helper()
		if strings.Contains(cells[cell], gone) {
			t.Errorf("%s is %q, want no %s", cell, cells[cell], gone)
		}
	}
	has("A1", "background-color:#f8696b")
	has("A10", "background-color:#63be7b")
	has("A5", "background-color:#")
	lacks("A5", "#f8696b")
	for _, c := range []string{"B1", "B10"} {
		has(c, "background-image:url(cell")
	}
	has("C1", `icon-3Arrows-0.svg`)
	has("C5", `icon-3Arrows-1.svg`)
	has("C10", `icon-3Arrows-2.svg`)
	has("D9", "font-weight:bold;color:#9c0006")
	has("D9", "background-color:#ffc7ce")
	has("D4", "background-color:#c6efce")
	lacks("D2", "background-color")
	has("E1", "#c6efce")
	has("E10", "#c6efce")
	lacks("E2", "#c6efce")
	has("F9", "#c6efce")
	lacks("F8", "#c6efce")
	has("G6", "#c6efce")
	lacks("G5", "#c6efce")
	has("H1", "#ffc7ce")
	for _, part := range []string{"icon-3Arrows-0.svg", "icon-3Arrows-2.svg"} {
		if pic, err := d.Read(part); err != nil || !strings.Contains(string(pic), "<path") {
			t.Errorf("the icon %s is %s, %v", part, pic, err)
		}
	}
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	img, err := p.ImageDPI(72)
	if err != nil {
		t.Fatal(err)
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	golden.Check(t, "testdata", "xlsx-rules", out, golden.Tolerance{})
}

// Two values compare as numbers or as texts without regard to case,
// never a number with a text; between takes its bounds in either order.
func TestRuleOperatorsCompareAsExcelDoes(t *testing.T) {
	n := func(v float64) xlsxValue { return xlsxValue{num: v, isNum: true} }
	s := func(v string) xlsxValue { return xlsxValue{text: v} }
	for _, c := range []struct {
		op      string
		v, a, b xlsxValue
		want    bool
	}{
		{"greaterThan", n(6), n(5), xlsxValue{}, true},
		{"greaterThan", s("6"), n(5), xlsxValue{}, false},
		{"equal", s("Pear"), s("pear"), xlsxValue{}, true},
		{"notEqual", s("x"), n(1), xlsxValue{}, true},
		{"between", n(4), n(9), n(3), true},
		{"notBetween", n(10), n(3), n(9), true},
		{"lessThanOrEqual", n(3), n(3), xlsxValue{}, true},
	} {
		if got := compareOp(c.op, c.v, c.a, c.b); got != c.want {
			t.Errorf("%+v %s %+v (%+v) = %v, want %v", c.v, c.op, c.a, c.b, got, c.want)
		}
	}
}

// A rule over a sheet's every cell is worked out for the cells that
// hold values, never for each cell of its range.
func TestARuleOverAWholeSheetDressesItsValues(t *testing.T) {
	root, err := parseXML([]byte(`<worksheet ` + xlsxMain + `><conditionalFormatting sqref="A1:FAN1048576"><cfRule type="cellIs" dxfId="0" priority="1" operator="greaterThan"><formula>0</formula></cfRule></conditionalFormatting></worksheet>`))
	if err != nil {
		t.Fatal(err)
	}
	c := &xlsx{dxfs: []xlsxDXF{{fill: "#ff0000"}}}
	got := c.conditionalFormats(root, map[[2]int]xlsxValue{{3, 9}: {num: 1, isNum: true}, {0, 2}: {num: -1, isNum: true}})
	if len(got) != 1 || got[[2]int{3, 9}].fill != "#ff0000" {
		t.Errorf("the rule dresses %v, want D9 alone", got)
	}
}
