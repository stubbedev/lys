package html

import (
	"image"
	"image/draw"
	"math"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// styledWorkbook is a workbook of two sheets dressed in what a sheet's
// cells can wear: a theme colour lightened by a tint, a pattern, a
// gradient, borders of four styles, alignment, rich text, a number
// format's colour, a hidden column and row, a tall row and a gap of
// rows; the second sheet hides its gridlines.
func styledWorkbook(t *testing.T) []byte {
	t.Helper()
	const theme = `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:themeElements><a:clrScheme name="Office">` +
		`<a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1><a:lt1><a:sysClr val="window" lastClr="FFFFFF"/></a:lt1>` +
		`<a:dk2><a:srgbClr val="44546A"/></a:dk2><a:lt2><a:srgbClr val="E7E6E6"/></a:lt2><a:accent1><a:srgbClr val="4472C4"/></a:accent1>` +
		`<a:accent2><a:srgbClr val="ED7D31"/></a:accent2></a:clrScheme><a:fontScheme name="Office"><a:majorFont><a:latin typeface="Calibri Light"/></a:majorFont>` +
		`<a:minorFont><a:latin typeface="Calibri"/></a:minorFont></a:fontScheme></a:themeElements></a:theme>`
	const styles = `<styleSheet ` + xlsxMain + `><numFmts count="1"><numFmt numFmtId="164" formatCode="#,##0.00;[Red]-#,##0.00"/></numFmts>` +
		`<fonts><font><sz val="11"/><color theme="1"/><name val="Calibri"/></font><font><b/><sz val="11"/><color indexed="10"/><name val="Calibri"/></font></fonts>` +
		`<fills><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill>` +
		`<fill><patternFill patternType="solid"><fgColor theme="4" tint="0.39997558519241921"/></patternFill></fill>` +
		`<fill><patternFill patternType="darkUp"><fgColor rgb="FF00B050"/><bgColor rgb="FFFFFFFF"/></patternFill></fill>` +
		`<fill><gradientFill degree="90"><stop position="0"><color theme="4"/></stop><stop position="1"><color rgb="FFFFFFFF"/></stop></gradientFill></fill></fills>` +
		`<borders><border/><border><left style="thick"><color rgb="FFFF0000"/></left><right style="thick"><color rgb="FFFF0000"/></right>` +
		`<top style="mediumDashed"><color indexed="12"/></top><bottom style="double"><color auto="1"/></bottom></border>` +
		`<border diagonalUp="1" diagonalDown="1"><diagonal style="thin"><color rgb="FFFF0000"/></diagonal></border></borders>` +
		`<cellXfs><xf/><xf fontId="1"/><xf fillId="2" applyFill="1"/><xf fillId="3" applyFill="1"/><xf fillId="4" applyFill="1"/>` +
		`<xf borderId="1"><alignment horizontal="center" vertical="center" wrapText="1"/></xf><xf numFmtId="164"/>` +
		`<xf><alignment horizontal="right" indent="2"/></xf><xf fillId="2" borderId="2" applyFill="1"/></cellXfs></styleSheet>`
	const sheet1 = `<worksheet ` + xlsxMain + `><dimension ref="A1:C7"/><cols><col min="1" max="1" width="12" customWidth="1"/>` +
		`<col min="2" max="2" width="9" hidden="1"/><col min="3" max="3" width="20" customWidth="1"/></cols><sheetData>` +
		`<row r="1"><c r="A1" s="2"/><c r="B1" t="inlineStr"><is><t>Hidden column</t></is></c><c r="C1" s="3"/></row>` +
		`<row r="2" ht="30" customHeight="1"><c r="A2" s="4"/><c r="C2" s="5"/></row>` +
		`<row r="3" hidden="1"><c r="A3" t="inlineStr"><is><t>Hidden row</t></is></c></row>` +
		`<row r="5"><c r="A5" t="inlineStr"><is><r><rPr><b/><color rgb="FFFF0000"/></rPr><t>Bold red</t></r><r><t> and plain</t></r></is></c>` +
		`<c r="C5" s="6"><v>-1234.5</v></c></row><row r="6"><c r="A6" s="7"><v>7</v></c><c r="C6" t="b"><v>1</v></c></row><row r="7" ht="24" customHeight="1"><c r="A7" s="8"/></row>` +
		`</sheetData></worksheet>`
	const sheet2 = `<worksheet ` + xlsxMain + `><sheetViews><sheetView showGridLines="0"/></sheetViews><sheetData>` +
		`<row r="1"><c r="A1" s="5"/></row></sheetData></worksheet>`
	const ws = `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"`
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"xl/workbook.xml": `<workbook ` + xlsxMain + `><sheets><sheet name="Styles" sheetId="1" r:id="rId1"/>` +
			`<sheet name="Bare" sheetId="2" r:id="rId2"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rId1" ` + ws + ` Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" ` + ws + ` Target="worksheets/sheet2.xml"/>` +
			`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>` +
			`<Relationship Id="rId4" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`,
		"xl/theme/theme1.xml":      theme,
		"xl/styles.xml":            styles,
		"xl/worksheets/sheet1.xml": sheet1,
		"xl/worksheets/sheet2.xml": sheet2,
	})
}

// A theme colour's tint lightens or darkens it as Excel's palette
// does, to within the rounding of Excel's own integer arithmetic: Blue,
// Accent 1, lighter 40%, 60% and 80%, darker 25% and 50%.
func TestATintLightensOrDarkensAsExcelDoes(t *testing.T) {
	for _, c := range []struct {
		tint float64
		want string
	}{
		{0.39997558519241921, "#8ea9db"}, {0.59999389629810485, "#b4c6e7"}, {0.79998168889431442, "#d9e1f2"},
		{-0.249977111117893, "#2f5597"}, {-0.499984740745262, "#203864"}, {0, "#4472c4"},
	} {
		got := tinted("#4472c4", c.tint)
		gr, gg, gb, _ := rgbOf(got)
		wr, wg, wb, _ := rgbOf(c.want)
		if max(math.Abs(gr-wr), math.Abs(gg-wg), math.Abs(gb-wb)) > 2.5/255 {
			t.Errorf("accent 1 tinted %g is %s, want %s", c.tint, got, c.want)
		}
	}
}

// A sheet's page lays its cells out in the colours, borders (their
// diagonals drawn over the fill) and alignment their styles give, theme and palette colours resolved, a
// hidden column and row left out, the rows the part skips put in, and
// gridlines only where the sheet shows them; its first page draws as
// its golden.
func TestASheetWearsItsCellsStyles(t *testing.T) {
	d, err := Load(styledWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for _, want := range []string{
		`<table class="grid">`, `background-color:#8faadc`,
		`background-image:url(pattern-darkUp-00b050-ffffff.svg)`, `background-image:url(gradient`,
		`border-left:3px solid #ff0000`, `border-top:2px dashed #0000ff`, `border-bottom:3px double #000000`,
		`text-align:center;vertical-align:middle;white-space:pre-wrap`,
		`<span style="font-weight:bold;color:#ff0000">Bold red</span> and plain`,
		`color:#ff0000">-1,234.50</td>`, `padding-right:22px">7</td>`, `text-align:center">TRUE</td>`,
		`<tr id="r2" style="height:40px">`, `<tr id="r4" style="height:20px">`,
		`<tr class="widths"><td style="width:84px"></td><td style="width:140px"></td></tr>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the sheet's page holds no %s:\n%s", want, page)
		}
	}
	for _, gone := range []string{"Hidden column", "Hidden row", `id="r3"`} {
		if strings.Contains(page, gone) {
			t.Errorf("the sheet's page holds %s, which the sheet hides", gone)
		}
	}
	if bare, err := d.Read("sheet2.xhtml"); err != nil || strings.Contains(string(bare), `class="grid"`) {
		t.Errorf("the sheet without gridlines shows them: %v", err)
	}
	cross := strings.Index(page, `<tr id="r7"`)
	if cross < 0 || !strings.Contains(page[cross:], `background-image:url(cell`) {
		t.Fatalf("the cell with diagonals has no picture of them:\n%s", page)
	}
	name := page[cross:]
	name = name[strings.Index(name, "url(")+4:]
	name = name[:strings.IndexByte(name, ')')]
	pic, err := d.Read(name)
	if err != nil || strings.Count(string(pic), "<line ") != 2 || !strings.Contains(string(pic), `width="84" height="32"`) ||
		!strings.Contains(string(pic), `fill="#8faadc"`) || !strings.Contains(string(pic), `stroke="#ff0000"`) {
		t.Errorf("the diagonals' picture is %s, %v; want both diagonals in red over the fill, the cell's 84 by 32 pixels", pic, err)
	}
	pattern, err := d.Read("pattern-darkUp-00b050-ffffff.svg")
	if err != nil || !strings.Contains(string(pattern), `fill="#00b050"`) {
		t.Errorf("the pattern's tile is %q, %v", pattern, err)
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
	golden.Check(t, "testdata", "xlsx-styles", out, golden.Tolerance{})
}
