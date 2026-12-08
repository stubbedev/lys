package metafile

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/metafile/metafiletest"
	"github.com/stubbedev/lys/lib/third_party/folio/svg"
)

// render draws SVG data at 96 dots per inch.
func render(t *testing.T, data []byte) *image.NRGBA {
	t.Helper()
	doc, err := svg.Load(data)
	if err != nil {
		t.Fatalf("the SVG does not load: %v\n%s", err, data)
	}
	p, err := doc.Page(0)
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

// A WMF draws as SVG at the size its placeable header gives: its
// rectangle red with its pen's outline, its ellipse blue, its polygon
// green, its line, its text and its bitmap where its records put them.
func TestAWMFDrawsAsSVG(t *testing.T) {
	data, err := SVG(metafiletest.WMF())
	if err != nil {
		t.Fatal(err)
	}
	if Detect(metafiletest.WMF()) != WMF {
		t.Error("the WMF is not detected")
	}
	img := render(t, data)
	if b := img.Bounds(); b.Dx() != 192 || b.Dy() != 96 {
		t.Fatalf("the WMF draws %v, want 192x96: two inches by one", b)
	}
	at := func(x, y float64) color.NRGBA { return img.NRGBAAt(int(x*192/2880), int(y*96/1440)) }
	for _, c := range []struct {
		x, y float64
		want color.NRGBA
		what string
	}{
		{500, 300, color.NRGBA{255, 0, 0, 255}, "the rectangle's inside"},
		{2300, 550, color.NRGBA{0, 0, 255, 255}, "the ellipse's middle"},
		{1400, 900, color.NRGBA{0, 128, 0, 255}, "the triangle's inside"},
		{1400, 150, color.NRGBA{255, 255, 255, 255}, "nothing between the shapes"},
	} {
		if got := at(c.x, c.y); got != c.want {
			t.Errorf("%s is %v, want %v", c.what, got, c.want)
		}
	}
	if !strings.Contains(string(data), ">Hello</text>") || !strings.Contains(string(data), `font-weight="bold"`) {
		t.Errorf("the SVG lacks its bold text:\n%s", data)
	}
	if !strings.Contains(string(data), "<image ") {
		t.Errorf("the SVG lacks its bitmap:\n%s", data)
	}
	golden.Check(t, "testdata", "wmf", img, golden.Tolerance{})
}

// An EMF draws as SVG at its frame's size, its bounds its view: its
// rectangle red, its filled path blue, its Bézier and its text.
func TestAnEMFDrawsAsSVG(t *testing.T) {
	if Detect(metafiletest.EMF()) != EMF {
		t.Error("the EMF is not detected")
	}
	data, err := SVG(metafiletest.EMF())
	if err != nil {
		t.Fatal(err)
	}
	img := render(t, data)
	w := int(math.Round(50 / 25.4 * 96))
	if b := img.Bounds(); b.Dx() != w {
		t.Fatalf("the EMF draws %v, want %d wide: its 50 mm frame", b, w)
	}
	scale := float64(w) / 200
	at := func(x, y float64) color.NRGBA { return img.NRGBAAt(int(x*scale), int(y*scale)) }
	if got := at(50, 50); got != (color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("the rectangle's inside is %v, want red", got)
	}
	if got := at(155, 70); got != (color.NRGBA{0, 0, 255, 255}) {
		t.Errorf("the path's inside is %v, want blue", got)
	}
	if !strings.Contains(string(data), ">World</text>") {
		t.Errorf("the SVG lacks its text:\n%s", data)
	}
	golden.Check(t, "testdata", "emf", img, golden.Tolerance{})
}

// What is neither kind of metafile, or is cut short, is refused.
func TestNotAMetafileIsRefused(t *testing.T) {
	for name, data := range map[string][]byte{
		"text":          []byte("not a metafile at all, just words"),
		"cut WMF":       metafiletest.WMF()[:20],
		"cut EMF":       metafiletest.EMF()[:60],
		"no extent EMF": func() []byte { b := metafiletest.EMF(); copy(b[8:], make([]byte, 32)); return b }(),
	} {
		if _, err := SVG(data); err == nil {
			t.Errorf("%s draws", name)
		}
	}
}

// A metafile that would draw past the bound on its SVG is refused with
// ErrTooLarge rather than drawn without end.
func TestAHugeMetafileIsRefused(t *testing.T) {
	b := metafiletest.WMF()
	end := b[len(b)-6:]
	rect := b[:len(b)-6]
	for range 200000 {
		rect = append(rect, 7, 0, 0, 0, 0x1B, 0x04, 0xE8, 0x03, 0x84, 0x03, 0x64, 0x00, 0x64, 0x00)
	}
	if _, err := SVG(append(rect, end...)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a metafile of 200000 rectangles draws with %v, want ErrTooLarge", err)
	}
}

// A bitmap whose header claims more palette colours than it carries,
// or a negative text length, is refused, not allocated for or read past.
func TestADamagedBitmapOrTextIsNotDrawn(t *testing.T) {
	dib := make([]byte, 52)
	binary.LittleEndian.PutUint32(dib, 40)
	binary.LittleEndian.PutUint32(dib[4:], 1)
	binary.LittleEndian.PutUint32(dib[8:], 1)
	binary.LittleEndian.PutUint16(dib[14:], 8)
	binary.LittleEndian.PutUint32(dib[32:], 0xFFFFFFF0)
	if _, ok := decodeDIB(dib); ok {
		t.Error("a bitmap claiming four billion colours decodes")
	}
	p := newPlayer()
	p.wmfRecord(wmfTextOut, []byte{0x38, 0xFF, 'a', 'b', 0, 0, 0, 0})
	if p.out.Len() != 0 {
		t.Errorf("a text of negative length draws %q", p.out.String())
	}
}

// A metafile, however damaged, draws as SVG that loads, or is refused.
func FuzzSVG(f *testing.F) {
	f.Add(metafiletest.WMF())
	f.Add(metafiletest.EMF())
	f.Fuzz(func(t *testing.T, data []byte) {
		out, err := SVG(data)
		if err != nil {
			return
		}
		if _, err := svg.Load(out); err != nil {
			t.Fatalf("the SVG of a metafile does not load: %v", err)
		}
	})
}
