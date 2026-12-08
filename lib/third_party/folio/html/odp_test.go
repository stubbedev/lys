package html

import (
	"errors"
	"image/color"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/third_party/folio/html/odptest"
)

// An OpenDocument presentation reads as its application shows it,
// packaged or flat: a page of its page layout's size for each slide,
// named by its title; its master page's background and bar, never its
// placeholder's prompt; a slide's own background; titles and bodies in
// their presentation styles; a picture; a custom ellipse, an arrow, a
// line, a polygon and a group's members filled and outlined as their
// styles say, a turned shape turned about its centre where its
// transform places it; a shape below the page's foot neither drawn nor
// making a page of its own; a frame's own text. The first slide draws
// as its golden.
func TestAnOpenDocumentPresentationReads(t *testing.T) {
	pic := []byte(pngOf(t, 4, 4, color.NRGBA{255, 0, 255, 255}))
	for name, data := range map[string][]byte{"odp": odptest.Sample(pic), "fodp": odptest.Flat(pic)} {
		t.Run(name, func(t *testing.T) {
			d, err := Load(data)
			if err != nil {
				t.Fatal(err)
			}
			if d.Kind() != KindODP || d.Metadata().Title != "Review" {
				t.Errorf("the presentation is %v titled %q, want ODP titled Review", d.Kind(), d.Metadata().Title)
			}
			var titles []string
			for _, o := range d.Outline() {
				titles = append(titles, o.Title)
			}
			if strings.Join(titles, "|") != "Quarterly Review|Second slide" || d.NumPages() != 2 {
				t.Fatalf("the presentation shows %d slides titled %q, want two titled by their titles", d.NumPages(), titles)
			}
			p, _ := d.Page(0)
			if b := p.Bounds(); b.X1 != 960*pxPerPoint || b.Y1 != 540*pxPerPoint {
				t.Errorf("the slide is %gx%g, want 960x540", b.X1/pxPerPoint, b.Y1/pxPerPoint)
			}
			text, _ := d.Text()
			for _, want := range []string{"Quarterly Review", "First point", "Second point", "Free text", "Second slide"} {
				if !strings.Contains(text, want) {
					t.Errorf("the presentation reads %q, want %q", text, want)
				}
			}
			if strings.Contains(text, "Click to add") {
				t.Errorf("the presentation reads %q, with its master's prompt", text)
			}
			body, _ := d.Read("slide1.xhtml")
			for _, want := range []string{`vertical-align:middle`, `text-align:center`, `font-size:40pt;color:#000080`, `font-weight:bold">First</span>`} {
				if !strings.Contains(string(body), want) {
					t.Errorf("the first slide's markup lacks %q:\n%s", want, body)
				}
			}
			first, second := pageImage(t, d, 0), pageImage(t, d, 1)
			for _, c := range []struct {
				name string
				img  interface{ NRGBAAt(x, y int) color.NRGBA }
				x, y int
				want color.NRGBA
			}{
				{"the first slide's background", first, 900, 300, color.NRGBA{255, 255, 255, 255}},
				{"the master's bar", first, 480, 535, color.NRGBA{0, 128, 128, 255}},
				{"the picture", first, 696, 192, color.NRGBA{255, 0, 255, 255}},
				{"the ellipse", first, 744, 360, color.NRGBA{0, 255, 0, 255}},
				{"the arrow", first, 470, 420, color.NRGBA{0, 0, 255, 255}},
				{"the line", first, 200, 480, color.NRGBA{255, 0, 0, 255}},
				{"the second slide's own background", second, 900, 300, color.NRGBA{255, 255, 0, 255}},
				{"the triangle", second, 192, 360, color.NRGBA{0, 0, 255, 255}},
				{"the group's first member", second, 528, 240, color.NRGBA{255, 0, 0, 255}},
				{"the group's second member", second, 624, 240, color.NRGBA{0, 0, 255, 255}},
				{"the turned bar's foot", second, 792, 370, color.NRGBA{255, 0, 0, 255}},
			} {
				if got := c.img.NRGBAAt(c.x, c.y); got != c.want {
					t.Errorf("%s is %v, want %v", c.name, got, c.want)
				}
			}
			if got := first.NRGBAAt(678, 294); got == (color.NRGBA{0, 255, 0, 255}) {
				t.Error("the ellipse fills its box's corner")
			}
			if got := second.NRGBAAt(100, 200); got == (color.NRGBA{0, 0, 255, 255}) {
				t.Error("the triangle fills its box's corner")
			}
			if got := second.NRGBAAt(880, 300); got == (color.NRGBA{255, 0, 0, 255}) {
				t.Error("the turned bar lies across, want it standing")
			}
			if name == "odp" {
				golden.Check(t, "testdata", "odp-slide", first, golden.Tolerance{})
			}
		})
	}
}

// An OpenDocument drawing reads as its pages, of its shapes and text.
func TestAnOpenDocumentDrawingReads(t *testing.T) {
	d, err := Load(odptest.Drawing())
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind() != KindODG || d.NumPages() != 1 {
		t.Fatalf("the drawing is %v of %d pages, want ODG of one", d.Kind(), d.NumPages())
	}
	if plain, _ := pageText(t, d, 0); !strings.Contains(plain, "A drawing") {
		t.Errorf("the drawing reads %q, want its text", plain)
	}
	if got := pageImage(t, d, 0).NRGBAAt(192, 144); got != (color.NRGBA{0, 255, 0, 255}) {
		t.Errorf("the ellipse's centre is %v, want green", got)
	}
}

// odpShape is a flat presentation of one green custom shape whose
// enhanced-geometry carries the attributes geom, so that the shape's
// geometry alone is what a test reads.
func odpShape(t *testing.T, geom string) []byte {
	t.Helper()
	return zipOf(t, map[string]string{
		"mimetype": "application/vnd.oasis.opendocument.presentation",
		"content.xml": `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" ` +
			`xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" ` +
			`xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"><office:automatic-styles>` +
			`<style:style style:name="green" style:family="graphic"><style:graphic-properties draw:fill="solid" draw:fill-color="#00ff00" draw:stroke="none"/></style:style>` +
			`</office:automatic-styles><office:body><office:presentation><draw:page draw:name="p1">` +
			`<draw:custom-shape draw:style-name="green" svg:x="1in" svg:y="1in" svg:width="1in" svg:height="1in">` +
			`<draw:enhanced-geometry ` + geom + `/></draw:custom-shape>` +
			`</draw:page></office:presentation></office:body></office:document-content>`,
	})
}

// A custom shape of an Office Art type reads as the preset that type
// numbers; one of a type or an ooxml- name no preset is written for, and
// one numbered past what a preset holds or not numbered at all, is
// invalid.
func TestAnOpenDocumentShapePresetReads(t *testing.T) {
	d, err := Load(odpShape(t, `draw:type="mso-spt3"`))
	if err != nil {
		t.Fatal(err)
	}
	svg, err := d.Read("media/shape1.svg")
	if err != nil || !strings.Contains(string(svg), "<path") {
		t.Errorf("the shape draws %q, %v, want the preset's path", svg, err)
	}
	for _, typ := range []string{"mso-spt65536", "mso-spt-1", "mso-spt4294967299", "mso-sptabc", "mso-spt", "no-such-shape", "ooxml-noSuchPreset", "non-primitive"} {
		if _, err := Load(odpShape(t, `draw:type="`+typ+`"`)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s opens with %v, want invalid", typ, err)
		}
	}
}

// Every preset the fork draws draws its path: the types odfShapeTypes
// names, and the ooxml- names and Office Art types its presets go by.
func TestAnOpenDocumentShapePresetDraws(t *testing.T) {
	types := slices.Sorted(maps.Keys(odfShapeTypes))
	for _, prst := range slices.Sorted(maps.Values(odfShapeTypes)) {
		types = append(types, "ooxml-"+prst)
	}
	for n, prst := range artPresets {
		types = append(types, "ooxml-"+prst, "mso-spt"+strconv.Itoa(int(n)))
	}
	for _, typ := range types {
		d, err := Load(odpShape(t, `draw:type="`+typ+`"`))
		if err != nil {
			t.Error(typ, err)
			continue
		}
		if svg, err := d.Read("media/shape1.svg"); err != nil || !strings.Contains(string(svg), "<path") {
			t.Errorf("%s draws %q, %v, want a path", typ, svg, err)
		}
	}
}

// A custom shape of no preset the fork draws draws the path its own file
// writes for it, never a box of another shape's.
func TestAnOpenDocumentShapeOfNoPresetDrawsItsPath(t *testing.T) {
	box, err := Load(odpShape(t, `draw:type="rectangle"`))
	if err != nil {
		t.Fatal(err)
	}
	boxSVG, _ := box.Read("media/shape1.svg")
	for _, typ := range []string{"non-primitive", "no-such-shape", "ooxml-noSuchPreset"} {
		d, err := Load(odpShape(t, `draw:type="`+typ+`" draw:enhanced-path="M 0 0 L 1 0 L 0.5 1 Z"`))
		if err != nil {
			t.Error(typ, err)
			continue
		}
		svg, err := d.Read("media/shape1.svg")
		if err != nil || !strings.Contains(string(svg), "<path") || string(svg) == string(boxSVG) {
			t.Errorf("%s draws %q, %v, want the path its file writes", typ, svg, err)
		}
	}
}

// A presentation package of no content, and one of no pages, are
// invalid.
func TestAnOpenDocumentPresentationWithoutItsPagesIsInvalid(t *testing.T) {
	empty := zipOf(t, map[string]string{"mimetype": "application/vnd.oasis.opendocument.presentation"})
	if _, err := Load(empty); !errors.Is(err, ErrInvalid) {
		t.Errorf("a presentation package of no content opens with %v, want invalid", err)
	}
	none := zipOf(t, map[string]string{"mimetype": "application/vnd.oasis.opendocument.presentation",
		"content.xml": `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"><office:body><office:presentation/></office:body></office:document-content>`})
	if _, err := Load(none); !errors.Is(err, ErrInvalid) {
		t.Errorf("a presentation of no pages opens with %v, want invalid", err)
	}
}

// An OpenDocument presentation or drawing, however damaged, opens or
// fails, and its pages lay out and draw.
func FuzzOpenDocumentPresentation(f *testing.F) {
	f.Add(odptest.Flat([]byte{0x89, 'P', 'N', 'G'}))
	f.Add(odptest.Sample([]byte{0x89, 'P', 'N', 'G'}))
	f.Add(odptest.Drawing())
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
