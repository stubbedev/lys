package html

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/third_party/folio/raster"
)

// frozenWorkbook is a sheet of four rows of three values whose view
// freezes column A and rows 1 and 2.
func frozenWorkbook(t *testing.T) []byte {
	t.Helper()
	sheet := `<sheetViews><sheetView workbookViewId="0"><pane xSplit="1" ySplit="2" topLeftCell="B3" activePane="bottomRight" state="frozen"/></sheetView></sheetViews>` +
		rowsOfValues([]float64{1, 2, 3}, []float64{4, 5, 6}, []float64{7, 8, 9}, []float64{10, 11, 12})
	return workbookOf(t, [2]string{"Frozen", sheet})
}

// A sheet's frozen columns and rows end at a line, drawn right of the
// last frozen column and under the last frozen row, on cells with values
// and without; a sheet that splits its view without freezing it, or
// freezes nothing, draws none.
func TestASheetsFrozenPanesEndAtALine(t *testing.T) {
	d, err := Load(frozenWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	cells := cellStyles(string(b))
	for _, ref := range []string{"A1", "A3", "A4"} {
		if !strings.Contains(cells[ref], "border-right:"+xlsxFreezeLine) {
			t.Errorf("%s is %q, want the freeze line at its right", ref, cells[ref])
		}
	}
	for _, ref := range []string{"A2", "B2", "C2"} {
		if !strings.Contains(cells[ref], "border-bottom:"+xlsxFreezeLine) {
			t.Errorf("%s is %q, want the freeze line under it", ref, cells[ref])
		}
	}
	for _, ref := range []string{"B1", "B3", "C4"} {
		if strings.Contains(cells[ref], xlsxFreezeLine) {
			t.Errorf("%s is %q, want no freeze line", ref, cells[ref])
		}
	}
	golden.Check(t, "testdata", "xlsx-frozen", pageImage(t, d, 0), golden.Tolerance{})
	for _, pane := range []string{`<pane xSplit="2000" ySplit="1500" state="split"/>`, `<pane state="frozen"/>`, `<pane xSplit="-1" ySplit="NaN" state="frozen"/>`} {
		root, err := parseXML([]byte(`<worksheet ` + xlsxMain + `><sheetViews><sheetView>` + pane + `</sheetView></sheetViews></worksheet>`))
		if err != nil {
			t.Fatal(err)
		}
		if l := layoutOf(root, 3); l.frozenCols != 0 || l.frozenRows != 0 {
			t.Errorf("%s freezes %d columns and %d rows, want none", pane, l.frozenCols, l.frozenRows)
		}
	}
}

// zoomedWorkbook is two sheets alike, a link in B2 and values round
// it, the first shown at zoom percent.
func zoomedWorkbook(t *testing.T, zoom string) []byte {
	t.Helper()
	sheet := func(view string) string {
		return view + `<sheetData><row r="1"><c r="A1"><v>1</v></c></row><row r="2"><c r="B2" t="inlineStr"><is><t>Go</t></is></c></row>` +
			`<row r="3"><c r="C3"><v>3</v></c></row></sheetData><hyperlinks><hyperlink ref="B2" location="Plain!A1"/></hyperlinks>`
	}
	return workbookOf(t, [2]string{"Zoomed", sheet(`<sheetViews><sheetView zoomScale="` + zoom + `" workbookViewId="0"/></sheetViews>`)}, [2]string{"Plain", sheet("")})
}

// A sheet shown at a zoom draws that much larger, its links where its
// text lands, and pages as many times more; a zoom outside 10 to 400
// percent, or none, draws at its size. The zoomed page draws as its
// golden.
func TestASheetDrawsAtItsZoom(t *testing.T) {
	linkAt := func(d *Document, page int) raster.Rect {
		t.Helper()
		p, err := d.Page(page)
		if err != nil {
			t.Fatal(err)
		}
		links := p.Links()
		if len(links) != 1 {
			t.Fatalf("page %d has links %v, want one", page, links)
		}
		return links[0].Rect
	}
	d, err := Load(zoomedWorkbook(t, "200"))
	if err != nil {
		t.Fatal(err)
	}
	zoomed, plain := linkAt(d, 0), linkAt(d, 1)
	near := func(a, b float32) bool { return a-b < 0.5 && b-a < 0.5 }
	if !near(zoomed.X1-zoomed.X0, 2*(plain.X1-plain.X0)) || !near(zoomed.Y1-zoomed.Y0, 2*(plain.Y1-plain.Y0)) || !near(zoomed.Y0-plain.Y0, plain.Y0-pageTop(d)) {
		t.Errorf("the link at 200%% covers %v, at 100%% %v, want it twice as large and twice as far down", zoomed, plain)
	}
	golden.Check(t, "testdata", "xlsx-zoom", pageImage(t, d, 0), golden.Tolerance{})
	for _, zoom := range []string{"100", "5", "401", "NaN", ""} {
		d, err := Load(zoomedWorkbook(t, zoom))
		if err != nil {
			t.Fatal(err)
		}
		if a, b := linkAt(d, 0), linkAt(d, 1); a != b {
			t.Errorf("a zoom of %q covers %v, want %v as at 100%%", zoom, a, b)
		}
	}
}

// pageTop is how far down a page of d its column starts, in points.
func pageTop(d *Document) float32 {
	_, top, _, _ := d.natural.box()
	return float32(top * pxPerPoint)
}
