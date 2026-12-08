package html

import (
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/cfb/cfbtest"
	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/third_party/folio/html/xlstest"
)

// An Excel 97 workbook reads as Excel lays it out: its sheets as pages
// named in its outline, its title from its summary information; its
// cells' values each as their formats write them, numbers, logicals,
// errors and formulas' cached results; a string continued across
// records whole; rich text in its runs' fonts; fills in its own
// palette, borders, alignment; its column widths and hidden columns and
// rows, a tall row, merged cells, links out and in, and a sheet without
// gridlines. The first sheet draws as its golden.
func TestAnExcelBinaryWorkbookReads(t *testing.T) {
	d, err := Load(xlstest.Sample())
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind() != KindXLS {
		t.Errorf("the workbook is %v, want XLS", d.Kind())
	}
	if got := d.Metadata().Title; got != "Ledger" {
		t.Errorf("the workbook's title is %q, want Ledger", got)
	}
	var names []string
	for _, o := range d.Outline() {
		names = append(names, o.Title)
	}
	if strings.Join(names, ",") != "Data,Other" {
		t.Errorf("the outline names sheets %q, want Data and Other", names)
	}
	plain, _ := pageText(t, d, 0)
	for _, want := range []string{"Name", "Æble € and a longer string that crosses the record", "3.14", "42", "12.34", "TRUE", "#DIV/0!",
		"2023-03-15", "cached text", "Bold then italic", "Filled", "Linked", "To Other", "Merged"} {
		if !strings.Contains(plain, want) {
			t.Errorf("the first sheet reads %q, want %q in it", plain, want)
		}
	}
	for _, not := range []string{"999", "Hidden row"} {
		if strings.Contains(plain, not) {
			t.Errorf("the first sheet reads %q, with %q its hidden column or row holds", plain, not)
		}
	}
	body, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`font-weight:bold`, `text-align:center`, `background-color:#ff8000`, `border-top:2px solid #000000`,
		`border-bottom:3px double #000000`, `<a href="https://example.com/x">`, `href="sheet2.xhtml#r1"`, `colspan="2" rowspan="2"`,
		`height:40px`, `width:140px`, `width:350px`, `<span style="font-style:italic;color:#ff0000`, `<table class="grid">`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("the first sheet's markup lacks %q:\n%s", want, body)
		}
	}
	other, _ := d.Read("sheet2.xhtml")
	if strings.Contains(string(other), `class="grid"`) || !strings.Contains(string(other), "Second sheet") {
		t.Errorf("the second sheet is not its one cell without gridlines:\n%s", other)
	}
	golden.Check(t, "testdata", "xls-sheet", pageImage(t, d, 0), golden.Tolerance{})
}

// A workbook that says it is encrypted, an Excel 5 workbook and a
// compound file of neither a document nor a workbook are not read, each
// for its reason.
func TestAnExcelBinaryWorkbookFolioCannotReadSaysWhy(t *testing.T) {
	for name, c := range map[string]struct {
		file []byte
		want string
	}{
		"encrypted": {xlstest.Build(xlstest.Book{Encrypted: true, Sheets: []xlstest.Sheet{{Name: "S"}}}), "encrypted"},
		"Excel 5":   {cfbtest.Build([]cfbtest.File{{Path: "Book", Data: make([]byte, 64)}}, 9), "Excel 5"},
		"neither":   {cfbtest.Build([]cfbtest.File{{Path: "Other", Data: make([]byte, 64)}}, 9), "no Word document or Excel workbook"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Load(c.file)
			if !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), c.want) {
				t.Errorf("opening it fails with %v, want unsupported: %s", err, c.want)
			}
		})
	}
}

// An Excel 97 workbook, however damaged, opens or fails, and its pages
// lay out and draw.
func FuzzExcelBinaryWorkbook(f *testing.F) {
	f.Add(xlstest.Sample())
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
