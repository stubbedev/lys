package html

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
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
