package html

import (
	"errors"
	"image/color"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/third_party/folio/html/ppttest"
)

// samplePresentation is ppttest's sample, its picture red.
func samplePresentation(t *testing.T) []byte {
	return ppttest.Sample([]byte(pngOf(t, 4, 4, color.NRGBA{255, 0, 0, 255})))
}

// A PowerPoint 97 presentation reads as PowerPoint shows it: a page of
// its slides' size for each slide, named in its outline by its title,
// its title from its summary information; its placeholders' text from
// its outline in its master's styles, a title centred and navy, a body
// of bullets at their levels, a bold run bold; a text box's own text in
// its own properties; a picture from the Pictures stream, an ellipse
// filled, a group's members; its master's background and its bar on a
// slide that takes them, not on one that hides them or paints its own;
// and never the master's placeholder prompt. The first slide draws as
// its golden.
func TestAPowerPointBinaryPresentationReads(t *testing.T) {
	d, err := Load(samplePresentation(t))
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind() != KindPPT {
		t.Errorf("the presentation is %v, want PPT", d.Kind())
	}
	if d.Metadata().Title != "Review" {
		t.Errorf("the presentation's title is %q, want Review", d.Metadata().Title)
	}
	var titles []string
	for _, o := range d.Outline() {
		titles = append(titles, o.Title)
	}
	if strings.Join(titles, "|") != "Quarterly Review|Second slide" {
		t.Errorf("the outline names slides %q, want their titles", titles)
	}
	if n := d.NumPages(); n != 2 {
		t.Fatalf("the presentation lays out %d pages, want 2", n)
	}
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	if b := p.Bounds(); b.X1 != 960*pxPerPoint || b.Y1 != 720*pxPerPoint {
		t.Errorf("the slide is %gx%g, want 960x720", b.X1/pxPerPoint, b.Y1/pxPerPoint)
	}
	plain, _ := pageText(t, d, 0)
	for _, want := range []string{"Quarterly Review", "First point", "Second point", "Deeper", "Free text"} {
		if !strings.Contains(plain, want) {
			t.Errorf("the first slide reads %q, want %q in it", plain, want)
		}
	}
	text, err := d.Text()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "Click to edit") {
		t.Errorf("the presentation reads %q, with its master's placeholder prompt", text)
	}
	body, _ := d.Read("slide1.xhtml")
	for _, want := range []string{`text-align:center`, `font-size:58.67px;color:#000080;font-family:Arial`, `font-weight:bold">First</span>`,
		`font-family:Arial;display:inline-block;text-indent:0;width:72px">•</span>`, `width:72px">–</span>`, `padding-left:156px;text-indent:-72px`, `color:#0000ff;font-family:Arial;font-style:italic">Free text`, `text-align:right`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("the first slide's markup lacks %q:\n%s", want, body)
		}
	}
	first, second := pageImage(t, d, 0), pageImage(t, d, 1)
	at := func(img interface{ NRGBAAt(x, y int) color.NRGBA }, x, y int) color.NRGBA { return img.NRGBAAt(x, y) }
	for _, c := range []struct {
		name string
		x, y int
		want color.NRGBA
	}{
		{"the first slide's background", 900, 120, color.NRGBA{255, 255, 255, 255}},
		{"the master's bar", 480, 710, color.NRGBA{0, 128, 128, 255}},
		{"the picture", 700, 240, color.NRGBA{255, 0, 0, 255}},
		{"the ellipse", 768, 480, color.NRGBA{0, 255, 0, 255}},
	} {
		if got := at(first, c.x, c.y); got != c.want {
			t.Errorf("%s is %v, want %v", c.name, got, c.want)
		}
	}
	if got := at(first, 676, 386); got == (color.NRGBA{0, 255, 0, 255}) {
		t.Error("the ellipse fills its box's corner")
	}
	for _, c := range []struct {
		name string
		x, y int
		want color.NRGBA
	}{
		{"the second slide's own background", 900, 120, color.NRGBA{255, 255, 0, 255}},
		{"the second slide's foot, its master's bar hidden", 480, 710, color.NRGBA{255, 255, 0, 255}},
		{"the group's first member", 240, 336, color.NRGBA{255, 0, 0, 255}},
		{"the group's second member", 336, 336, color.NRGBA{0, 0, 255, 255}},
	} {
		if got := at(second, c.x, c.y); got != c.want {
			t.Errorf("%s is %v, want %v", c.name, got, c.want)
		}
	}
	golden.Check(t, "testdata", "ppt-slide", first, golden.Tolerance{})
}

// A presentation its current user says is encrypted, and one of no
// slides, are not read, each for its reason.
func TestAPowerPointBinaryPresentationFolioCannotReadSaysWhy(t *testing.T) {
	if _, err := Load(ppttest.Build(ppttest.Deck{Encrypted: true, Width: 5760, Height: 4320})); !errors.Is(err, ErrUnsupported) ||
		!strings.Contains(err.Error(), "encrypted") {
		t.Errorf("opening an encrypted presentation fails with %v, want unsupported: encrypted", err)
	}
	if _, err := Load(ppttest.Build(ppttest.Deck{Width: 5760, Height: 4320})); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "no slides") {
		t.Errorf("opening a presentation of no slides fails with %v, want invalid: no slides", err)
	}
}

// A PowerPoint 97 presentation, however damaged, opens or fails, and its
// pages lay out and draw.
func FuzzPowerPointBinaryPresentation(f *testing.F) {
	f.Add(ppttest.Sample(nil))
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
