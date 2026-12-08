package html

import (
	"image/color"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/third_party/folio/raster"
)

// shapeNS declares the namespaces of Word shapes and of markup
// compatibility.
const shapeNS = `xmlns:wps="http://schemas.microsoft.com/office/word/2010/wordprocessingShape" ` +
	`xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" xmlns:v="urn:schemas-microsoft-com:vml"`

// wordShapeOf is a Word shape of preset prst, w by h CSS pixels, filled
// with fill ("" for none) and outlined with line ("" for none), holding
// a text box of the paragraphs text when it is not "".
func wordShapeOf(prst string, w, h int, fill, line, text string) string {
	e := func(n int) string { return strconv.Itoa(n * emuPerPixel) }
	spPr := `<a:xfrm><a:off x="0" y="0"/><a:ext cx="` + e(w) + `" cy="` + e(h) + `"/></a:xfrm><a:prstGeom prst="` + prst + `"><a:avLst/></a:prstGeom>`
	if fill != "" {
		spPr += `<a:solidFill><a:srgbClr val="` + fill + `"/></a:solidFill>`
	} else {
		spPr += `<a:noFill/>`
	}
	if line != "" {
		spPr += `<a:ln w="19050"><a:solidFill><a:srgbClr val="` + line + `"/></a:solidFill></a:ln>`
	} else {
		spPr += `<a:ln><a:noFill/></a:ln>`
	}
	box := ""
	if text != "" {
		box = `<wps:txbx><w:txbxContent>` + text + `</w:txbxContent></wps:txbx>`
	}
	return `<a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/word/2010/wordprocessingShape"><wps:wsp><wps:cNvSpPr txBox="1"/><wps:spPr>` + spPr + `</wps:spPr>` +
		box + `<wps:bodyPr lIns="91440" tIns="45720" rIns="91440" bIns="45720" anchor="ctr"/></wps:wsp></a:graphicData></a:graphic>`
}

// drawingRun is a run holding a drawing w by h CSS pixels of graphic,
// anchored by placing (the position and wrap elements) or, for "", in
// line, the way Word writes a shape: the drawing chosen, a VML picture
// saying fallback the fallback.
func drawingRun(placing string, w, h int, graphic string) string {
	e := func(n int) string { return strconv.Itoa(n * emuPerPixel) }
	ext := `<wp:extent cx="` + e(w) + `" cy="` + e(h) + `"/>`
	d := `<wp:inline>` + ext + `<wp:docPr id="2" name="s"/>` + graphic + `</wp:inline>`
	if placing != "" {
		d = `<wp:anchor distT="0" distB="0" distL="0" distR="0">` + placing + ext + `<wp:docPr id="2" name="s"/>` + graphic + `</wp:anchor>`
	}
	return `<w:r><mc:AlternateContent><mc:Choice Requires="wps"><w:drawing>` + d + `</w:drawing></mc:Choice>` +
		`<mc:Fallback><w:pict><v:shape><v:textbox><w:txbxContent><w:p><w:r><w:t>Fallback text</w:t></w:r></w:p></w:txbxContent></v:textbox></v:shape></w:pict></mc:Fallback></mc:AlternateContent></w:r>`
}

// shapeDoc is a Word document on a 576 by 384 pixel page with margins
// of 48: a blue text box of white words squared at the left of its
// paragraph, an outlined text box in line, a red ellipse in line
// between two words, and a text box pinned to the page 300 pixels
// across and 280 down.
func shapeDoc(t *testing.T) []byte {
	t.Helper()
	para := func(runs string) string { return `<w:p>` + runs + `</w:p>` }
	text := func(s string) string { return `<w:r><w:t xml:space="preserve">` + s + `</w:t></w:r>` }
	white := `<w:p><w:r><w:rPr><w:color w:val="FFFFFF"/></w:rPr><w:t>Boxed words</w:t></w:r></w:p>`
	body := para(drawingRun(pos("H", "margin", "0")+pos("V", "paragraph", "0")+`<wp:wrapSquare wrapText="bothSides"/>`, 120, 60,
		wordShapeOf("rect", 120, 60, "0000FF", "", white))+text(strings.Repeat("Text beside the box. ", 6))) +
		para(text("Next")+drawingRun("", 200, 40, wordShapeOf("roundRect", 200, 40, "", "000000", para(text("Inline box"))))) +
		para(text("Before ")+drawingRun("", 30, 20, wordShapeOf("ellipse", 30, 20, "FF0000", "", ""))+text(" After")) +
		para(text("Last")+drawingRun(pos("H", "page", "300")+pos("V", "page", "280")+`<wp:wrapNone/>`, 160, 40,
			wordShapeOf("rect", 160, 40, "", "008000", para(text("Pinned box")))))
	sect := `<w:sectPr><w:pgSz w:w="8640" w:h="5760"/><w:pgMar w:top="720" w:right="720" w:bottom="720" w:left="720"/></w:sectPr>`
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":   `<w:document ` + wordNS + ` ` + drawingNS + ` ` + shapeNS + `><w:body>` + body + sect + `</w:body></w:document>`,
	})
}

// wordsAt is where each word of page i of d lies, in CSS pixels.
func wordsAt(t *testing.T, d *Document, i int) map[string]raster.Rect {
	t.Helper()
	_, at := pageText(t, d, i)
	for w, r := range at {
		at[w] = raster.Rect{X0: r.X0 / pxPerPoint, Y0: r.Y0 / pxPerPoint, X1: r.X1 / pxPerPoint, Y1: r.Y1 / pxPerPoint}
	}
	return at
}

// A Word document's shapes draw their geometry and lay out the text of
// their text boxes in them, which reads with the page's: a text box
// squared beside its paragraph with the paragraph's text kept off it, a
// text box in line, a shape without text in line between words, and a
// text box pinned to the page where it is placed. Markup compatibility
// takes the drawing, not the VML fallback. The page draws as its golden.
func TestAWordDocumentsShapesDrawWithTheirText(t *testing.T) {
	d, err := Load(shapeDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	if n := d.NumPages(); n != 1 {
		t.Fatalf("the document lays out as %d pages, want 1", n)
	}
	plain, _ := pageText(t, d, 0)
	for _, want := range []string{"Boxed words", "Inline box", "Pinned box", "Before", "After"} {
		if !strings.Contains(plain, want) {
			t.Errorf("the page reads %q, want %q in it", plain, want)
		}
	}
	if strings.Contains(plain, "Fallback") {
		t.Errorf("the page reads %q, with the VML fallback the drawing stands in for", plain)
	}
	at := wordsAt(t, d, 0)
	img := pageImage(t, d, 0)
	blue, red := color.NRGBA{0, 0, 255, 255}, color.NRGBA{255, 0, 0, 255}
	if c := img.NRGBAAt(52, 52); c != blue {
		t.Errorf("the squared text box's top left corner is %v, want blue", c)
	}
	if b := at["Boxed"]; b.X0 < 48 || b.X1 > 168 || b.Y0 < 48 || b.Y1 > 108 {
		t.Errorf("the text box's words lie at %v, want inside its box, 48 to 168 across and 48 to 108 down", b)
	}
	if b := at["beside"]; b.X0 < 168 {
		t.Errorf("the squared paragraph's words start at %g, over the text box", b.X0)
	}
	before, after := at["Before"], at["After"]
	found := false
	for x := int(before.X1); x < int(after.X0); x++ {
		if img.NRGBAAt(x, int((before.Y0+before.Y1)/2)) == red {
			found = true
		}
	}
	if !found || after.X0-before.X1 < 30 {
		t.Errorf("between Before (to %g) and After (from %g) there is no red ellipse 30 pixels wide", before.X1, after.X0)
	}
	if b := at["Pinned"]; b.X0 < 300 || b.X1 > 460 || b.Y0 < 280 || b.Y1 > 320 {
		t.Errorf("the pinned text box's words lie at %v, want inside it, 300 to 460 across and 280 to 320 down", b)
	}
	if b, n := at["Inline"], at["Next"]; b.Y1 == 0 || b.Y1 > n.Y0 {
		t.Errorf("the text box in line ends at %g, below its paragraph's text starting at %g; it goes before the paragraph", b.Y1, n.Y0)
	}
	golden.Check(t, "testdata", "docx-shapes", img, golden.Tolerance{})
}

// A text box's text is centred down it when its body properties anchor
// it to the centre.
func TestAWordTextBoxCentresItsText(t *testing.T) {
	d, err := Load(shapeDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	at := wordsAt(t, d, 0)
	for _, c := range []struct {
		word   string
		middle float32
	}{{"Boxed", 48 + 30}, {"Pinned", 280 + 20}} {
		b := at[c.word]
		if mid := (b.Y0 + b.Y1) / 2; mid < c.middle-3 || mid > c.middle+3 {
			t.Errorf("%q lies from %g to %g down, want it centred on %g", c.word, b.Y0, b.Y1, c.middle)
		}
	}
}
