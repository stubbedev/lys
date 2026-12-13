package html

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// slideTable is a table of rows rows of three cells at x, y, 360 wide,
// its properties props, its first body row's middle cell filled green.
func slideTable(id string, x, y, rows int, props string) string {
	var b strings.Builder
	b.WriteString(`<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="` + id + `" name="Table"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr>` +
		`<p:xfrm>` + strings.TrimSuffix(strings.TrimPrefix(xfrm(x, y, 360, rows*30), "<a:xfrm>"), "</a:xfrm>") + `</p:xfrm>` +
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table"><a:tbl><a:tblPr ` + props + `</a:tblPr>` +
		`<a:tblGrid><a:gridCol w="1143000"/><a:gridCol w="1143000"/><a:gridCol w="1143000"/></a:tblGrid>`)
	for r := range rows {
		b.WriteString(`<a:tr h="285750">`)
		for col := range 3 {
			pr := `<a:tcPr/>`
			if r == 1 && col == 1 {
				pr = `<a:tcPr><a:solidFill><a:srgbClr val="00B050"/></a:solidFill></a:tcPr>`
			}
			b.WriteString(`<a:tc><a:txBody><a:bodyPr/><a:p><a:r><a:rPr sz="1200"/><a:t>R` + itoa(r) + `C` + itoa(col) + `</a:t></a:r></a:p></a:txBody>` + pr + `</a:tc>`)
		}
		b.WriteString(`</a:tr>`)
	}
	b.WriteString(`</a:tbl></a:graphicData></a:graphic></p:graphicFrame>`)
	return b.String()
}

// tableDeck is a slide of three tables: one in the presentation's own
// "Banded Blue" style with its header and banded rows shown, one naming
// no style, which takes the presentation's default, and one naming a
// built-in style the presentation does not define.
func tableDeck(t *testing.T) []byte {
	t.Helper()
	const blue = "{0C0C0C0C-AAAA-4444-8888-000000000001}"
	ln := func(col string) string {
		return `<a:ln w="12700"><a:solidFill><a:schemeClr val="` + col + `"/></a:solidFill></a:ln>`
	}
	styles := `<a:tblStyleLst xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" def="` + blue + `"><a:tblStyle styleId="` + blue + `" styleName="Banded Blue">` +
		`<a:wholeTbl><a:tcTxStyle><a:fontRef idx="minor"/><a:schemeClr val="dk1"/></a:tcTxStyle><a:tcStyle><a:tcBdr><a:left>` + ln("lt1") + `</a:left><a:right>` + ln("lt1") +
		`</a:right><a:top>` + ln("lt1") + `</a:top><a:bottom>` + ln("lt1") + `</a:bottom><a:insideH>` + ln("lt1") + `</a:insideH><a:insideV>` + ln("lt1") + `</a:insideV></a:tcBdr>` +
		`<a:fill><a:solidFill><a:schemeClr val="accent1"><a:tint val="20000"/></a:schemeClr></a:solidFill></a:fill></a:tcStyle></a:wholeTbl>` +
		`<a:band1H><a:tcStyle><a:tcBdr/><a:fill><a:solidFill><a:schemeClr val="accent1"><a:tint val="40000"/></a:schemeClr></a:solidFill></a:fill></a:tcStyle></a:band1H>` +
		`<a:firstRow><a:tcTxStyle b="on"><a:fontRef idx="minor"/><a:schemeClr val="lt1"/></a:tcTxStyle><a:tcStyle><a:tcBdr><a:bottom><a:ln w="38100"><a:solidFill><a:schemeClr val="lt1"/></a:solidFill></a:ln></a:bottom></a:tcBdr>` +
		`<a:fill><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></a:fill></a:tcStyle></a:firstRow></a:tblStyle></a:tblStyleLst>`
	shapes := slideTable("2", 20, 20, 4, `firstRow="1" bandRow="1"><a:tableStyleId>`+blue+`</a:tableStyleId>`) +
		slideTable("3", 20, 160, 2, `firstRow="1">`) +
		slideTable("4", 20, 240, 2, `firstRow="1"><a:tableStyleId>{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}</a:tableStyleId>`)
	return slideDeck(t, shapes, "", map[string]string{
		"ppt/tableStyles.xml": styles,
		"ppt/_rels/presentation.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rId1", "slide", "slides/slide1.xml") +
			pptxRel("rIdS", "tableStyles", "tableStyles.xml") + `</Relationships>`,
	})
}

// A slide's table takes its style: its header row bold in lt1 on the
// accent over a thick line, its banded rows in the accent's tints, its
// cells parted by thin lt1 lines, a cell's own fill over its style's; a
// table naming no style takes the presentation's default, and one
// naming a style the presentation does not define draws a grid. The
// slide draws as its golden.
func TestASlidesTablesTakeTheirStyles(t *testing.T) {
	d, err := Load(tableDeck(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("slide1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	cell := func(text string) string {
		i := strings.Index(page, ">"+text+"<")
		if i < 0 {
			t.Fatalf("no cell %s in %s", text, page)
		}
		j := strings.LastIndex(page[:i], "<td")
		return page[j:i]
	}
	for text, wants := range map[string][]string{
		"R0C0": {"background-color:#4472c4", "font-weight:bold", "color:#ffffff", "border-bottom:4px solid #ffffff"},
		"R1C0": {"background-color:#b4c7e7", "border-right:1.33px solid #ffffff"},
		"R1C1": {"background-color:#00b050"},
		"R2C0": {"background-color:#dae3f3"},
		"R3C2": {"background-color:#b4c7e7"},
	} {
		got := cell(text)
		for _, want := range wants {
			if !strings.Contains(got, want) {
				t.Errorf("%s is %q, want %s in it", text, got, want)
			}
		}
	}
	if got := strings.Count(page, "background-color:#4472c4"); got != 6 {
		t.Errorf("%d header cells draw in the accent, want the styled and the defaulted tables' three each", got)
	}
	if got := strings.Count(page, "border:1px solid #999"); got != 6 {
		t.Errorf("%d cells draw a grid, want the six of the table of an undefined style", got)
	}
	golden.Check(t, "testdata", "pptx-tables", pageImage(t, d, 0), golden.Tolerance{})
}
