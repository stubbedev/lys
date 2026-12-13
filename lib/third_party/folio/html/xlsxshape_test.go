package html

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// shapeWorkbook is a sheet whose drawing holds a rounded rectangle in
// accent 1 between B2 and D5 saying "Total", in white by its style, and
// an equation, x² = a/b, in a text box from F2, in a markup
// compatibility choice whose fallback is a picture.
func shapeWorkbook(t *testing.T) []byte {
	t.Helper()
	const xdr = `xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	const m = `xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math"`
	cell := func(tag string, col, row int) string {
		return `<xdr:` + tag + `><xdr:col>` + itoa(col) + `</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>` + itoa(row) + `</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:` + tag + `>`
	}
	sp := func(id, prst, fill, style, body string) string {
		return `<xdr:sp><xdr:nvSpPr><xdr:cNvPr id="` + id + `" name="s"/><xdr:cNvSpPr/></xdr:nvSpPr><xdr:spPr><a:prstGeom prst="` + prst + `"><a:avLst/></a:prstGeom>` + fill + `</xdr:spPr>` +
			style + `<xdr:txBody><a:bodyPr anchor="ctr"/><a:p><a:pPr algn="ctr"/>` + body + `</a:p></xdr:txBody></xdr:sp><xdr:clientData/>`
	}
	style := `<xdr:style><a:lnRef idx="0"><a:schemeClr val="accent1"/></a:lnRef><a:fillRef idx="0"><a:schemeClr val="accent1"/></a:fillRef>` +
		`<a:effectRef idx="0"><a:schemeClr val="accent1"/></a:effectRef><a:fontRef idx="minor"><a:schemeClr val="lt1"/></a:fontRef></xdr:style>`
	run := func(text string) string { return `<m:r><a:rPr sz="1600" i="1"/><m:t>` + text + `</m:t></m:r>` }
	eq := `<a14:m xmlns:a14="http://schemas.microsoft.com/office/drawing/2010/main"><m:oMathPara ` + m + `><m:oMath><m:sSup><m:e>` + run("x") + `</m:e><m:sup>` + run("2") +
		`</m:sup></m:sSup>` + run("=") + `<m:f><m:num>` + run("a") + `</m:num><m:den>` + run("b") + `</m:den></m:f></m:oMath></m:oMathPara></a14:m>`
	drawing := `<xdr:wsDr ` + xdr + `><xdr:twoCellAnchor>` + cell("from", 1, 1) + cell("to", 3, 4) +
		sp("2", "roundRect", `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill>`, style, `<a:r><a:rPr sz="1400" b="1"/><a:t>Total</a:t></a:r>`) + `</xdr:twoCellAnchor>` +
		`<mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice xmlns:a14="http://schemas.microsoft.com/office/drawing/2010/main" Requires="a14">` +
		`<xdr:twoCellAnchor>` + cell("from", 5, 1) + cell("to", 8, 4) + sp("3", "rect", `<a:noFill/>`, "", eq) + `</xdr:twoCellAnchor></mc:Choice>` +
		`<mc:Fallback><xdr:twoCellAnchor>` + cell("from", 5, 1) + cell("to", 8, 4) + sp("3", "rect", `<a:noFill/>`, "", `<a:r><a:t>Fallback picture</a:t></a:r>`) +
		`</xdr:twoCellAnchor></mc:Fallback></mc:AlternateContent></xdr:wsDr>`
	files := map[string]string{
		"xl/theme/theme1.xml":                 officeTheme,
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rIdD" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/></Relationships>`,
		"xl/drawings/drawing1.xml":            drawing,
	}
	rels := `<Relationship Id="th" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>`
	return workbookWith(t, files, rels, [2]string{"Shapes", rowsOfValues([]float64{1, 2}) + `<drawing r:id="rIdD"/>`})
}

// A sheet's shapes lie where their anchors put them, their geometry
// drawn in their fill and their text laid out in them in their style's
// colour; an equation in a text box draws as a slide's does, its
// markup compatibility choice's fallback left out. The page draws as its
// golden.
func TestASheetsShapesAndEquationsDraw(t *testing.T) {
	d, err := Load(shapeWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for _, want := range []string{`<div class="drawing" style="left:64px;top:20px;width:128px;height:60px"><img src="shape`, `color:#ffffff">`, `>Total</span>`,
		`class="math-para"`, `class="m-num"`, `<i>x</i>`} {
		if !strings.Contains(page, want) {
			t.Errorf("the sheet holds no %s:\n%s", want, page)
		}
	}
	if strings.Contains(page, "Fallback") {
		t.Errorf("the sheet draws the choice's fallback:\n%s", page)
	}
	golden.Check(t, "testdata", "xlsx-shapes", pageImage(t, d, 0), golden.Tolerance{})
}

// diagramWorkbook is a sheet whose drawing holds, from B2, the diagram
// of diagramDeck's drawing: three steps joined by arrows.
func diagramWorkbook(t *testing.T) []byte {
	t.Helper()
	deck := diagramParts(diagramExt, diagramSteps())
	const xdr = `xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	files := map[string]string{
		"xl/theme/theme1.xml":                 officeTheme,
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rIdD" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/></Relationships>`,
		"xl/drawings/drawing1.xml": `<xdr:wsDr ` + xdr + `><xdr:oneCellAnchor><xdr:from><xdr:col>1</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>1</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from>` +
			`<xdr:ext cx="3619500" cy="1143000"/><xdr:graphicFrame macro=""><xdr:nvGraphicFramePr><xdr:cNvPr id="2" name="Diagram"/><xdr:cNvGraphicFramePr/></xdr:nvGraphicFramePr>` +
			`<xdr:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/></xdr:xfrm><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/diagram">` +
			`<dgm:relIds xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram" r:dm="rIdDm" r:lo="rIdLo" r:qs="rIdQs" r:cs="rIdCs"/></a:graphicData></a:graphic></xdr:graphicFrame><xdr:clientData/></xdr:oneCellAnchor></xdr:wsDr>`,
		"xl/drawings/_rels/drawing1.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rIdDm", "diagramData", "../diagrams/data1.xml") + pptxRel("rIdDr", "diagramDrawing", "../diagrams/drawing1.xml") + `</Relationships>`,
		"xl/diagrams/data1.xml":               deck["ppt/diagrams/data1.xml"],
		"xl/diagrams/drawing1.xml":            deck["ppt/diagrams/drawing1.xml"],
	}
	rels := `<Relationship Id="th" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>`
	return workbookWith(t, files, rels, [2]string{"Diagram", rowsOfValues([]float64{1}) + `<drawing r:id="rIdD"/>`})
}

// A sheet's diagram draws as its drawing part caches it, each shape
// where it lies within the diagram's anchor, its text in it. The page
// draws as its golden.
func TestASheetsDiagramDrawsFromItsCachedDrawing(t *testing.T) {
	d, err := Load(diagramWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for _, want := range []string{`<div class="drawing" style="left:64px;top:40px;width:100px;height:80px">`, `left:204px;top:40px`, `>Plan</span>`, `>Build</span>`, `>Ship</span>`} {
		if !strings.Contains(page, want) {
			t.Errorf("the sheet holds no %s:\n%s", want, page)
		}
	}
	golden.Check(t, "testdata", "xlsx-smartart", pageImage(t, d, 0), golden.Tolerance{})
}
