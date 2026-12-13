package html

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// listWorkbook is a sheet whose cells A1 to A3 offer a list, B1 a list
// whose drop-down is hidden, C1 to C3 whole numbers, column E a list
// over the whole column (E2 alone holding a value), and D2 a list its
// extensions name.
func listWorkbook(t *testing.T) []byte {
	sheet := `<sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Red</t></is></c></row><row r="2"><c r="E2"><v>7</v></c></row></sheetData>` +
		`<dataValidations count="4"><dataValidation type="list" allowBlank="1" sqref="A1:A3"><formula1>"Red,Green,Blue"</formula1></dataValidation>` +
		`<dataValidation type="list" showDropDown="1" sqref="B1"><formula1>"x,y"</formula1></dataValidation>` +
		`<dataValidation type="whole" sqref="C1:C3"><formula1>1</formula1><formula2>9</formula2></dataValidation>` +
		`<dataValidation type="list" sqref="E1:E1048576"><formula1>$A$1:$A$3</formula1></dataValidation></dataValidations>` +
		`<extLst><ext uri="{CCE6A557-97BC-4b89-ADB6-D9C93CAAB3DF}" xmlns:x14="http://schemas.microsoft.com/office/spreadsheetml/2009/9/main">` +
		`<x14:dataValidations count="1" xmlns:xm="http://schemas.microsoft.com/office/excel/2006/main"><x14:dataValidation type="list"><x14:formula1><xm:f>Other!$A$1:$A$2</xm:f></x14:formula1>` +
		`<xm:sqref>D2</xm:sqref></x14:dataValidation></x14:dataValidations></ext></extLst>`
	return workbookOf(t, [2]string{"Lists", sheet})
}

// A cell a list validation covers shows the list's drop-down button,
// those its extensions name among them, a list over a whole column on
// the cells that hold values, their values clear of it; a list whose
// drop-down is hidden, and any
// other validation, show none. The page draws as its golden.
func TestAListValidationsCellsShowItsDropDown(t *testing.T) {
	d, err := Load(listWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	pics := sparkPictures(t, d, string(b))
	for _, ref := range []string{"A1", "A2", "A3", "D2", "E2"} {
		if !strings.Contains(pics[ref], `fill="#f0f0f0"`) || !strings.Contains(pics[ref], "<path") {
			t.Errorf("%s shows no drop-down: %q", ref, pics[ref])
		}
	}
	if cells := cellStyles(string(b)); !strings.Contains(cells["E2"], "padding-right:18px") {
		t.Errorf("E2's value runs under its drop-down: %s", cells["E2"])
	}
	for _, ref := range []string{"B1", "C1", "C2", "E1", "E3"} {
		if pic, ok := pics[ref]; ok {
			t.Errorf("%s shows %s, want no drop-down", ref, pic)
		}
	}
	golden.Check(t, "testdata", "xlsx-lists", pageImage(t, d, 0), golden.Tolerance{})
}

// A list over a sheet's every cell marks the cells that hold values,
// as many as there are, never each cell of the range.
func TestAListOverAWholeSheetMarksItsValues(t *testing.T) {
	root, err := parseXML([]byte(`<worksheet ` + xlsxMain + `><dataValidations><dataValidation type="list" sqref="A1:FAN1048576 B2"><formula1>"a"</formula1></dataValidation></dataValidations></worksheet>`))
	if err != nil {
		t.Fatal(err)
	}
	vals := map[[2]int]xlsxValue{{3, 9}: {num: 1, isNum: true}, {0, 2}: {text: "x"}}
	if got := listCells(root, vals); len(got) != 3 || got[0] != [2]int{0, 2} || got[1] != [2]int{3, 9} || got[2] != [2]int{1, 2} {
		t.Errorf("the list marks %v, want A2, D9 and B2", got)
	}
}
