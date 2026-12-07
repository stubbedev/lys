package html

import (
	"image"
	"image/draw"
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
