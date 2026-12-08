package html

import (
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// textDeck is a presentation of two slides whose first slide holds a
// title in the master's title style, a body of bulleted and numbered
// paragraphs on three levels in the master's body style, a centred box
// with double line spacing, and links: a run out to example.com, a run
// to the second slide, a shape to the next slide and a picture out.
func textDeck(t *testing.T) []byte {
	t.Helper()
	ph := func(kind, idx string, x, y, w, h int, body string) string {
		frame := ""
		if w > 0 {
			frame = xfrm(x, y, w, h)
		}
		return `<p:sp><p:nvSpPr><p:cNvPr id="2" name="p"/><p:cNvSpPr/><p:nvPr><p:ph type="` + kind + `" idx="` + idx + `"/></p:nvPr></p:nvSpPr><p:spPr>` + frame + `</p:spPr>` +
			`<p:txBody><a:bodyPr/><a:lstStyle/>` + body + `</p:txBody></p:sp>`
	}
	para := func(lvl, text string) string {
		return `<a:p><a:pPr lvl="` + lvl + `"/><a:r><a:rPr lang="en-US"/><a:t>` + text + `</a:t></a:r></a:p>`
	}
	master := `<p:sldMaster ` + pptxNS + `><p:cSld><p:spTree>` + ph("title", "", 20, 10, 440, 50, `<a:p/>`) + ph("body", "1", 20, 70, 260, 200, `<a:p/>`) +
		`</p:spTree></p:cSld><p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>` +
		`<p:txStyles><p:titleStyle><a:lvl1pPr algn="l"><a:defRPr sz="2800" b="1"><a:solidFill><a:schemeClr val="accent1"/></a:solidFill><a:latin typeface="+mj-lt"/></a:defRPr></a:lvl1pPr></p:titleStyle>` +
		`<p:bodyStyle><a:lvl1pPr marL="171450" indent="-171450"><a:buFont typeface="Arial"/><a:buChar char="•"/><a:defRPr sz="1800"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill></a:defRPr></a:lvl1pPr>` +
		`<a:lvl2pPr marL="400050" indent="-171450"><a:buClr><a:srgbClr val="C00000"/></a:buClr><a:buFont typeface="Wingdings"/><a:buChar char="§"/><a:defRPr sz="1400"/></a:lvl2pPr>` +
		`<a:lvl3pPr marL="628650" indent="-171450"><a:buAutoNum type="romanLcPeriod"/><a:defRPr sz="1200"/></a:lvl3pPr></p:bodyStyle>` +
		`<p:otherStyle><a:lvl1pPr><a:defRPr sz="1800"/></a:lvl1pPr></p:otherStyle></p:txStyles></p:sldMaster>`
	body := para("0", "First point") + para("1", "A detail") + para("2", "Step one") + para("2", "Step two") + para("1", "Another detail") +
		`<a:p><a:pPr lvl="0"/><a:r><a:rPr/><a:t>Read </a:t></a:r><a:r><a:rPr><a:hlinkClick r:id="rIdW"/></a:rPr><a:t>the site</a:t></a:r>` +
		`<a:r><a:rPr/><a:t> or </a:t></a:r><a:r><a:rPr><a:hlinkClick r:id="rIdS" action="ppaction://hlinksldjump"/></a:rPr><a:t>slide two</a:t></a:r></a:p>`
	centred := `<p:sp><p:nvSpPr><p:cNvPr id="4" name="t"><a:hlinkClick r:id="" action="ppaction://hlinkshowjump?jump=nextslide"/></p:cNvPr><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr><p:spPr>` + xfrm(300, 120, 160, 120) +
		`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="E2EFDA"/></a:solidFill></p:spPr>` +
		`<p:txBody><a:bodyPr anchor="ctr"/><a:lstStyle/><a:p><a:pPr algn="ctr"><a:lnSpc><a:spcPct val="200000"/></a:lnSpc></a:pPr><a:r><a:rPr sz="1400"/><a:t>Next, centred</a:t></a:r></a:p>` +
		`<a:p><a:pPr algn="ctr"/><a:r><a:rPr sz="1400" i="1"/><a:t>twice spaced</a:t></a:r></a:p></p:txBody></p:sp>`
	picture := `<p:pic><p:nvPicPr><p:cNvPr id="5" name="i"><a:hlinkClick r:id="rIdP"/></p:cNvPr><p:cNvPicPr/><p:nvPr/></p:nvPicPr><p:blipFill><a:blip r:embed="rIdI"/></p:blipFill>` +
		`<p:spPr>` + xfrm(400, 280, 40, 40) + `</p:spPr></p:pic>`
	slide1 := `<p:sld ` + pptxNS + `><p:cSld><p:spTree>` + ph("title", "", 0, 0, 0, 0, `<a:p><a:r><a:rPr lang="en-US"/><a:t>Text on slides</a:t></a:r></a:p>`) +
		ph("body", "1", 0, 0, 0, 0, body) + centred + picture + `</p:spTree></p:cSld></p:sld>`
	slide2 := `<p:sld ` + pptxNS + `><p:cSld><p:spTree>` + ph("title", "", 0, 0, 0, 0, `<a:p><a:r><a:rPr lang="en-US"/><a:t>Two</a:t></a:r></a:p>`) + `</p:spTree></p:cSld></p:sld>`
	slideRels := func(extra string) string {
		return `<Relationships ` + relsNS + `>` + pptxRel("rIdL", "slideLayout", "../slideLayouts/slideLayout1.xml") + extra + `</Relationships>`
	}
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"ppt/presentation.xml": `<p:presentation ` + pptxNS + `><p:sldIdLst><p:sldId id="256" r:id="rId1"/><p:sldId id="257" r:id="rId2"/></p:sldIdLst><p:sldSz cx="4572000" cy="3429000"/>` +
			`<p:defaultTextStyle><a:lvl1pPr><a:defRPr sz="1800"/></a:lvl1pPr></p:defaultTextStyle></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rId1", "slide", "slides/slide1.xml") + pptxRel("rId2", "slide", "slides/slide2.xml") + `</Relationships>`,
		"ppt/slides/slide1.xml":           slide1,
		"ppt/slides/slide2.xml":           slide2,
		"ppt/slides/_rels/slide1.xml.rels": slideRels(`<Relationship Id="rIdW" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com/" TargetMode="External"/>` +
			pptxRel("rIdS", "slide", "slide2.xml") + pptxRel("rIdI", "image", "../media/image1.png") +
			`<Relationship Id="rIdP" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.org/pic" TargetMode="External"/>`),
		"ppt/slides/_rels/slide2.xml.rels":             slideRels(""),
		"ppt/slideLayouts/slideLayout1.xml":            `<p:sldLayout ` + pptxNS + `><p:cSld><p:spTree/></p:cSld></p:sldLayout>`,
		"ppt/slideLayouts/_rels/slideLayout1.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rIdM", "slideMaster", "../slideMasters/slideMaster1.xml") + `</Relationships>`,
		"ppt/slideMasters/slideMaster1.xml":            master,
		"ppt/slideMasters/_rels/slideMaster1.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rIdT", "theme", "../theme/theme1.xml") + `</Relationships>`,
		"ppt/theme/theme1.xml":                         officeTheme,
		"ppt/media/image1.png":                         pngOf(t, 8, 8, color.NRGBA{B: 192, G: 112, A: 255}),
	})
}

// A slide's text takes the master's title and body styles through its
// placeholders: sizes, colours, the theme's heading font, bullets by
// level (a Wingdings square drawn as a picture of one, a number
// counting per level),
// spacing and anchoring; its runs, shapes and pictures link out of the
// presentation and to its slides; the slide draws as its golden.
func TestASlidesTextTakesItsStyles(t *testing.T) {
	d, err := Load(textDeck(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("slide1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for _, want := range []string{
		`font-size:37.33px;font-weight:bold;color:#4472c4;font-family:'Calibri Light', sans-serif">Text on slides`,
		`>•</span>`, `viewBox="0 0 10 10"><rect width="10" height="10" fill="#c00000"/></svg>`, `>i.</span>`, `>ii.</span>`,
		`line-height:44.8px`, `vertical-align:middle`,
		`<a href="https://example.com/">`, `<a href="slide2.xhtml">`, `<a href="https://example.org/pic"><img`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the slide holds no %s:\n%s", want, page)
		}
	}
	if strings.Count(page, `href="slide2.xhtml"`) != 2 {
		t.Errorf("the slide links the second slide %d times, want from the run and from the shape", strings.Count(page, `href="slide2.xhtml"`))
	}
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	var to []string
	for _, l := range p.Links() {
		to = append(to, l.URI+l.Path)
	}
	for _, want := range []string{"https://example.com/", "slide2.xhtml", "https://example.org/pic"} {
		if !slices.Contains(to, want) {
			t.Errorf("the page links %q, want %s among them", to, want)
		}
	}
	img, err := p.ImageDPI(96)
	if err != nil {
		t.Fatal(err)
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	golden.Check(t, "testdata", "pptx-text", out, golden.Tolerance{})
}

// Bullet numbers come out in every scheme Office numbers in.
func TestAutoNumbersAreOffices(t *testing.T) {
	for _, c := range []struct {
		kind string
		n    int
		want string
	}{
		{"arabicPeriod", 3, "3."}, {"arabicParenR", 12, "12)"}, {"alphaLcParenBoth", 28, "(ab)"}, {"alphaUcPeriod", 1, "A."},
		{"romanUcPeriod", 14, "XIV."}, {"romanLcParenR", 9, "ix)"}, {"arabicPlain", 7, "7"}, {"circleNumDbPlain", 3, "③"},
	} {
		if got := autoNumber(c.kind, c.n); got != c.want {
			t.Errorf("%d in %s is %q, want %q", c.n, c.kind, got, c.want)
		}
	}
}
