package pdf

import (
	"bytes"
	"image"
	"math"
	"strings"
	"testing"

	folio "github.com/stubbedev/lys/lib/third_party/folio/pdf"
)

const glyphW = 6

// set is text on a baseline, each rune as wide as the others.
func set(y Points, text string) Run {
	r := Run{Y: y, Size: 10}
	for i, c := range []rune(text) {
		r.Glyphs = append(r.Glyphs, Glyph{Rune: c, X: Points(20 + glyphW*i), W: glyphW})
	}
	return r
}

func readPage(t *testing.T, p Page) *folio.Page {
	t.Helper()
	var buf bytes.Buffer
	w := NewWriter(&buf, "")
	if err := w.AddPage(p); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	d, err := folio.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	page, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestTheTextOfAPageIsReadWhereItIs(t *testing.T) {
	lines := []string{"Grüße aus Århus 🏔 (100 %)", "Ελλάδα, 東京 \\ <b>"}
	page := readPage(t, Page{Size: Size{300, 200}, Image: quadrants(), Text: []Run{set(50, lines[0]), set(90, lines[1])}})
	got, err := page.StructuredText()
	if err != nil {
		t.Fatal(err)
	}
	var read []string
	for _, b := range got.Blocks {
		for _, l := range b.Lines {
			var s strings.Builder
			for i, c := range l.Chars {
				s.WriteRune(c.Rune)
				box := c.Quad.Bounds()
				if want := float64(20 + glyphW*i); math.Abs(float64(box.X0)-want) > 0.2 || math.Abs(float64(box.X1)-want-glyphW) > 0.2 {
					t.Errorf("%q covers %v, want from %v", c.Rune, box, want)
				}
			}
			read = append(read, s.String())
		}
	}
	if strings.Join(read, "\n") != strings.Join(lines, "\n") {
		t.Errorf("it reads %q", read)
	}
}

func TestTextOfMoreRunesThanAFontHasIsRead(t *testing.T) {
	var all []rune
	for r := rune(0x4e00); r < 0x4e00+fontCodes+40; r++ {
		all = append(all, r)
	}
	got, err := readPage(t, Page{Size: Size{3000, 200}, Image: quadrants(), Text: []Run{set(50, string(all))}}).Text()
	if err != nil || strings.TrimSpace(got) != string(all) {
		t.Errorf("%d runes read as %q, %v", len(all), got, err)
	}
}

func TestTheTextOfAPageDrawsNothing(t *testing.T) {
	p := Page{Size: Size{100, 60}, Image: image.NewRGBA(image.Rect(0, 0, 1, 1)), Text: []Run{set(30, "ink")}}
	img, err := readPage(t, p).ImageDPI(72)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range img.Pix {
		if v != 0xff {
			t.Fatal("the text is drawn")
		}
	}
}

func TestALinkLeadsOutOfItsArea(t *testing.T) {
	const address = "https://example.org/a(b)?q=ü"
	links := readPage(t, Page{Size: Size{300, 200}, Image: quadrants(), Links: []Link{{X: 20, Y: 40, W: 60, H: 12, URI: address}}}).Links()
	if len(links) != 1 || links[0].URI != address {
		t.Fatalf("the links are %+v", links)
	}
	if r := links[0].Rect; r.X0 != 20 || r.X1 != 80 || r.Y1-r.Y0 != 12 {
		t.Errorf("it covers %v", r)
	}
}
