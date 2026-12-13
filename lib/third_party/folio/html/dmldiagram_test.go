package html

import (
	"maps"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// dspShape is a shape of a diagram's drawing: geom filled in the scheme
// colour fill, its frame and text frame in pixels, its text text.
func dspShape(id, geom, fill, text string, x, y, w, h int, txt [4]int) string {
	body := ""
	if text != "" {
		body = `<dsp:txBody><a:bodyPr anchor="ctr"/><a:p><a:pPr algn="ctr"/><a:r><a:rPr sz="1800"/><a:t>` + text + `</a:t></a:r></a:p></dsp:txBody>` +
			`<dsp:txXfrm>` + strings.TrimSuffix(strings.TrimPrefix(xfrm(txt[0], txt[1], txt[2], txt[3]), "<a:xfrm>"), "</a:xfrm>") + `</dsp:txXfrm>`
	}
	return `<dsp:sp modelId="{` + id + `}"><dsp:nvSpPr><dsp:cNvPr id="0" name=""/><dsp:cNvSpPr/></dsp:nvSpPr><dsp:spPr>` + xfrm(x, y, w, h) +
		`<a:prstGeom prst="` + geom + `"><a:avLst/></a:prstGeom><a:solidFill><a:schemeClr val="` + fill + `"/></a:solidFill></dsp:spPr>` +
		`<dsp:style><a:lnRef idx="0"><a:scrgbClr r="0" g="0" b="0"/></a:lnRef><a:fillRef idx="1"><a:scrgbClr r="0" g="0" b="0"/></a:fillRef>` +
		`<a:effectRef idx="0"><a:scrgbClr r="0" g="0" b="0"/></a:effectRef><a:fontRef idx="minor"><a:schemeClr val="lt1"/></a:fontRef></dsp:style>` + body + `</dsp:sp>`
}

// diagramDeck is a presentation of one slide holding a diagram at
// (40, 60): three steps, Plan, Build and Ship, in accent 1, joined by
// arrows in accent 2, as its drawing part caches them; with a drawing
// its data part names when named is true, else none.
func diagramDeck(t *testing.T, named bool) []byte {
	t.Helper()
	ext := ""
	if named {
		ext = diagramExt
	}
	graphicFrame := `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="4" name="Diagram"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr>` +
		`<p:xfrm>` + strings.TrimSuffix(strings.TrimPrefix(xfrm(40, 60, 380, 120), "<a:xfrm>"), "</a:xfrm>") + `</p:xfrm>` +
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/diagram">` +
		`<dgm:relIds xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram" r:dm="rIdDm" r:lo="rIdLo" r:qs="rIdQs" r:cs="rIdCs"/></a:graphicData></a:graphic></p:graphicFrame>`
	return slideDeck(t, graphicFrame, pptxRel("rIdDm", "diagramData", "../diagrams/data1.xml")+pptxRel("rIdDr", "diagramDrawing", "../diagrams/drawing1.xml"), diagramParts(ext, diagramSteps()))
}

// diagramExt is a diagram data part's extension naming its drawing.
const diagramExt = `<dgm:extLst><a:ext uri="http://schemas.microsoft.com/office/drawing/2008/diagram"><dsp:dataModelExt xmlns:dsp="http://schemas.microsoft.com/office/drawing/2008/diagram" ` +
	`relId="rIdDr" minVer="http://schemas.openxmlformats.org/drawingml/2006/diagram"/></a:ext></dgm:extLst>`

// diagramSteps are the shapes of a diagram's drawing: three steps,
// Plan, Build and Ship, 100 by 80 pixels 140 apart, in accent 1, their
// text inset by ten pixels, joined by arrows in accent 2.
func diagramSteps() string {
	var steps strings.Builder
	for i, name := range []string{"Plan", "Build", "Ship"} {
		x := i * 140
		steps.WriteString(dspShape(name, "roundRect", "accent1", name, x, 20, 100, 80, [4]int{x + 10, 30, 80, 60}))
		if i < 2 {
			steps.WriteString(dspShape(name+"-to", "rightArrow", "accent2", "", x+105, 45, 30, 30, [4]int{}))
		}
	}
	return steps.String()
}

// diagramParts are a diagram's data part, of the extensions ext, and
// its drawing part, of the shapes shapes, as a presentation holds them.
func diagramParts(ext, shapes string) map[string]string {
	const dsp = `xmlns:dsp="http://schemas.microsoft.com/office/drawing/2008/diagram" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"`
	return map[string]string{
		"ppt/diagrams/data1.xml": `<dgm:dataModel xmlns:dgm="http://schemas.openxmlformats.org/drawingml/2006/diagram" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><dgm:ptLst/>` + ext + `</dgm:dataModel>`,
		"ppt/diagrams/drawing1.xml": `<dsp:drawing ` + dsp + `><dsp:spTree><dsp:nvGrpSpPr><dsp:cNvPr id="0" name=""/><dsp:cNvGrpSpPr/></dsp:nvGrpSpPr><dsp:grpSpPr/>` +
			shapes + `</dsp:spTree></dsp:drawing>`,
	}
}

// slideDeck is a presentation of one slide of the shapes shapes, on a
// plain layout and master in officeTheme, the slide's relationships
// rels besides its layout's, with the parts files besides.
func slideDeck(t *testing.T, shapes, rels string, files map[string]string) []byte {
	t.Helper()
	parts := map[string]string{
		"[Content_Types].xml":             `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"ppt/presentation.xml":            `<p:presentation ` + pptxNS + `><p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst><p:sldSz cx="4572000" cy="3429000"/></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rId1", "slide", "slides/slide1.xml") + `</Relationships>`,
		"ppt/slides/slide1.xml": `<p:sld ` + pptxNS + `><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>` +
			shapes + `</p:spTree></p:cSld></p:sld>`,
		"ppt/slides/_rels/slide1.xml.rels":             `<Relationships ` + relsNS + `>` + pptxRel("rIdL", "slideLayout", "../slideLayouts/slideLayout1.xml") + rels + `</Relationships>`,
		"ppt/slideLayouts/slideLayout1.xml":            `<p:sldLayout ` + pptxNS + `><p:cSld><p:spTree/></p:cSld></p:sldLayout>`,
		"ppt/slideLayouts/_rels/slideLayout1.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rIdM", "slideMaster", "../slideMasters/slideMaster1.xml") + `</Relationships>`,
		"ppt/slideMasters/slideMaster1.xml": `<p:sldMaster ` + pptxNS + `><p:cSld><p:spTree/></p:cSld>` +
			`<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/></p:sldMaster>`,
		"ppt/slideMasters/_rels/slideMaster1.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rIdT", "theme", "../theme/theme1.xml") + `</Relationships>`,
		"ppt/theme/theme1.xml":                         officeTheme,
	}
	maps.Copy(parts, files)
	return zipOf(t, parts)
}

// A slide's diagram draws as its drawing part caches it: each shape at
// its place within the diagram's frame, filled in its theme colour, and
// its text in its text frame; a diagram whose data names no drawing
// draws nothing. The slide draws as its golden.
func TestASlidesDiagramDrawsFromItsCachedDrawing(t *testing.T) {
	d, err := Load(diagramDeck(t, true))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("slide1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for _, want := range []string{"left:50px;top:90px;width:80px;height:60px", "left:190px;top:90px", "left:330px;top:90px", ">Plan<", ">Build<", ">Ship<"} {
		if !strings.Contains(page, want) {
			t.Errorf("the slide holds no %s:\n%s", want, page)
		}
	}
	fills := map[string]int{}
	for k := 1; k < 20; k++ {
		pic, err := d.Read("shape" + itoa(k) + ".svg")
		if err != nil {
			continue
		}
		for _, col := range []string{`fill="#4472c4"`, `fill="#ed7d31"`} {
			if strings.Contains(string(pic), col) {
				fills[col]++
			}
		}
	}
	if fills[`fill="#4472c4"`] != 3 || fills[`fill="#ed7d31"`] != 2 {
		t.Errorf("the diagram's pictures are filled %v, want three steps in accent 1 and two arrows in accent 2", fills)
	}
	golden.Check(t, "testdata", "pptx-smartart", pageImage(t, d, 0), golden.Tolerance{})

	d, err = Load(diagramDeck(t, false))
	if err != nil {
		t.Fatal(err)
	}
	if b, err = d.Read("slide1.xhtml"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "Plan") {
		t.Errorf("a diagram whose data names no drawing draws %s", b)
	}
}
