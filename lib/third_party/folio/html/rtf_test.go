package html

import (
	"errors"
	"image/color"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/third_party/folio/html/rtftest"
)

// sampleRTF is rtftest's sample, its picture green.
func sampleRTF(t *testing.T) []byte {
	return []byte(rtftest.Sample([]byte(pngOf(t, 4, 4, color.NRGBA{0, 160, 0, 255}))))
}

// An RTF document reads as Word lays it out: its page, title and
// author; a heading centred and bold; runs bold, italic, underlined,
// red and highlighted; text in its fonts' code pages and as Unicode
// with the fallback skipped; a hyperlink, and a link to a bookmark; a
// footnote at the foot of the page; an indented item; a table row with
// its widths and borders; a picture, its metafile fallback left out; a
// header numbering its page; text of an unknown destination left out.
// The page draws as its golden.
func TestAnRTFDocumentReads(t *testing.T) {
	d, err := Load(sampleRTF(t))
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind() != KindRTF {
		t.Errorf("the document is %v, want RTF", d.Kind())
	}
	if m := d.Metadata(); m.Title != "Notes" || m.Author != "Ann" {
		t.Errorf("the document's title and author are %q and %q, want Notes and Ann", m.Title, m.Author)
	}
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	if b := p.Bounds(); b.X1 != 576*pxPerPoint || b.Y1 != 384*pxPerPoint {
		t.Errorf("the page is %gx%g, want its 576x384", b.X1/pxPerPoint, b.Y1/pxPerPoint)
	}
	plain, _ := pageText(t, d, 0)
	for _, want := range []string{"Page 1", "A Heading", "café, Łódka, €uro", "a link", "Indented item", "Cell one", "Cell two", "The end", "1 A footnote."} {
		if !strings.Contains(plain, want) {
			t.Errorf("the page reads %q, want %q in it", plain, want)
		}
	}
	for _, not := range []string{"?uro", "skipped text", "9"} {
		if strings.Contains(plain, not) {
			t.Errorf("the page reads %q, with %q", plain, not)
		}
	}
	body, _ := d.Read(rtfBody)
	for _, want := range []string{`<p style="text-align:center"><span style="font-size:21.33px;font-weight:bold">A Heading`, `font-style:italic">italic`,
		`text-decoration:underline">underlined`, `color:#ff0000">red`, `background-color:#ffff00">marked`, `<a href="https://example.com/">a link</a>`,
		`<a id="here"></a>`, `<a href="#here">back</a>`, `margin-left:48px;text-indent:-24px">•`, `<td style="width:192px">`,
		`border-top:1px solid #0000ff`, `<img src="media/image1.png" style="width:96px;height:48px"/>`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("the document's markup lacks %q:\n%s", want, body)
		}
	}
	var media []string
	for _, it := range d.Manifest() {
		if strings.HasPrefix(it.Path, "media/") {
			media = append(media, it.Path)
		}
	}
	if len(media) != 1 {
		t.Errorf("the document keeps pictures %q, want the PNG alone", media)
	}
	var links []string
	for _, l := range p.Links() {
		links = append(links, l.URI+"#"+l.Fragment)
	}
	if !strings.Contains(strings.Join(links, " "), "https://example.com/") {
		t.Errorf("the page links %q, want the hyperlink", links)
	}
	golden.Check(t, "testdata", "rtf-page", pageImage(t, d, 0), golden.Tolerance{})
}

// An RTF document of groups nested past the bound is unsupported; one
// cut short, its groups left open and a picture's data cut, reads what
// it holds.
func TestAnRTFDocumentDamagedFailsOrReadsWhatItHolds(t *testing.T) {
	deep := `{\rtf1 ` + strings.Repeat("{", rtfMaxDepth+1) + "x"
	if _, err := Load([]byte(deep)); !errors.Is(err, ErrUnsupported) {
		t.Errorf("a document nested %d deep opens with %v, want unsupported", rtfMaxDepth+1, err)
	}
	d, err := Load([]byte(`{\rtf1\ansi Kept {\b bold {\pict\pngblip\picwgoal100\pichgoal100 89504e4`))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := pageText(t, d, 0)
	if !strings.Contains(plain, "Kept bold") {
		t.Errorf("the cut document reads %q, want Kept bold", plain)
	}
}

// An RTF document, however damaged, opens or fails, and its pages lay
// out and draw.
func FuzzRTFDocument(f *testing.F) {
	f.Add([]byte(rtftest.Sample([]byte{0x89, 'P', 'N', 'G'})))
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
