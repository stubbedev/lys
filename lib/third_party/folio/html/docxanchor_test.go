package html

import (
	"image"
	"image/color"
	"image/draw"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/third_party/folio/gfx"
)

const drawingNS = `xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" ` +
	`xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"`

// anchorOf is a run holding a picture of rel anchored by the position
// elements h and v, w by h CSS pixels, wrapped by wrap, with the anchor's
// attributes attrs and its docPr's docPr.
func anchorOf(rel, h, v string, w, ht int, wrap, attrs, docPr string) string {
	e := func(n int) string { return strconv.Itoa(n * emuPerPixel) }
	return `<w:r><w:drawing><wp:anchor ` + attrs + `>` + h + v + `<wp:extent cx="` + e(w) + `" cy="` + e(ht) + `"/>` + wrap +
		`<wp:docPr id="1" name="p" ` + docPr + `/><a:graphic><a:graphicData><pic:pic><pic:blipFill><a:blip r:embed="` + rel + `"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:anchor></w:drawing></w:r>`
}

// pos is a position element of an anchor: posOffset in CSS pixels or an
// alignment, against from.
func pos(axis, from, at string) string {
	if n, err := strconv.Atoi(at); err == nil {
		at = `<wp:posOffset>` + strconv.Itoa(n*emuPerPixel) + `</wp:posOffset>`
	} else {
		at = `<wp:align>` + at + `</wp:align>`
	}
	return `<wp:position` + axis + ` relativeFrom="` + from + `">` + at + `</wp:position` + axis + `>`
}

// anchorDoc is a Word document on a 576 by 384 pixel page with margins
// of 48: on its first page a red picture squared on the right of its
// paragraph, a green one between two paragraphs 96 pixels into the
// column, a yellow one over its paragraph 240 pixels across and 24 down
// and a hidden cyan one; on its second page a blue one pinned behind the
// text to the page's top left corner; and in its header a magenta one
// pinned to the page's bottom right corner.
func anchorDoc(t *testing.T) []byte {
	t.Helper()
	text := func(s string) string { return `<w:r><w:t xml:space="preserve">` + s + `</w:t></w:r>` }
	words := strings.Repeat("Words run round the picture. ", 12)
	body := `<w:p>` + anchorOf("rR", pos("H", "margin", "right"), pos("V", "paragraph", "0"), 96, 96, `<wp:wrapSquare wrapText="bothSides"/>`, `distL="0" distR="0" distT="0" distB="0"`, "") + text(words) + `</w:p>` +
		`<w:p>` + text("Above the green") + anchorOf("rG", pos("H", "margin", "96"), pos("V", "paragraph", "0"), 48, 48, `<wp:wrapTopAndBottom/>`, `distT="0" distB="0"`, "") + `</w:p>` +
		`<w:p>` + text("Below the green") + anchorOf("rY", pos("H", "margin", "240"), pos("V", "paragraph", "24"), 24, 24, `<wp:wrapNone/>`, "", "") +
		anchorOf("rC", pos("H", "page", "0"), pos("V", "page", "0"), 48, 48, `<wp:wrapNone/>`, "", `hidden="1"`) + `</w:p>` +
		`<w:p><w:r><w:br w:type="page"/></w:r></w:p>` +
		`<w:p>` + anchorOf("rB", pos("H", "page", "0"), pos("V", "page", "0"), 96, 48, `<wp:wrapNone/>`, `behindDoc="1"`, "") + text("Second page") + `</w:p>`
	sect := `<w:sectPr><w:headerReference w:type="default" r:id="rH"/><w:pgSz w:w="8640" w:h="5760"/>` +
		`<w:pgMar w:top="720" w:right="720" w:bottom="720" w:left="720" w:header="240" w:footer="240"/></w:sectPr>`
	header := `<w:hdr ` + wordNS + ` ` + drawingNS + `><w:p>` + text("Header") +
		anchorOf("rM", pos("H", "page", "right"), pos("V", "page", "bottom"), 48, 48, `<wp:wrapNone/>`, "", "") + `</w:p></w:hdr>`
	col := func(r, g, b uint8) string { return pngOf(t, 4, 4, color.NRGBA{r, g, b, 255}) }
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":   `<w:document ` + wordNS + ` ` + drawingNS + `><w:body>` + body + sect + `</w:body></w:document>`,
		"word/_rels/document.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rR", "image", "media/r.png") + pptxRel("rG", "image", "media/g.png") +
			pptxRel("rY", "image", "media/y.png") + pptxRel("rC", "image", "media/c.png") + pptxRel("rB", "image", "media/b.png") +
			pptxRel("rH", "header", "header1.xml") + `</Relationships>`,
		"word/_rels/header1.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rM", "image", "media/m.png") + `</Relationships>`,
		"word/header1.xml":            header,
		"word/media/r.png":            col(255, 0, 0),
		"word/media/g.png":            col(0, 255, 0),
		"word/media/y.png":            col(255, 255, 0),
		"word/media/c.png":            col(0, 255, 255),
		"word/media/b.png":            col(0, 0, 255),
		"word/media/m.png":            col(255, 0, 255),
	})
}

// pageImage is page i of d drawn at 96 dots per inch, a CSS pixel to a
// pixel.
func pageImage(t *testing.T, d *Document, i int) *image.NRGBA {
	t.Helper()
	p, err := d.Page(i)
	if err != nil {
		t.Fatal(err)
	}
	img, err := p.ImageDPI(96)
	if err != nil {
		t.Fatal(err)
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out
}

// A Word document's anchored pictures lie where their anchors place
// them: squared on the right of their paragraph, its text kept beside
// them; between paragraphs, across the column; over their paragraph,
// where it puts them; behind the text at the corner of the page their
// paragraph lands on, and no other; from a header, at the corner of
// every page; a hidden one nowhere. The first page draws as its golden.
func TestAWordDocumentsAnchoredPicturesLieWhereAnchored(t *testing.T) {
	d, err := Load(anchorDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	if n := d.NumPages(); n != 2 {
		t.Fatalf("the document lays out as %d pages, want 2", n)
	}
	red, green, yellow, cyan := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 255, 0, 255}, color.NRGBA{255, 255, 0, 255}, color.NRGBA{0, 255, 255, 255}
	blue, magenta := color.NRGBA{0, 0, 255, 255}, color.NRGBA{255, 0, 255, 255}
	first, second := pageImage(t, d, 0), pageImage(t, d, 1)
	at := func(img *image.NRGBA, x, y int) color.NRGBA { return img.NRGBAAt(x, y) }
	if c := at(first, 480, 100); c != red {
		t.Errorf("the squared picture's place, right of the column's top, is %v, want red", c)
	}
	p0, _ := d.Page(0)
	st, err := p0.StructuredText()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range st.Blocks {
		for _, l := range b.Lines {
			for _, ch := range l.Chars {
				if r := ch.Quad.Bounds(); r.Y0 < 72*pxPerPoint && r.X1 > 432*pxPerPoint+0.5 && ch.Rune != ' ' {
					t.Fatalf("%q runs to %g over the squared picture", ch.Rune, r.X1/pxPerPoint)
				}
			}
		}
	}
	greenY := -1
	for y := range 384 {
		if at(first, 48+96+24, y) == green {
			greenY = y
			break
		}
	}
	if greenY < 0 {
		t.Fatal("the picture wrapped above and below is not drawn")
	}
	if c := at(first, 48+24, greenY+24); c == green {
		t.Error("the picture wrapped above and below is drawn at the column's edge, want 96 pixels in")
	}
	var above, below float32
	for _, b := range st.Blocks {
		for _, l := range b.Lines {
			switch lineString(l) {
			case "Above the green":
				above = l.Bounds.Y1 / pxPerPoint
			case "Below the green":
				below = l.Bounds.Y0 / pxPerPoint
			}
		}
	}
	if above == 0 || below == 0 || above > float32(greenY)+1 || below < float32(greenY+48)-1 {
		t.Errorf("the paragraphs around the green picture at %d end at %g and start at %g, want above and below it", greenY, above, below)
	}
	yx, yy := -1, -1
	for y := 0; y < 384 && yy < 0; y++ {
		for x := range 576 {
			if at(first, x, y) == yellow {
				yx, yy = x, y
				break
			}
		}
	}
	if yx != 48+240 || yy != greenY+48+24 {
		t.Errorf("the picture over its paragraph is at %d, %d, want 240 pixels into the column and 24 below its paragraph's top, which the green picture ends at %d", yx, yy, greenY+48)
	}
	if c := at(first, 12, 12); c == cyan || c == blue {
		t.Errorf("the first page's top left corner is %v, want neither the hidden picture nor the second page's", c)
	}
	if c := at(second, 12, 12); c != blue {
		t.Errorf("the second page's top left corner is %v, want the blue picture pinned there", c)
	}
	for i, img := range []*image.NRGBA{first, second} {
		if c := at(img, 576-12, 384-12); c != magenta {
			t.Errorf("page %d's bottom right corner is %v, want the header's magenta picture", i, c)
		}
	}
	golden.Check(t, "testdata", "docx-anchors", first, golden.Tolerance{})
}

// lineString is the text of a line.
func lineString(l gfx.TextLine) string {
	var b strings.Builder
	for _, c := range l.Chars {
		b.WriteRune(c.Rune)
	}
	return b.String()
}

// An anchor's place in its area: an offset from its start, negative
// too, a share of it, or an alignment; with none, its start.
func TestAnAnchorPlacesItsDrawing(t *testing.T) {
	area := anchorArea{start: 100, end: 300}
	parse := func(s string) *xnode {
		n, err := parseXML([]byte(`<p xmlns:wp14="x">` + s + `</p>`))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, c := range []struct {
		pos  string
		want float64
	}{
		{`<posOffset>` + strconv.Itoa(20*emuPerPixel) + `</posOffset>`, 120},
		{`<posOffset>-` + strconv.Itoa(10*emuPerPixel) + `</posOffset>`, 90},
		{`<wp14:pctPosHOffset>50000</wp14:pctPosHOffset>`, 200},
		{`<align>center</align>`, 180},
		{`<align>right</align>`, 260},
		{`<align>left</align>`, 100},
		{``, 100},
	} {
		if got := area.place(parse(c.pos), 40); got != c.want {
			t.Errorf("%s places a 40 pixel drawing at %g, want %g", c.pos, got, c.want)
		}
	}
}
