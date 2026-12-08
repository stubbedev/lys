package html

import (
	"image/color"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/lib/metafile/metafiletest"
	"github.com/stubbedev/lys/lib/third_party/folio/html/wordtest"
)

// emfDoc is a Word document showing an EMF picture 200 by 100 pixels in
// line.
func emfDoc(t *testing.T) []byte {
	t.Helper()
	e := func(n int) string { return strconv.Itoa(n * emuPerPixel) }
	drawing := `<w:r><w:drawing><wp:inline><wp:extent cx="` + e(200) + `" cy="` + e(100) + `"/><wp:docPr id="1" name="m"/><a:graphic><a:graphicData>` +
		`<pic:pic><pic:blipFill><a:blip r:embed="rE"/></pic:blipFill></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`
	return zipOf(t, map[string]string{
		"[Content_Types].xml":          `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":            `<w:document ` + wordNS + ` ` + drawingNS + `><w:body><w:p>` + drawing + `</w:p></w:body></w:document>`,
		"word/_rels/document.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rE", "image", "media/image1.emf") + `</Relationships>`,
		"word/media/image1.emf":        string(metafiletest.EMF()),
	})
}

// A metafile picture draws through the metafile renderer, whatever
// document holds it: an EMF in a .docx, a deflated WMF blip in a .doc,
// each at the size the document gives it.
func TestMetafilePicturesDraw(t *testing.T) {
	d, err := Load(emfDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	img := pageImage(t, d, 0)
	if c := img.NRGBAAt(50, 50); c != (color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("the EMF's rectangle in the .docx is %v, want red", c)
	}
	if c := img.NRGBAAt(155, 70); c != (color.NRGBA{0, 0, 255, 255}) {
		t.Errorf("the EMF's path in the .docx is %v, want blue", c)
	}
	doc, err := Load(wordtest.Build(wordtest.Doc{
		Paras:    []wordtest.Para{{Runs: []wordtest.Run{{Text: "\x01", Picture: 1}, {Text: "\r"}}}},
		Pictures: []wordtest.Picture{{Metafile: metafiletest.WMF(), W: 2880, H: 1440}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	page := pageImage(t, doc, 0)
	if c := page.NRGBAAt(48+int(500*192/2880), 48+int(300*96/1440)); c != (color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("the WMF's rectangle in the .doc is %v, want red", c)
	}
	if c := page.NRGBAAt(48+int(2300*192/2880), 48+int(550*96/1440)); c != (color.NRGBA{0, 0, 255, 255}) {
		t.Errorf("the WMF's ellipse in the .doc is %v, want blue", c)
	}
}
