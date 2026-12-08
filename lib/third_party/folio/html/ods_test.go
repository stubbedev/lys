package html

import (
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/third_party/folio/html/odstest"
)

// An OpenDocument spreadsheet reads as its application lays it out,
// packaged or flat: its shown sheets as pages, its hidden one left out,
// its title; each cell's text as its format wrote it, numbers, dates
// and logicals right-aligned; cell styles' emphasis, alignment, fill
// and borders; columns' widths, a hidden column and row, a tall row, a
// spanning cell, links out and to another sheet; and the empty rows and
// columns repeated to the grid's end left out. The packaged first sheet
// draws as its golden.
func TestAnOpenDocumentSpreadsheetReads(t *testing.T) {
	for name, data := range map[string][]byte{"ods": odstest.Sample(), "fods": odstest.Flat()} {
		t.Run(name, func(t *testing.T) {
			d, err := Load(data)
			if err != nil {
				t.Fatal(err)
			}
			if d.Kind() != KindODS || d.Metadata().Title != "Ledger" {
				t.Errorf("the workbook is %v titled %q, want ODS titled Ledger", d.Kind(), d.Metadata().Title)
			}
			var names []string
			for _, o := range d.Outline() {
				names = append(names, o.Title)
			}
			if strings.Join(names, ",") != "Data,Other" {
				t.Errorf("the outline names sheets %q, want Data and Other", names)
			}
			plain, _ := pageText(t, d, 0)
			for _, want := range []string{"Header", "inline", "3.14", "12.5%", "03/15/23", "TRUE", "Filled", "red", "Link", "To Other"} {
				if !strings.Contains(plain, want) {
					t.Errorf("the first sheet reads %q, want %q in it", plain, want)
				}
			}
			for _, not := range []string{"999", "Hidden row", "Hidden sheet"} {
				if strings.Contains(plain, not) {
					t.Errorf("the first sheet reads %q, with %q", plain, not)
				}
			}
			body, _ := d.Read("sheet1.xhtml")
			for _, want := range []string{`font-weight:bold`, `text-align:center">Header`, `text-align:right">3.14`, `colspan="2"`,
				`background-color:#ffff00">Filled`, `border-top:1px solid #0000ff`, `font-style:italic;color:#ff0000`, `width:192px`, `height:48px`,
				`<a href="https://example.com/s">Link</a>`, `<a href="sheet2.xhtml#r1">To Other</a>`} {
				if !strings.Contains(string(body), want) {
					t.Errorf("the first sheet's markup lacks %q:\n%s", want, body)
				}
			}
			if n := strings.Count(string(body), "<tr "); n > 8 {
				t.Errorf("the first sheet writes %d rows, want its few, not the grid's repeated end", n)
			}
			if name == "ods" {
				golden.Check(t, "testdata", "ods-sheet", pageImage(t, d, 0), golden.Tolerance{})
			}
		})
	}
}

// A spreadsheet package of no content, and one whose body holds no
// spreadsheet, are invalid.
func TestAnOpenDocumentSpreadsheetWithoutItsSheetsIsInvalid(t *testing.T) {
	empty := zipOf(t, map[string]string{"mimetype": "application/vnd.oasis.opendocument.spreadsheet"})
	if _, err := Load(empty); !errors.Is(err, ErrInvalid) {
		t.Errorf("a spreadsheet package of no content opens with %v, want invalid", err)
	}
	bare := zipOf(t, map[string]string{"mimetype": "application/vnd.oasis.opendocument.spreadsheet",
		"content.xml": `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"><office:body/></office:document-content>`})
	if _, err := Load(bare); !errors.Is(err, ErrInvalid) {
		t.Errorf("a spreadsheet package of no spreadsheet body opens with %v, want invalid", err)
	}
}

// An OpenDocument spreadsheet, however damaged, opens or fails, and its
// pages lay out and draw.
func FuzzOpenDocumentSpreadsheet(f *testing.F) {
	f.Add(odstest.Flat())
	f.Add(odstest.Sample())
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
