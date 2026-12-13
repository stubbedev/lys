package html

import (
	"archive/zip"
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/folio/raster"
)

// zipOf is a zip archive of files, by name.
func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(files[name])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

const (
	xlsxMain = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	relsNS   = `xmlns="http://schemas.openxmlformats.org/package/2006/relationships"`
)

// linkedWorkbook is a workbook of two sheets, Links and "Sheet 2", the
// first linking out to https://example.org/ from A1, to B3 of the
// second from A2, back to its own A1 through a defined name from A3,
// and through HYPERLINK formulas to A1 of the second (A4) and out to an
// address with an ampersand (A5); A6 links to a sheet the workbook does
// not have, A7's HYPERLINK computes its target, and A8 is plain.
func linkedWorkbook(t *testing.T) []byte {
	t.Helper()
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"xl/workbook.xml": `<workbook ` + xlsxMain + `><sheets>` +
			`<sheet name="Links" sheetId="1" r:id="rId1"/><sheet name="Sheet 2" sheetId="2" r:id="rId2"/></sheets>` +
			`<definedNames><definedName name="Home">Links!$A$1</definedName></definedNames></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships ` + relsNS + `>` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml": `<worksheet ` + xlsxMain + `><sheetData>` +
			`<row r="1"><c r="A1" t="inlineStr"><is><t>Out</t></is></c></row>` +
			`<row r="2"><c r="A2" t="inlineStr"><is><t>Across</t></is></c></row>` +
			`<row r="3"><c r="A3" t="inlineStr"><is><t>Named</t></is></c></row>` +
			`<row r="4"><c r="A4" t="str"><f>HYPERLINK("#'Sheet 2'!A1","Formula in")</f><v>Formula in</v></c></row>` +
			`<row r="5"><c r="A5" t="str"><f>_xlfn.HYPERLINK("https://example.com/?a=1&amp;b=""2""", "Formula out")</f><v>Formula out</v></c></row>` +
			`<row r="6"><c r="A6" t="inlineStr"><is><t>Nowhere</t></is></c></row>` +
			`<row r="7"><c r="A7" t="str"><f>HYPERLINK(B7,"Computed")</f><v>Computed</v></c></row>` +
			`<row r="8"><c r="A8" t="inlineStr"><is><t>Plain</t></is></c></row>` +
			`</sheetData><hyperlinks>` +
			`<hyperlink ref="A1" r:id="rId1"/>` +
			`<hyperlink ref="A2" location="'Sheet 2'!$B$3"/>` +
			`<hyperlink ref="A3" location="Home"/>` +
			`<hyperlink ref="A6" location="Missing!A1"/>` +
			`</hyperlinks></worksheet>`,
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships ` + relsNS + `>` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.org/" TargetMode="External"/></Relationships>`,
		"xl/worksheets/sheet2.xml": `<worksheet ` + xlsxMain + `><sheetData>` +
			`<row r="1"><c r="A1" t="inlineStr"><is><t>Second</t></is></c></row>` +
			`<row r="3"><c r="B3" t="inlineStr"><is><t>Target</t></is></c></row>` +
			`</sheetData></worksheet>`,
	})
}

// A workbook's hyperlinks are links on their cells' text: out of it
// through a relationship or a HYPERLINK formula, and to a sheet's row by
// location, defined name or a formula's "#" target, each leading to the
// page that row shows on. A link to a sheet the workbook lacks, and a
// HYPERLINK whose target is computed, are no links.
func TestAWorkbooksHyperlinksAreLinks(t *testing.T) {
	d, err := Load(linkedWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	if d.NumPages() != 2 {
		t.Fatalf("the workbook lays out as %d pages, want one for each sheet", d.NumPages())
	}
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	var got []Link
	for _, l := range p.Links() {
		l.Rect = raster.Rect{}
		got = append(got, l)
	}
	want := []Link{
		{URI: "https://example.org/"},
		{Path: "sheet2.xhtml", Fragment: "r3"},
		{Path: "sheet1.xhtml", Fragment: "r1"},
		{Path: "sheet2.xhtml", Fragment: "r1"},
		{URI: `https://example.com/?a=1&b="2"`},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("the first sheet links %+v, want %+v", got, want)
	}
	links := p.Links()
	for i := 1; i < len(links); i++ {
		if links[i].Rect.Y0 <= links[i-1].Rect.Y0 {
			t.Errorf("link %d at %v is not below link %d at %v: the links are not over their own rows", i+1, links[i].Rect, i, links[i-1].Rect)
		}
	}
	if page := d.PageOf("sheet2.xhtml", "r3"); page != 1 {
		t.Errorf("row 3 of the second sheet is on page %d, want 2", page+1)
	}
}

// The place a location names is a sheet's row, or the sheet for a
// place outside the rows it names, and nowhere for a sheet the workbook
// lacks; a HYPERLINK's literal target is read with its quotes undone,
// and any other argument is none.
func TestAPlaceIsTheRowItStartsIn(t *testing.T) {
	c := &xlsx{paths: map[string]string{"sheet 2": "s2.xhtml", "it's": "s3.xhtml"}, names: map[string]string{"top": "'Sheet 2'!$A$1:$B$2"}}
	for loc, want := range map[string]string{
		"'Sheet 2'!B7":    "s2.xhtml#r7",
		"#'sheet 2'!$C$9": "s2.xhtml#r9",
		"'It''s'!A2:B4":   "s3.xhtml#r2",
		"A5":              "self.xhtml#r5",
		"Top":             "s2.xhtml#r1",
		"'Sheet 2'!Col":   "s2.xhtml",
		"Missing!A1":      "",
		"'Unclosed!A1":    "self.xhtml",
	} {
		if got := c.place(loc, "self.xhtml"); got != want {
			t.Errorf("%q is %q, want %q", loc, got, want)
		}
	}
	for src, want := range map[string]string{
		`"a""b", "x")`: `a"b`,
		`"plain")`:     "plain",
		`B2, "x")`:     "",
		`"open`:        "",
		`"x" & "y")`:   "",
	} {
		got, ok := xlsxStringArg(src)
		if got != want || ok != (want != "") {
			t.Errorf("%q reads %q, %v, want %q", src, got, ok, want)
		}
	}
}

// No location or formula text makes the link readers fail other than
// by leading nowhere.
func FuzzPlaceAndFormulaLink(f *testing.F) {
	for _, s := range []string{"'Sheet 2'!$B$3", "#Links!A1", "Home", "'It''s'!A1:B2", "'", "!", "A0"} {
		f.Add(s, `HYPERLINK("`+s+`","x")`)
	}
	c := &xlsx{paths: map[string]string{"links": "sheet1.xhtml", "sheet 2": "sheet2.xhtml"}, names: map[string]string{"home": "Links!$A$1"}}
	f.Fuzz(func(t *testing.T, loc, formula string) {
		if got := c.place(loc, "self.xhtml"); got != "" && !strings.HasSuffix(strings.SplitN(got, "#", 2)[0], ".xhtml") {
			t.Errorf("%q leads to %q, no page", loc, got)
		}
		c.formulaLink(&xnode{kids: []*xnode{{name: "f", text: formula}}}, "self.xhtml")
	})
}

// A workbook, however damaged, opens or fails, and its pages lay out
// and say where they lead.
func FuzzWorkbook(f *testing.F) {
	f.Add(linkedWorkbook(&testing.T{}))
	f.Add(styledWorkbook(&testing.T{}))
	f.Add(notedWorkbook(&testing.T{}))
	f.Add(ruledWorkbook(&testing.T{}))
	f.Add(pictureWorkbook(&testing.T{}))
	f.Add(sparkWorkbook(&testing.T{}))
	f.Add(listWorkbook(&testing.T{}))
	f.Add(tableWorkbook(&testing.T{}))
	f.Add(frozenWorkbook(&testing.T{}))
	f.Add(zoomedWorkbook(&testing.T{}, "250"))
	f.Add(shapeWorkbook(&testing.T{}))
	f.Add(diagramWorkbook(&testing.T{}))
	f.Add(regionMapWorkbook(&testing.T{}, true))
	f.Add(controlWorkbook(&testing.T{}))
	f.Add(pivotWorkbook(&testing.T{}))
	f.Add(pivotLinesWorkbook(&testing.T{}))
	f.Add(slicerWorkbook(&testing.T{}, "SlicerStyleDark2", "7"))
	f.Add(fontLabelWorkbook(&testing.T{}))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Load(data)
		if err != nil {
			return
		}
		defer d.Close()
		for i := range min(d.NumPages(), 4) {
			if p, err := d.Page(i); err == nil {
				p.Links()
			}
		}
	})
}
