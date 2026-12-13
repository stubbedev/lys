package html

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// dmlDoc is a Word document of a WordArt arched over its line, its
// runs bold in w14's text fill and outline, and a diagram (SmartArt) in
// line, three steps as its drawing part caches them; with diagramParts'
// parts moved under word/.
func dmlDoc(t *testing.T) []byte {
	t.Helper()
	para := func(runs string) string { return `<w:p>` + runs + `</w:p>` }
	const w14 = `xmlns:w14="http://schemas.microsoft.com/office/word/2010/wordml"`
	art := `<a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"><wps:wsp><wps:cNvSpPr txBox="1"/><wps:spPr>` +
		`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/></wps:spPr><wps:txbx><w:txbxContent><w:p><w:r><w:rPr><w:b/><w:sz w:val="56"/>` +
		`<w14:textOutline w14:w="9525"><w14:solidFill><w14:srgbClr w14:val="000000"/></w14:solidFill></w14:textOutline>` +
		`<w14:textFill><w14:solidFill><w14:srgbClr w14:val="C00000"/></w14:solidFill></w14:textFill></w:rPr><w:t>ARCHED WORDS</w:t></w:r></w:p></w:txbxContent></wps:txbx>` +
		`<wps:bodyPr wrap="none"><a:prstTxWarp prst="textArchUp"><a:avLst/></a:prstTxWarp></wps:bodyPr></wps:wsp></a:graphicData></a:graphic>`
	diagram := `<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/diagram">` +
		`<dgm:relIds xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram" r:dm="rIdDm" r:lo="rIdLo" r:qs="rIdQs" r:cs="rIdCs"/></a:graphicData></a:graphic>`
	body := para(drawingRun("", 360, 120, art)) + para(`<w:r><w:drawing><wp:inline><wp:extent cx="3619500" cy="1143000"/><wp:docPr id="3" name="d"/>`+diagram+`</wp:inline></w:drawing></w:r>`)
	parts := diagramParts(diagramExt, diagramSteps())
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml": `<w:document ` + wordNS + ` ` + drawingNS + ` ` + shapeNS + ` ` + w14 + `><w:body>` + body +
			`<w:sectPr><w:pgSz w:w="8640" w:h="5760"/><w:pgMar w:top="720" w:right="720" w:bottom="720" w:left="720"/></w:sectPr></w:body></w:document>`,
		"word/_rels/document.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rIdDm", "diagramData", "diagrams/data1.xml") + pptxRel("rIdDr", "diagramDrawing", "diagrams/drawing1.xml") +
			pptxRel("rIdT", "theme", "theme/theme1.xml") + `</Relationships>`,
		"word/diagrams/data1.xml":    parts["ppt/diagrams/data1.xml"],
		"word/diagrams/drawing1.xml": parts["ppt/diagrams/drawing1.xml"],
		"word/theme/theme1.xml":      officeTheme,
	})
}

// A Word document's WordArt lays its text along its warp in its runs'
// text fill and outline, and its diagram draws as its drawing part
// caches it, each step's text laid out in its text frame as a slide's
// is. The page draws as its golden.
func TestAWordDocumentsWordArtAndDiagramsDraw(t *testing.T) {
	d, err := Load(dmlDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	art, err := d.Read("wordart1.svg")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<textPath href="#warp"`, `fill="#c00000"`, `stroke="#000000"`, `font-weight="bold"`, `font-size="37.33"`, `>ARCHED WORDS<`} {
		if !strings.Contains(string(art), want) {
			t.Errorf("the WordArt draws %s, want %s in it", art, want)
		}
	}
	b, err := d.Read(d.Spine()[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for _, want := range []string{`<table class="text" style="position:absolute;left:10px;top:30px;width:80px;height:60px">`, `>Plan</span>`, `>Build</span>`, `>Ship</span>`} {
		if !strings.Contains(page, want) {
			t.Errorf("the document holds no %s:\n%s", want, page)
		}
	}
	if strings.Contains(page, "Fallback text") {
		t.Errorf("the WordArt draws its fallback:\n%s", page)
	}
	golden.Check(t, "testdata", "docx-dml", pageImage(t, d, 0), golden.Tolerance{})
}
