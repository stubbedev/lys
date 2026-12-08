package html

import (
	"errors"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/plist/plisttest"
	"github.com/stubbedev/lys/lib/third_party/folio/html/webarchivetest"
)

// A web archive reads as its saved page from the archive alone: its
// title and its text in its encoding; its pictures, named by their
// absolute address, relatively, or by its stylesheet's url(), drawn from
// its subresources; its link keeping its address.
func TestAWebArchiveReadsAsItsSavedPage(t *testing.T) {
	px := func(c color.NRGBA) []byte { return []byte(pngOf(t, 4, 4, c)) }
	d, err := Load(webarchivetest.Sample(px(color.NRGBA{255, 0, 0, 255}), px(color.NRGBA{0, 0, 255, 255}), px(color.NRGBA{0, 255, 0, 255})))
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind() != KindWebArchive || d.Metadata().Title != "Saved page" {
		t.Errorf("the archive is %v titled %q, want a web archive titled Saved page", d.Kind(), d.Metadata().Title)
	}
	plain, _ := pageText(t, d, 0)
	if !strings.Contains(plain, "Café") || !strings.Contains(plain, "a link") {
		t.Errorf("the page reads %q, want Café and a link", plain)
	}
	img := pageImage(t, d, 0)
	for name, c := range map[string]color.NRGBA{"absolute": {255, 0, 0, 255}, "relative": {0, 0, 255, 255}, "stylesheet": {0, 255, 0, 255}} {
		box := image.Rectangle{}
		for y := range img.Bounds().Dy() {
			for x := range img.Bounds().Dx() {
				if img.NRGBAAt(x, y) == c {
					box = box.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		if box.Dx() < 39 || box.Dx() > 40 || box.Dy() < 39 || box.Dy() > 40 {
			t.Errorf("the picture named %s fills %v, want 40 by 40, less a part pixel at its edges", name, box)
			continue
		}
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				if got := img.NRGBAAt(x, y); got != c {
					t.Errorf("the picture named %s draws %v at %d, %d, inside it, want %v", name, got, x, y, c)
				}
			}
		}
	}
	p, _ := d.Page(0)
	var links []string
	for _, l := range p.Links() {
		links = append(links, l.URI)
	}
	if strings.Join(links, " ") != "https://example.com/other" {
		t.Errorf("the page links %q, want its link's address", links)
	}
}

// A binary property list that is no web archive is unsupported, and a
// A binary property list of no main resource is no web archive: it
// shows as its XML; a damaged one does not open.
func TestABinaryPropertyListThatIsNoWebArchiveShowsAsItsXML(t *testing.T) {
	d, err := Load(plisttest.Binary(map[string]any{"Other": "x"}))
	if err != nil || d.Kind() != KindPropertyList {
		t.Errorf("a property list of no main resource opens as %v, %v, want a property list", d, err)
	}
	if _, err := Load([]byte("bplist00 cut")); !errors.Is(err, ErrInvalid) {
		t.Errorf("a damaged property list opens with %v, want invalid", err)
	}
}

// A web archive, however damaged, opens or fails, and its page lays out
// and draws.
func FuzzWebArchive(f *testing.F) {
	f.Add(webarchivetest.Sample([]byte{0x89, 'P', 'N', 'G'}, nil, nil))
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
