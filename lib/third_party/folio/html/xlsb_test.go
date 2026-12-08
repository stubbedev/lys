package html

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/third_party/folio/html/xlsbtest"
)

// An Excel binary workbook reads as Excel lays it out: its shown sheets
// as pages named in its outline, its hidden one left out, its title from
// its core properties; its cells' values each as their formats write
// them, numbers, logicals, errors and formulas' cached results; shared
// strings, rich text in its runs' fonts; fills, borders and alignment;
// a column's width, a hidden row, a tall row, a merged range, links out
// and in; and a sheet without gridlines. The first sheet draws as its
// golden.
func TestAnExcelBinaryRecordWorkbookReads(t *testing.T) {
	d, err := Load(xlsbtest.Sample())
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind() != KindXLSB {
		t.Errorf("the workbook is %v, want XLSB", d.Kind())
	}
	if d.Metadata().Title != "Ledger" {
		t.Errorf("the workbook's title is %q, want Ledger", d.Metadata().Title)
	}
	var names []string
	for _, o := range d.Outline() {
		names = append(names, o.Title)
	}
	if strings.Join(names, ",") != "Data,Other" {
		t.Errorf("the outline names sheets %q, want Data and Other", names)
	}
	plain, _ := pageText(t, d, 0)
	for _, want := range []string{"Header", "inline", "12.5%", "42", "TRUE", "#DIV/0!", "3", "cached", "Rich text", "Filled", "Link", "To Other"} {
		if !strings.Contains(plain, want) {
			t.Errorf("the first sheet reads %q, want %q in it", plain, want)
		}
	}
	if strings.Contains(plain, "Hidden row") {
		t.Errorf("the first sheet reads %q, with its hidden row", plain)
	}
	body, _ := d.Read("sheet1.xhtml")
	for _, want := range []string{`font-weight:bold`, `text-align:center`, `background-color:#ffff00`, `border-top:1px solid #000000`,
		`<span style="font-style:italic;color:#ff0000`, `width:140px`, `height:40px`, `<a href="https://example.com/b">Link</a>`,
		`href="sheet2.xhtml#r1"`, `colspan="2" rowspan="2"`, `<table class="grid">`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("the first sheet's markup lacks %q:\n%s", want, body)
		}
	}
	other, _ := d.Read("sheet2.xhtml")
	if strings.Contains(string(other), `class="grid"`) || !strings.Contains(string(other), "Second sheet") {
		t.Errorf("the second sheet is not its one cell without gridlines:\n%s", other)
	}
	text, _ := d.Text()
	if strings.Contains(text, "Hidden sheet") {
		t.Error("the workbook reads its hidden sheet")
	}
	golden.Check(t, "testdata", "xlsb-sheet", pageImage(t, d, 0), golden.Tolerance{})
}

// An Excel binary workbook whose workbook relationships are missing, or
// whose records are cut short, fails or reads what it holds, never more.
func TestAnExcelBinaryRecordWorkbookDamagedFailsOrReadsWhatItHolds(t *testing.T) {
	bare := zipOf(t, map[string]string{"xl/workbook.bin": string(xlsbtest.Record(156, nil))})
	if _, err := Load(bare); err == nil {
		t.Error("a workbook of no relationships opens, want it invalid")
	}
	cut := xlsbtest.Build(xlsbtest.Book{Sheets: []xlsbtest.Sheet{{Name: "Cut", Records: [][]byte{
		xlsbtest.Row(0, 300, false, false), xlsbtest.Text(0, 0, "Kept"), xlsbtest.Text(1, 0, "Lost")[:9],
	}}}})
	d, err := Load(cut)
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := pageText(t, d, 0)
	if !strings.Contains(plain, "Kept") || strings.Contains(plain, "Lost") {
		t.Errorf("the cut sheet reads %q, want Kept and not the cut record", plain)
	}
}

// An Excel binary workbook, however damaged, opens or fails, and its
// pages lay out and draw.
func FuzzExcelBinaryRecordWorkbook(f *testing.F) {
	f.Add(xlsbtest.Sample())
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Load(data)
		if err != nil {
			return
		}
		for i := range min(d.NumPages(), 2) {
			if p, err := d.Page(i); err == nil {
				if _, err := p.ImageDPI(24); err != nil {
					continue
				}
			}
		}
	})
}
