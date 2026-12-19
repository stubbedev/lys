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
// style neither the presentation nor PowerPoint defines.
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
		slideTable("4", 20, 240, 2, `firstRow="1"><a:tableStyleId>`+unknownTableStyle+`</a:tableStyleId>`)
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
// naming a style neither the presentation nor PowerPoint defines draws
// a grid. The slide draws as its golden.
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
		t.Errorf("%d cells draw a grid, want the six of the table of an unknown style", got)
	}
	golden.Check(t, "testdata", "pptx-tables", pageImage(t, d, 0), golden.Tolerance{})
}

// PowerPoint's built-in table styles the tests name, and one it does not
// have.
const (
	medium2Accent1    = "{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"
	dark2Accent1And2  = "{0660B408-B3CF-4A94-85FC-2B1E0A45F4A2}"
	light1Accent2     = "{0E3FDE45-AF77-4B5C-9715-49D594BDF05E}"
	unknownTableStyle = "{0C0C0C0C-AAAA-4444-8888-00000000DEAD}"
)

// slideCells are the cells of a slide's tables, table by table, as the
// slide writes them.
func slideCells(t *testing.T, page string) [][]string {
	t.Helper()
	var out [][]string
	for _, table := range strings.Split(page, "<table")[1:] {
		var cells []string
		for _, td := range strings.Split(table, "<td")[1:] {
			cells = append(cells, td[:strings.Index(td, ">")])
		}
		out = append(out, cells)
	}
	return out
}

// Every one of PowerPoint's 74 built-in table styles resolves, the 59
// derived ones from a base style that exists; an id PowerPoint does not
// have resolves to none.
func TestPowerPointsBuiltInTableStylesResolve(t *testing.T) {
	bases := pptxBaseTableStyles()
	if len(bases) != 15 || len(pptxDerivedTableStyles) != 59 {
		t.Fatalf("%d base and %d derived built-in styles, want 15 and 59", len(bases), len(pptxDerivedTableStyles))
	}
	c := &pptx{}
	for id, d := range pptxDerivedTableStyles {
		if _, ok := bases[d.base]; !ok {
			t.Errorf("%s derives from %s, which is no base style", id, d.base)
		}
		if _, ok := bases[id]; ok {
			t.Errorf("%s is both a base and a derived style", id)
		}
		if s, ok := c.tableStyle(id); !ok || s.n == nil {
			t.Errorf("%s does not resolve", id)
		}
	}
	for id := range bases {
		if _, ok := c.tableStyle(id); !ok {
			t.Errorf("base %s does not resolve", id)
		}
	}
	if _, ok := c.tableStyle(unknownTableStyle); ok {
		t.Errorf("%s resolves, want none", unknownTableStyle)
	}
}

// A slide's tables naming built-in styles the presentation does not
// define, with no tableStyles part, take PowerPoint's: Medium Style 2 -
// Accent 1 its header in lt1 on accent1 over a thick lt1 line, its
// banded rows in accent1's tints, its cells parted by thin lt1 lines;
// Dark Style 2 - Accent 1/Accent 2 its header on accent2, its body and
// total row on accent1's tint, the double line over its total row
// staying dk1; Light Style 1 - Accent 2 its header over an accent2
// line, its band in accent2 at a fifth. A table naming an unknown style
// draws a grid. The slide draws as its golden.
func TestASlidesTablesTakeTheBuiltInStylesTheyName(t *testing.T) {
	shapes := slideTable("2", 20, 20, 4, `firstRow="1" bandRow="1"><a:tableStyleId>`+medium2Accent1+`</a:tableStyleId>`) +
		slideTable("3", 20, 150, 3, `firstRow="1" lastRow="1"><a:tableStyleId>`+dark2Accent1And2+`</a:tableStyleId>`) +
		slideTable("4", 20, 250, 3, `firstRow="1" bandRow="1"><a:tableStyleId>`+light1Accent2+`</a:tableStyleId>`) +
		slideTable("5", 400, 20, 1, `firstRow="1"><a:tableStyleId>`+unknownTableStyle+`</a:tableStyleId>`)
	d, err := Load(slideDeck(t, shapes, "", nil))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("slide1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	tables := slideCells(t, string(b))
	if len(tables) != 4 {
		t.Fatalf("%d tables, want 4", len(tables))
	}
	for _, c := range []struct {
		table, cell int
		wants, unwanted []string
	}{
		{0, 0, []string{"background-color:#4472c4", "font-weight:bold", "color:#ffffff", "border-bottom:4px solid #ffffff"}, nil},
		{0, 3, []string{"background-color:#b4c7e7", "border-right:1.33px solid #ffffff", "color:#000000"}, []string{"font-weight:bold"}},
		{0, 4, []string{"background-color:#00b050"}, nil},
		{0, 6, []string{"background-color:#dae3f3"}, nil},
		{1, 0, []string{"background-color:#ed7d31", "font-weight:bold", "color:#ffffff"}, []string{"#4472c4"}},
		{1, 3, []string{"background-color:#dae3f3", "border-left:none"}, nil},
		{1, 6, []string{"background-color:#dae3f3", "font-weight:bold", "border-top:5.33px double #000000"}, nil},
		{2, 0, []string{"font-weight:bold", "border-bottom:1.33px solid #ed7d31", "border-top:1.33px solid #ed7d31"}, []string{"background-color"}},
		{2, 3, []string{"background-color:rgba(237,125,49,0.2)"}, nil},
		{2, 6, nil, []string{"background-color"}},
		{3, 0, []string{"border:1px solid #999"}, []string{"background-color", "font-weight"}},
	} {
		got := tables[c.table][c.cell]
		for _, want := range c.wants {
			if !strings.Contains(got, want) {
				t.Errorf("table %d cell %d is %q, want %s in it", c.table, c.cell, got, want)
			}
		}
		for _, bad := range c.unwanted {
			if strings.Contains(got, bad) {
				t.Errorf("table %d cell %d is %q, want no %s in it", c.table, c.cell, got, bad)
			}
		}
	}
	golden.Check(t, "testdata", "pptx-builtin-tables", pageImage(t, d, 0), golden.Tolerance{})
}

// A presentation that defines a built-in style's id itself draws its
// tables in its own definition, not PowerPoint's.
func TestAPresentationsOwnStyleOverridesTheBuiltInOne(t *testing.T) {
	styles := `<a:tblStyleLst xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" def="` + medium2Accent1 + `"><a:tblStyle styleId="` + medium2Accent1 + `" styleName="Mine">` +
		`<a:firstRow><a:tcStyle><a:fill><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></a:fill></a:tcStyle></a:firstRow></a:tblStyle></a:tblStyleLst>`
	deck := slideDeck(t, slideTable("2", 20, 20, 3, `firstRow="1" bandRow="1"><a:tableStyleId>`+medium2Accent1+`</a:tableStyleId>`), "", map[string]string{
		"ppt/tableStyles.xml": styles,
		"ppt/_rels/presentation.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rId1", "slide", "slides/slide1.xml") +
			pptxRel("rIdS", "tableStyles", "tableStyles.xml") + `</Relationships>`,
	})
	d, err := Load(deck)
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("slide1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	cells := slideCells(t, string(b))[0]
	if !strings.Contains(cells[0], "background-color:#ff0000") {
		t.Errorf("header cell is %q, want the presentation's red", cells[0])
	}
	for _, i := range []int{3, 6} {
		if strings.Contains(cells[i], "background-color") || strings.Contains(cells[i], "#ffffff") {
			t.Errorf("body cell %d is %q, want none of the built-in style's fills or lines", i, cells[i])
		}
	}
}
