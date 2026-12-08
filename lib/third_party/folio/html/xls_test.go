package html

import (
	"errors"
	"image/color"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/cfb/cfbtest"
	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/metafile/metafiletest"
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
		"neither":   {cfbtest.Build([]cfbtest.File{{Path: "Other", Data: make([]byte, 64)}}, 9), "no Word document, Excel workbook or PowerPoint presentation"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Load(c.file)
			if !errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), c.want) {
				t.Errorf("opening it fails with %v, want unsupported: %s", err, c.want)
			}
		})
	}
}

// An Excel 97 workbook draws the pictures its sheets place, in the
// encodings its blip store keeps them: each at the frame its anchor
// gives, a PNG and an EMF metafile alike. A picture whose blip the
// workbook does not store, and one anchored off the sheet, place
// nothing.
func TestAnExcelBinaryWorkbookDrawsItsPictures(t *testing.T) {
	d, err := Load(xlstest.Build(xlstest.Book{
		Sheets: []xlstest.Sheet{{Name: "Data", Records: [][]byte{
			xlstest.Label(0, 0, 0, "Top"),
			xlstest.Drawing(
				xlstest.Placed{Blip: 1, Anchor: [8]int{1, 0, 1, 0, 3, 0, 4, 0}},
				xlstest.Placed{Blip: 2, Anchor: [8]int{4, 512, 5, 128, 6, 512, 7, 0}},
				xlstest.Placed{Blip: 9, Anchor: [8]int{0, 0, 0, 0, 1, 0, 1, 0}},
				xlstest.Placed{Blip: 1, Anchor: [8]int{300, 0, 0, 0, 301, 0, 1, 0}},
			),
		}}},
		Pictures: [][]byte{metafiletest.EMF(), []byte(pngOf(t, 8, 8, color.NRGBA{G: 255, A: 255}))},
	}))
	if err != nil {
		t.Fatal(err)
	}
	body, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(body)
	for _, want := range []string{
		`<div class="drawing" style="left:64px;top:20px;width:128px;height:60px"><img src="xl/media/image1.emf"`,
		`<div class="drawing" style="left:288px;top:110px;width:128px;height:30px"><img src="xl/media/image2.png"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the sheet holds no\n%s\nin\n%s", want, page)
		}
	}
	if n := strings.Count(page, `class="drawing"`); n != 2 {
		t.Errorf("%d pictures are placed, want 2:\n%s", n, page)
	}
	img := pageImage(t, d, 0)
	red, green := 0, 0
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			switch {
			case c.R > 200 && c.G < 50 && c.B < 50:
				red++
			case c.G > 200 && c.R < 50 && c.B < 50:
				green++
			}
		}
	}
	if red < 128*60/4 || green < 128*25 {
		t.Errorf("the page draws %d red and %d green pixels, want the EMF drawn at about 128x60 and the PNG at 128x30", red, green)
	}
	golden.Check(t, "testdata", "xls-pictures", img, golden.Tolerance{})
}

// A sheet whose drawing is cut short, one whose drawing holds no
// picture frame, and one that places a blip no store keeps, draw their
// cells and no picture, each without failing.
func TestAnExcelBinaryWorkbookOfNoPictureDrawsNone(t *testing.T) {
	cut := xlstest.Drawing(xlstest.Placed{Blip: 1, Anchor: [8]int{0, 0, 0, 0, 2, 0, 2, 0}})
	placed := xlstest.Placed{Blip: 1, Anchor: [8]int{0, 0, 0, 0, 2, 0, 2, 0}}
	for name, records := range map[string][][]byte{
		"cut":              {cut[:len(cut)-6]},
		"no picture frame": {xlstest.Drawing()},
		"no blip stored":   {xlstest.Drawing(placed)},
	} {
		t.Run(name, func(t *testing.T) {
			records = append([][]byte{xlstest.Label(0, 0, 0, "Top")}, records...)
			d, err := Load(xlstest.Build(xlstest.Book{Sheets: []xlstest.Sheet{{Name: "Data", Records: records}}}))
			if err != nil {
				t.Fatal(err)
			}
			body, err := d.Read("sheet1.xhtml")
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(body), `class="drawing"`) {
				t.Errorf("the sheet places a picture:\n%s", body)
			}
			if !strings.Contains(string(body), "Top") {
				t.Errorf("the sheet draws no cell:\n%s", body)
			}
		})
	}
}

// An Excel 97 workbook, however damaged, opens or fails, and its pages
// lay out and draw.
func FuzzExcelBinaryWorkbook(f *testing.F) {
	f.Add(xlstest.Sample())
	f.Add(xlstest.Build(xlstest.Book{
		Sheets: []xlstest.Sheet{{Name: "Data", Records: [][]byte{
			xlstest.Label(0, 0, 0, "Top"),
			xlstest.Drawing(xlstest.Placed{Blip: 1, Anchor: [8]int{1, 0, 1, 0, 3, 0, 4, 0}}),
		}}},
		Pictures: [][]byte{metafiletest.EMF()},
	}))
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

// A workbook's hidden and very hidden sheets, which Excel does not show,
// are left out of its pages and its outline, a .xlsx's and a .xls's
// alike; its shown sheets keep their pages and their links.
func TestAWorkbooksHiddenSheetsAreLeftOut(t *testing.T) {
	const ws = `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"`
	cell := func(text string) string {
		return `<worksheet ` + xlsxMain + `><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>` + text + `</t></is></c></row></sheetData></worksheet>`
	}
	xlsx := zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"xl/workbook.xml": `<workbook ` + xlsxMain + `><sheets><sheet name="Shown" sheetId="1" r:id="rId1"/>` +
			`<sheet name="Hidden" sheetId="2" state="hidden" r:id="rId2"/><sheet name="Gone" sheetId="3" state="veryHidden" r:id="rId3"/>` +
			`<sheet name="Last" sheetId="4" r:id="rId4"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rId1" ` + ws + ` Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" ` + ws + ` Target="worksheets/sheet2.xml"/><Relationship Id="rId3" ` + ws + ` Target="worksheets/sheet3.xml"/>` +
			`<Relationship Id="rId4" ` + ws + ` Target="worksheets/sheet4.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml": cell("Shown sheet"),
		"xl/worksheets/sheet2.xml": cell("Hidden sheet"),
		"xl/worksheets/sheet3.xml": cell("Very hidden sheet"),
		"xl/worksheets/sheet4.xml": cell("Last sheet"),
	})
	for name, c := range map[string]struct {
		file  []byte
		names string
	}{
		"xlsx": {xlsx, "Shown,Last"},
		"xls":  {xlstest.Sample(), "Data,Other"},
	} {
		t.Run(name, func(t *testing.T) {
			d, err := Load(c.file)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, o := range d.Outline() {
				names = append(names, o.Title)
			}
			if strings.Join(names, ",") != c.names || len(d.Spine()) != 2 {
				t.Errorf("the workbook shows sheets %q in %d pages, want %s", names, len(d.Spine()), c.names)
			}
			text, err := d.Text()
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(text, "Hidden sheet") || strings.Contains(text, "Very hidden sheet") {
				t.Errorf("the workbook reads %q, with a hidden sheet's cell", text)
			}
		})
	}
}
