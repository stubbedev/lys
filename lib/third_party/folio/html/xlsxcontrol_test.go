package html

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// controlWorkbook is a sheet of form controls as Excel writes them: a
// ticked check box, a chosen and an unchosen option button, a button
// and a drop-down of A1 to A3 showing its second item, each listed in
// the sheet's controls with its ctrlProp part and labelled by its
// legacy drawing; and, only in the legacy drawing, a mixed check box,
// a group box and a list showing its third item.
func controlWorkbook(t *testing.T) []byte {
	t.Helper()
	const x14 = `xmlns:x14="http://schemas.microsoft.com/office/spreadsheetml/2009/9/main" xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing"`
	marker := func(tag string, col, colOff, row, rowOff int) string {
		return `<x14:` + tag + `><xdr:col>` + itoa(col) + `</xdr:col><xdr:colOff>` + itoa(colOff*emuPerPixel) + `</xdr:colOff><xdr:row>` + itoa(row) + `</xdr:row><xdr:rowOff>` + itoa(rowOff*emuPerPixel) + `</xdr:rowOff></x14:` + tag + `>`
	}
	type ctl struct {
		id, name, props string
		row             int
	}
	listed := []ctl{
		{"1025", "Check Box 1", `objectType="CheckBox" checked="Checked"`, 4},
		{"1026", "Option Button 2", `objectType="Radio" checked="Checked"`, 6},
		{"1027", "Option Button 3", `objectType="Radio"`, 8},
		{"1028", "Button 4", `objectType="Button"`, 10},
		{"1029", "Drop Down 5", `objectType="Drop" dropLines="8" fmlaRange="$A$1:$A$3" sel="2"`, 12},
	}
	var controls, rels, vml strings.Builder
	files := map[string]string{}
	for i, k := range listed {
		rid := "rIdC" + itoa(i)
		controls.WriteString(`<mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice Requires="x14"><x14:control shapeId="` + k.id + `" r:id="` + rid + `" name="` + k.name + `">` +
			`<x14:controlPr defaultSize="0" autoPict="0"><x14:anchor moveWithCells="1">` + marker("from", 1, 5, k.row, 2) + marker("to", 3, 0, k.row+1, 18) + `</x14:anchor></x14:controlPr></x14:control></mc:Choice></mc:AlternateContent>`)
		rels.WriteString(`<Relationship Id="` + rid + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/ctrlProp" Target="../ctrlProps/ctrlProp` + itoa(i) + `.xml"/>`)
		files["xl/ctrlProps/ctrlProp"+itoa(i)+".xml"] = `<formControlPr xmlns="http://schemas.microsoft.com/office/spreadsheetml/2009/9/main" ` + k.props + `/>`
		label := strings.Replace(k.name, " Box", "", 1)
		if k.id == "1025" {
			label = "Ticked"
		}
		vml.WriteString(`<v:shape id="_x0000_s` + k.id + `" type="#_x0000_t201" style="position:absolute"><v:textbox><div><font>` + label + `</font></div></v:textbox>` +
			`<x:ClientData ObjectType="Pict"/></v:shape>`)
	}
	vml.WriteString(`<v:shape id="_x0000_s2001"><v:textbox><div><font>Half done</font></div></v:textbox><x:ClientData ObjectType="Checkbox"><x:Anchor>4, 5, 4, 2, 6, 0, 5, 18</x:Anchor><x:Checked>2</x:Checked></x:ClientData></v:shape>`)
	vml.WriteString(`<v:shape id="_x0000_s2002"><v:textbox><div><font>Options</font></div></v:textbox><x:ClientData ObjectType="GBox"><x:Anchor>4, 0, 6, 0, 7, 0, 10, 0</x:Anchor></x:ClientData></v:shape>`)
	vml.WriteString(`<v:shape id="_x0000_s2003"><x:ClientData ObjectType="List"><x:Anchor>4, 0, 11, 0, 6, 0, 15, 0</x:Anchor><x:FmlaRange>$A$1:$A$3</x:FmlaRange><x:Sel>3</x:Sel></x:ClientData></v:shape>`)
	vml.WriteString(`<v:shape id="_x0000_s2004"><x:ClientData ObjectType="Note"><x:Anchor>4, 0, 11, 0, 6, 0, 15, 0</x:Anchor></x:ClientData></v:shape>`)
	files["xl/drawings/vmlDrawing1.vml"] = `<xml xmlns:v="urn:schemas-microsoft-com:vml" xmlns:o="urn:schemas-microsoft-com:office:office" xmlns:x="urn:schemas-microsoft-com:office:excel">` + vml.String() + `</xml>`
	files["xl/worksheets/_rels/sheet1.xml.rels"] = `<Relationships ` + relsNS + `>` + rels.String() +
		`<Relationship Id="rIdV" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/vmlDrawing" Target="../drawings/vmlDrawing1.vml"/></Relationships>`
	sheet := `<sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Small</t></is></c></row><row r="2"><c r="A2" t="inlineStr"><is><t>Medium</t></is></c></row>` +
		`<row r="3"><c r="A3" t="inlineStr"><is><t>Large</t></is></c></row><row r="16"><c r="A16"><v>0</v></c></row></sheetData>` +
		`<legacyDrawing r:id="rIdV"/><controls>` + controls.String() + `</controls>`
	return workbookWith(t, files, "", [2]string{"Form", strings.Replace(sheet, "<sheetData>", "<sheetData>", 1)})
}

// A sheet's form controls draw in their state where they lie: a check
// box ticked, an option button chosen and one not, a button with its
// label, a drop-down showing its selected item, all labelled by the
// legacy drawing; and those only the legacy drawing holds, a mixed
// check box, a group box and a list highlighting its selected item; a
// note is no control; the grid reaches under them. The page draws as
// its golden.
func TestASheetsFormControlsDrawInTheirState(t *testing.T) {
	d, err := Load(controlWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	pics := map[string]string{}
	for _, alt := range []string{"Ticked", "Option Button 2", "Option Button 3", "Button 4", "Drop Down 5", "Half done", "Options", ""} {
		i := strings.Index(page, `alt="`+alt+`"`)
		if i < 0 {
			t.Fatalf("the sheet draws no control %q:\n%s", alt, page)
		}
		j := strings.LastIndex(page[:i], `src="`)
		name := page[j+5 : j+5+strings.IndexByte(page[j+5:], '"')]
		pic, err := d.Read(name)
		if err != nil {
			t.Fatal(err)
		}
		pics[alt] = string(pic)
	}
	for alt, wants := range map[string][]string{
		"Ticked":          {`<path d="M4.5`, `>Ticked<`},
		"Option Button 2": {`r="3" fill="#000000"`},
		"Button 4":        {`fill="#e1e1e1"`, `>Button 4<`},
		"Drop Down 5":     {`>Medium<`, `fill="#f0f0f0"`},
		"Half done":       {`fill="#808080"`},
		"Options":         {`>Options<`},
		"":                {`fill="#0078d7"`, `fill="#ffffff">Large<`},
	} {
		for _, want := range wants {
			if !strings.Contains(pics[alt], want) {
				t.Errorf("%q draws %s, want %s in it", alt, pics[alt], want)
			}
		}
	}
	if strings.Contains(pics["Option Button 3"], `r="3"`) {
		t.Error("the unchosen option button draws chosen")
	}
	if !strings.Contains(page, `left:69px;top:82px;width:123px;height:36px"`) {
		t.Errorf("the check box lies elsewhere:\n%s", page)
	}
	if widths := page[strings.Index(page, `<tr class="widths">`):]; strings.Count(widths[:strings.Index(widths, "</tr>")], "<td") < 7 {
		t.Errorf("the grid's columns stop short of the controls: %.300s", widths)
	}
	if n := strings.Count(page, `src="control`); n != 8 {
		t.Errorf("the sheet draws %d controls, want 8 and no note", n)
	}
	golden.Check(t, "testdata", "xlsx-controls", pageImage(t, d, 0), golden.Tolerance{})
}

// fontLabelWorkbook is a sheet whose legacy drawing alone holds a
// button labelled in two lines of runs in their fonts.
func fontLabelWorkbook(t *testing.T) []byte {
	t.Helper()
	vml := `<xml xmlns:v="urn:schemas-microsoft-com:vml" xmlns:x="urn:schemas-microsoft-com:office:excel"><v:shape id="_x0000_s1025"><v:textbox>` +
		`<div style="text-align:center"><font face="Courier New" size="240" color="#ff0000"><b>Go</b> <i>now</i></font></div>` +
		`<div><font face="Tahoma" size="160" color="auto">or</font> later</div></v:textbox>` +
		`<x:ClientData ObjectType="Button"><x:Anchor>1, 0, 1, 0, 4, 0, 3, 0</x:Anchor></x:ClientData></v:shape></xml>`
	files := map[string]string{
		"xl/drawings/vmlDrawing1.vml":         vml,
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rIdV" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/vmlDrawing" Target="../drawings/vmlDrawing1.vml"/></Relationships>`,
	}
	return workbookWith(t, files, "", [2]string{"Form", rowsOfValues([]float64{1}) + `<legacyDrawing r:id="rIdV"/>`})
}

// A control's label keeps the fonts its legacy drawing gives its runs:
// their faces, sizes (in twentieths of a point) and colours, bold and
// italic, auto for the control's own colour, the space between runs
// and its lines joined; a run with no font draws in the control's.
func TestAControlsLabelKeepsItsFonts(t *testing.T) {
	d, err := Load(fontLabelWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	if !strings.Contains(page, `alt="Go now or later"`) {
		t.Fatalf("the button is not labelled with its text: %s", page)
	}
	i := strings.Index(page, `src="control`) + len(`src="`)
	pic, err := d.Read(page[i : i+strings.IndexByte(page[i:], '"')])
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<tspan font-family="Courier New" font-size="16" fill="#ff0000" font-weight="bold">Go</tspan>`,
		`<tspan font-family="Courier New" font-size="16" fill="#ff0000" font-style="italic">now</tspan>`,
		`<tspan font-family="Tahoma" font-size="10.67">or</tspan>`,
		`<tspan> later</tspan>`,
	} {
		if !strings.Contains(string(pic), want) {
			t.Errorf("the button draws %s, want %s in it", pic, want)
		}
	}
	if strings.Contains(string(pic), `fill="auto"`) {
		t.Errorf("an automatic colour is written as a colour: %s", pic)
	}
}
