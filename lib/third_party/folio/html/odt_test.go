package html

import (
	"errors"
	"image/color"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/third_party/folio/html/odttest"
)

// redPNG is a red PNG of 4 by 4 pixels.
func redPNG(t *testing.T) []byte { return []byte(pngOf(t, 4, 4, color.NRGBA{255, 0, 0, 255})) }

// An OpenDocument text reads as its styles lay it out, packaged or
// flat: its page and title; a heading; a centred bold paragraph; runs
// red and italic, underlined, a kept space, a link and a bookmark's
// link back; a footnote at the foot of the page; a numbered list of two
// levels and a bulleted item, each marker as its level writes it; a
// table of its columns' widths and its cell's fill and borders; a
// picture in line; a header numbering its page. The packaged page draws
// as its golden.
func TestAnOpenDocumentTextReads(t *testing.T) {
	for name, data := range map[string][]byte{"odt": odttest.Sample(redPNG(t)), "fodt": odttest.Flat(redPNG(t))} {
		t.Run(name, func(t *testing.T) {
			d, err := Load(data)
			if err != nil {
				t.Fatal(err)
			}
			if d.Kind() != KindODT {
				t.Errorf("the document is %v, want ODT", d.Kind())
			}
			if m := d.Metadata(); m.Title != "Notes" || m.Author != "Ann" {
				t.Errorf("the title and author are %q and %q, want Notes and Ann", m.Title, m.Author)
			}
			p, err := d.Page(0)
			if err != nil {
				t.Fatal(err)
			}
			if b := p.Bounds(); b.X1 != 576*pxPerPoint || b.Y1 != 384*pxPerPoint {
				t.Errorf("the page is %gx%g, want 576x384", b.X1/pxPerPoint, b.Y1/pxPerPoint)
			}
			plain, _ := pageText(t, d, 0)
			for _, want := range []string{"Page 1", "A Heading", "Centred bold", "Plain, red italic,", "underlined and a link.1", "1. One", "1.a) Sub", "2. Two",
				"• Dot", "Cell one", "Cell two", "Picture", "and back", "1 A footnote."} {
				if !strings.Contains(strings.Join(strings.Fields(plain), " "), want) {
					t.Errorf("the page reads %q, want %q in it", plain, want)
				}
			}
			body, _ := d.Read(odtBody)
			for _, want := range []string{`<h1 style="font-size:18pt;font-weight:bold">A Heading`, `text-align:center;font-weight:bold`,
				`font-style:italic;color:#ff0000">red italic`, `text-decoration:underline">underlined`, `<a href="https://example.com/">a link</a>`,
				`<a id="here"></a>`, `<a href="#here">back</a>`, `<table style="width:12cm"><tr><td style="width:6cm;background-color:#ffff00;border:0.75pt solid #0000ff">`,
				`style="width:96px;height:48px;"`} {
				if !strings.Contains(string(body), want) {
					t.Errorf("the markup lacks %q:\n%s", want, body)
				}
			}
			img := pageImage(t, d, 0)
			reds := 0
			for k := 0; k+3 < len(img.Pix); k += 4 {
				if img.Pix[k] == 255 && img.Pix[k+1] == 0 && img.Pix[k+2] == 0 {
					reds++
				}
			}
			if reds < 96*48*9/10 {
				t.Errorf("the page draws %d red pixels, want the 96 by 48 picture", reds)
			}
			if name == "odt" {
				golden.Check(t, "testdata", "odt-page", img, golden.Tolerance{})
			}
		})
	}
}

// A package whose mimetype says it is a text but that holds no content,
// and a flat document with no text body, are invalid.
func TestAnOpenDocumentTextWithoutItsTextIsInvalid(t *testing.T) {
	empty := zipOf(t, map[string]string{"mimetype": "application/vnd.oasis.opendocument.text"})
	if _, err := Load(empty); !errors.Is(err, ErrInvalid) {
		t.Errorf("a text package of no content opens with %v, want invalid", err)
	}
	flat := `<?xml version="1.0"?><office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"><office:body/></office:document>`
	if _, err := Load([]byte(flat)); !errors.Is(err, ErrInvalid) {
		t.Errorf("a flat document of no text opens with %v, want invalid", err)
	}
}

// An OpenDocument text, however damaged, opens or fails, and its pages
// lay out and draw.
func FuzzOpenDocumentText(f *testing.F) {
	f.Add(odttest.Flat([]byte{0x89, 'P', 'N', 'G'}))
	f.Add(odttest.Sample([]byte{0x89, 'P', 'N', 'G'}))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Load(data)
		if err != nil {
			return
		}
		for i := range min(d.NumPages(), 2) {
			if p, err := d.Page(i); err == nil {
				if _, err := p.ImageDPI(24); err != nil {
					continue
				}
			}
		}
	})
}
