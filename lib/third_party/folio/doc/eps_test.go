package doc

import (
	"errors"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/lib/metafile/metafiletest"
	"github.com/stubbedev/lys/lib/third_party/folio/doc/epstest"
)

// An EPS file shows the preview it carries: a DOS EPS file's TIFF at its
// size, or its Windows Metafile as a drawing; an EPSI file's bitmap, its
// set bits black.
func TestAnEPSFileShowsItsPreview(t *testing.T) {
	tiffEPS, err := Load(epstest.DOS(64, 32, color.NRGBA{255, 0, 0, 255}, nil))
	if err != nil {
		t.Fatal(err)
	}
	p, err := tiffEPS.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	if b := p.Bounds(); b.X1-b.X0 != 64 || b.Y1-b.Y0 != 32 {
		t.Errorf("the TIFF preview's page is %gx%g, want 64x32", b.X1-b.X0, b.Y1-b.Y0)
	}
	img, err := p.ImageDPI(96)
	if err != nil {
		t.Fatal(err)
	}
	if c := img.RGBAAt(32, 16); c.R < 240 || c.G > 20 || c.B > 20 {
		t.Errorf("the TIFF preview's middle is %v, want red", c)
	}
	wmf, err := Load(epstest.DOS(0, 0, color.NRGBA{}, metafiletest.WMF()))
	if err != nil {
		t.Fatal(err)
	}
	if wmf.Kind() != KindSVG || wmf.NumPages() != 1 {
		t.Errorf("the metafile preview is %v of %d pages, want a drawing", wmf.Kind(), wmf.NumPages())
	}
	epsi, err := Load(epstest.EPSI(32, 16))
	if err != nil {
		t.Fatal(err)
	}
	p, err = epsi.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	img, err = p.ImageDPI(96)
	if err != nil {
		t.Fatal(err)
	}
	if l, r := img.RGBAAt(4, 8), img.RGBAAt(28, 8); l.R > 20 || r.R < 235 {
		t.Errorf("the EPSI preview is %v on its left and %v on its right, want black and white", l, r)
	}
}

// PostScript carrying no preview is unsupported, as PostScript itself is
// not drawn, and so is a DOS EPS file whose preview lies outside it.
func TestPostScriptWithoutAPreviewIsUnsupported(t *testing.T) {
	cut := epstest.DOS(8, 8, color.NRGBA{A: 255}, nil)
	for name, b := range map[string][]byte{"plain": epstest.Plain(), "cut": cut[:len(cut)-20]} {
		if _, err := Load(b); !errors.Is(err, ErrUnsupported) {
			t.Errorf("the %s file opens with %v, want unsupported", name, err)
		}
	}
}

// A PostScript or EPS file, however damaged, opens as its preview or
// fails, and its page draws.
func FuzzPostScript(f *testing.F) {
	f.Add(epstest.DOS(8, 8, color.NRGBA{A: 255}, nil))
	f.Add(epstest.EPSI(16, 8))
	f.Fuzz(func(t *testing.T, b []byte) {
		d, err := Load(b)
		if err != nil {
			return
		}
		if p, err := d.Page(0); err == nil {
			_, _ = p.ImageDPI(24)
		}
	})
}
