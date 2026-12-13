package html

import (
	"image"
	"image/draw"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

const pptxNS = `xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`

// pptxRel is a relationship of the given kind to target.
func pptxRel(id, kind, target string) string {
	return `<Relationship Id="` + id + `" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/` + kind + `" Target="` + target + `"/>`
}

// officeTheme is a theme of Office's colours whose format scheme fills
// with the placeholder colour, outlines in it and paints backgrounds
// with a gradient of it.
const officeTheme = `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:themeElements><a:clrScheme name="Office">` +
	`<a:dk1><a:srgbClr val="000000"/></a:dk1><a:lt1><a:srgbClr val="FFFFFF"/></a:lt1><a:dk2><a:srgbClr val="44546A"/></a:dk2><a:lt2><a:srgbClr val="E7E6E6"/></a:lt2>` +
	`<a:accent1><a:srgbClr val="4472C4"/></a:accent1><a:accent2><a:srgbClr val="ED7D31"/></a:accent2></a:clrScheme>` +
	`<a:fontScheme name="Office"><a:majorFont><a:latin typeface="Calibri Light"/></a:majorFont><a:minorFont><a:latin typeface="Calibri"/></a:minorFont></a:fontScheme>` +
	`<a:fmtScheme name="Office"><a:fillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:solidFill><a:schemeClr val="phClr"><a:tint val="50000"/></a:schemeClr></a:solidFill></a:fillStyleLst>` +
	`<a:lnStyleLst><a:ln w="12700"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln><a:ln w="25400"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln></a:lnStyleLst>` +
	`<a:bgFillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:gradFill><a:gsLst><a:gs pos="0"><a:schemeClr val="phClr"/></a:gs>` +
	`<a:gs pos="100000"><a:schemeClr val="phClr"><a:lumMod val="50000"/></a:schemeClr></a:gs></a:gsLst><a:lin ang="5400000"/></a:gradFill></a:bgFillStyleLst></a:fmtScheme>` +
	`</a:themeElements></a:theme>`

// xfrm is a shape's frame in pixels.
func xfrm(x, y, w, h int) string {
	e := func(v int) string { return strconv.Itoa(v * emuPerPixel) }
	return `<a:xfrm><a:off x="` + e(x) + `" y="` + e(y) + `"/><a:ext cx="` + e(w) + `" cy="` + e(h) + `"/></a:xfrm>`
}

// styledDeck is a presentation of one slide: its master paints the
// background from the theme's second background style in dk2 and
// carries a strip in accent 2 by style; the slide holds a rounded
// rectangle filled in accent 1 with a dashed outline and dark text, an
// ellipse with a gradient, and text in the master's tx1 mapped to lt1
// on that ellipse.
func styledDeck(t *testing.T) []byte {
	t.Helper()
	sp := func(id, geom, spPr, style, text string, x, y, w, h int) string {
		body := ""
		if text != "" {
			body = `<p:txBody><a:bodyPr/><a:p><a:r><a:rPr sz="2400"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill></a:rPr><a:t>` + text + `</a:t></a:r></a:p></p:txBody>`
		}
		return `<p:sp><p:nvSpPr><p:cNvPr id="` + id + `" name="s"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr>` + xfrm(x, y, w, h) +
			`<a:prstGeom prst="` + geom + `"><a:avLst/></a:prstGeom>` + spPr + `</p:spPr>` + style + body + `</p:sp>`
	}
	ref := `<p:style><a:lnRef idx="0"><a:schemeClr val="accent2"/></a:lnRef><a:fillRef idx="1"><a:schemeClr val="accent2"/></a:fillRef>` +
		`<a:effectRef idx="0"><a:schemeClr val="accent2"/></a:effectRef><a:fontRef idx="minor"><a:schemeClr val="lt1"/></a:fontRef></p:style>`
	return zipOf(t, map[string]string{
		"[Content_Types].xml":             `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"ppt/presentation.xml":            `<p:presentation ` + pptxNS + `><p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst><p:sldSz cx="4572000" cy="3429000"/></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rId1", "slide", "slides/slide1.xml") + `</Relationships>`,
		"ppt/slides/slide1.xml": `<p:sld ` + pptxNS + `><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>` +
			sp("2", "roundRect", `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill><a:ln w="38100"><a:solidFill><a:srgbClr val="000000"/></a:solidFill><a:prstDash val="dash"/></a:ln>`, "", "Box", 40, 60, 180, 120) +
			sp("3", "ellipse", `<a:gradFill><a:gsLst><a:gs pos="0"><a:srgbClr val="FFC000"/></a:gs><a:gs pos="100000"><a:srgbClr val="C00000"/></a:gs></a:gsLst><a:lin ang="0"/></a:gradFill>`, "", "Ring", 260, 80, 160, 160) +
			`</p:spTree></p:cSld><p:clrMapOvr><a:overrideClrMapping bg1="dk1" tx1="lt1" bg2="dk2" tx2="lt2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/></p:clrMapOvr></p:sld>`,
		"ppt/slides/_rels/slide1.xml.rels":             `<Relationships ` + relsNS + `>` + pptxRel("rIdL", "slideLayout", "../slideLayouts/slideLayout1.xml") + `</Relationships>`,
		"ppt/slideLayouts/slideLayout1.xml":            `<p:sldLayout ` + pptxNS + `><p:cSld><p:spTree/></p:cSld></p:sldLayout>`,
		"ppt/slideLayouts/_rels/slideLayout1.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rIdM", "slideMaster", "../slideMasters/slideMaster1.xml") + `</Relationships>`,
		"ppt/slideMasters/slideMaster1.xml": `<p:sldMaster ` + pptxNS + `><p:cSld><p:bg><p:bgRef idx="1002"><a:schemeClr val="bg2"/></p:bgRef></p:bg><p:spTree>` +
			sp("5", "rect", "", ref, "", 0, 330, 480, 30) + `</p:spTree></p:cSld>` +
			`<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/></p:sldMaster>`,
		"ppt/slideMasters/_rels/slideMaster1.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rIdT", "theme", "../theme/theme1.xml") + `</Relationships>`,
		"ppt/theme/theme1.xml":                         officeTheme,
	})
}

// A slide draws its master's background from the theme's styles, its
// master's decorations under its own shapes, each shape filled and
// outlined in its geometry, and its text in theme colours mapped by
// its colour map; the slide draws as its golden.
func TestASlideDrawsItsThemedShapes(t *testing.T) {
	d, err := Load(styledDeck(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("slide1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	bg, strip, box := strings.Index(page, "background"), strings.Index(page, "top:330px"), strings.Index(page, ">Box<")
	if bg < 0 || strip < bg || box < strip {
		t.Errorf("the slide does not draw its background, then its master's strip, then its own shapes:\n%s", page)
	}
	if !strings.Contains(page, `color:#ffffff">Box`) {
		t.Errorf("the slide's tx1 text is not lt1 under its colour map override:\n%s", page)
	}
	for name, want := range map[string]string{"shape": `fill="#4472c4"`, "background": `stop-color="#44546a"`} {
		found := false
		for k := 1; k < 10 && !found; k++ {
			if pic, err := d.Read(name + strconv.Itoa(k) + ".svg"); err == nil && strings.Contains(string(pic), want) {
				found = true
			}
		}
		if !found {
			t.Errorf("no %s picture holds %s", name, want)
		}
	}
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	img, err := p.ImageDPI(72)
	if err != nil {
		t.Fatal(err)
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	golden.Check(t, "testdata", "pptx-shapes", out, golden.Tolerance{})
}

// A presentation, however damaged, opens or fails, and its slides lay
// out and say where they lead.
func FuzzPresentation(f *testing.F) {
	f.Add(styledDeck(&testing.T{}))
	f.Add(geometryDeck(&testing.T{}))
	f.Add(textDeck(&testing.T{}))
	f.Add(diagramDeck(&testing.T{}, true))
	f.Add(wordArtDeck(&testing.T{}))
	f.Add(equationDeck(&testing.T{}))
	f.Add(effectsDeck(&testing.T{}))
	f.Add(tableDeck(&testing.T{}))
	f.Add(moreEffectsDeck(&testing.T{}))
	f.Add(fontDeck(&testing.T{}, eotOf([]byte(strings.Repeat("font", 32)), eotXORed)))
	f.Add(notesDeck(&testing.T{}, "../notesSlides/notesSlide1.xml", notesSlide(`<a:r><a:t>Notes</a:t></a:r>`)))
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

// geometryDeck is a slide of preset shapes, a custom geometry, a
// rotated and a flipped shape, a group scaled to half its child space,
// and connectors with arrowheads.
func geometryDeck(t *testing.T) []byte {
	t.Helper()
	fill := `<a:solidFill><a:srgbClr val="4472C4"/></a:solidFill><a:ln w="12700"><a:solidFill><a:srgbClr val="1F3864"/></a:solidFill></a:ln>`
	sp := func(prst string, x, y, w, h int, extra string) string {
		return `<p:sp><p:nvSpPr><p:cNvPr id="2" name="s"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr>` +
			strings.Replace(xfrm(x, y, w, h), "<a:xfrm>", "<a:xfrm"+extra+">", 1) +
			`<a:prstGeom prst="` + prst + `"><a:avLst/></a:prstGeom>` + fill + `</p:spPr></p:sp>`
	}
	cxn := func(prst string, x, y, w, h int, ends string) string {
		return `<p:cxnSp><p:nvCxnSpPr><p:cNvPr id="9" name="c"/><p:cNvCxnSpPr/><p:nvPr/></p:nvCxnSpPr><p:spPr>` + xfrm(x, y, w, h) +
			`<a:prstGeom prst="` + prst + `"><a:avLst/></a:prstGeom><a:ln w="19050"><a:solidFill><a:srgbClr val="C00000"/></a:solidFill>` + ends + `</a:ln></p:spPr></p:cxnSp>`
	}
	custom := `<p:sp><p:nvSpPr><p:cNvPr id="7" name="c"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr>` + xfrm(380, 20, 80, 80) +
		`<a:custGeom><a:gdLst><a:gd name="q" fmla="*/ w 1 4"/></a:gdLst><a:pathLst><a:path w="100" h="100">` +
		`<a:moveTo><a:pt x="0" y="50"/></a:moveTo><a:arcTo wR="50" hR="50" stAng="cd2" swAng="cd2"/><a:lnTo><a:pt x="50" y="100"/></a:lnTo><a:close/>` +
		`</a:path></a:pathLst></a:custGeom>` + fill + `</p:spPr></p:sp>`
	group := `<p:grpSp><p:nvGrpSpPr><p:cNvPr id="8" name="g"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm>` +
		`<a:off x="` + strconv.Itoa(20*emuPerPixel) + `" y="` + strconv.Itoa(250*emuPerPixel) + `"/><a:ext cx="` + strconv.Itoa(100*emuPerPixel) + `" cy="` + strconv.Itoa(50*emuPerPixel) + `"/>` +
		`<a:chOff x="0" y="0"/><a:chExt cx="` + strconv.Itoa(200*emuPerPixel) + `" cy="` + strconv.Itoa(100*emuPerPixel) + `"/></a:xfrm></p:grpSpPr>` +
		sp("rect", 0, 0, 90, 100, "") + sp("ellipse", 110, 0, 90, 100, "") + `</p:grpSp>`
	shapes := sp("triangle", 20, 20, 80, 70, "") + sp("star5", 120, 20, 80, 80, "") + sp("chevron", 220, 20, 120, 60, "") +
		sp("rightArrow", 20, 130, 120, 60, ` rot="2700000"`) + sp("rightArrow", 170, 130, 120, 60, ` flipH="1"`) + sp("can", 320, 120, 60, 90, "") +
		sp("wedgeRoundRectCallout", 400, 130, 70, 60, "") + custom + group +
		cxn("straightConnector1", 150, 250, 120, 0, `<a:tailEnd type="triangle"/>`) + cxn("bentConnector3", 300, 240, 140, 70, `<a:headEnd type="oval"/><a:tailEnd type="stealth"/>`)
	return zipOf(t, map[string]string{
		"[Content_Types].xml":             `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"ppt/presentation.xml":            `<p:presentation ` + pptxNS + `><p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst><p:sldSz cx="4572000" cy="3429000"/></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rId1", "slide", "slides/slide1.xml") + `</Relationships>`,
		"ppt/slides/slide1.xml":           `<p:sld ` + pptxNS + `><p:cSld><p:spTree>` + shapes + `</p:spTree></p:cSld></p:sld>`,
	})
}

// A slide's shapes draw their preset and custom geometries, turned and
// flipped, a group's children placed through its transform, and
// connectors with their arrowheads, as the golden holds them.
func TestASlidesShapesDrawTheirGeometry(t *testing.T) {
	d, err := Load(geometryDeck(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("slide1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	if page := string(b); !strings.Contains(page, `left:16.33px;top:246.33px;width:52.33px;height:57.33px`) {
		t.Errorf("the group's first child (45x50 at 20,250, outlined 3.67 px wider each way) is misplaced:\n%s", page)
	}
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	img, err := p.ImageDPI(96)
	if err != nil {
		t.Fatal(err)
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	golden.Check(t, "testdata", "pptx-geometry", out, golden.Tolerance{})
}

// A custom geometry's guides and arcs evaluate as DrawingML defines
// them: a half circle's arc from the left ends at the right.
func TestCustomGeometryEvaluatesItsGuides(t *testing.T) {
	e := newGeomEnv(200, 100)
	for fmla, want := range map[string]float64{"*/ w 1 4": 50, "+- w h 50": 250, "?: -1 3 4": 4, "pin 10 5 20": 10, "max w h": 200, "cos 100 cd2": -100, "val hc": 100} {
		if got := e.eval(fmla); math.Abs(got-want) > 1e-9 {
			t.Errorf("%q is %g, want %g", fmla, got, want)
		}
	}
	d, x, y := arcTo(0, 50, 50, 50, 10800000, 10800000)
	if math.Abs(x-100) > 1e-6 || math.Abs(y-50) > 1e-6 || !strings.HasPrefix(d, "A50 50") {
		t.Errorf("the half arc is %s ending at %g, %g", d, x, y)
	}
}

// Every slide is a page, a blank one or one with nothing but its
// background among them.
func TestEverySlideIsAPage(t *testing.T) {
	slide := func(bg string) string {
		b := ""
		if bg != "" {
			b = `<p:bg><p:bgPr><a:solidFill><a:srgbClr val="` + bg + `"/></a:solidFill></p:bgPr></p:bg>`
		}
		return `<p:sld ` + pptxNS + `><p:cSld>` + b + `<p:spTree/></p:cSld></p:sld>`
	}
	deck := zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"ppt/presentation.xml": `<p:presentation ` + pptxNS + `><p:sldIdLst><p:sldId id="256" r:id="rId1"/><p:sldId id="257" r:id="rId2"/><p:sldId id="258" r:id="rId3"/></p:sldIdLst>` +
			`<p:sldSz cx="4572000" cy="3429000"/></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rId1", "slide", "slides/slide1.xml") + pptxRel("rId2", "slide", "slides/slide2.xml") +
			pptxRel("rId3", "slide", "slides/slide3.xml") + `</Relationships>`,
		"ppt/slides/slide1.xml": slide(""),
		"ppt/slides/slide2.xml": slide("00B050"),
		"ppt/slides/slide3.xml": slide(""),
	})
	d, err := Load(deck)
	if err != nil {
		t.Fatal(err)
	}
	if n := d.NumPages(); n != 3 {
		t.Fatalf("three slides, two of them blank, lay out as %d pages", n)
	}
	for i := range 3 {
		p, err := d.Page(i)
		if err != nil {
			t.Fatal(err)
		}
		if h := p.bottom - p.top; h != 360 {
			t.Errorf("slide %d's page is %g tall, want the slide's 360", i+1, h)
		}
	}
}
