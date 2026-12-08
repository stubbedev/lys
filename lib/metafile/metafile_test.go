package metafile

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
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

// Clips, patterns, compressed and 16-bit bitmaps, PolyDraw paths and
// text in its two rarer forms draw: a fill clipped to a square and one
// with a hole excluded, a cross hatch, a bitmap pattern, an RLE8 and a
// 16-bit bitmap, a closed green triangle, and the texts.
func TestAnEMFsClipsPatternsAndBitmapsDraw(t *testing.T) {
	data, err := SVG(metafiletest.Features())
	if err != nil {
		t.Fatal(err)
	}
	img := render(t, data)
	scale := float64(img.Bounds().Dx()) / 400
	at := func(x, y float64) color.NRGBA { return img.NRGBAAt(int(x*scale), int(y*scale)) }
	red, blue, white, green := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 0, 255, 255}, color.NRGBA{255, 255, 255, 255}, color.NRGBA{0, 128, 0, 255}
	for _, c := range []struct {
		x, y float64
		want color.NRGBA
		what string
	}{
		{50, 50, red, "the clipped fill inside its clip"},
		{150, 150, red, "the 16-bit bitmap"},
		{120, 10, blue, "the fill with a hole, outside the hole"},
		{150, 50, white, "the hole excluded from the fill"},
		{50, 150, blue, "the RLE8 bitmap"},
		{250, 170, green, "the PolyDraw triangle"},
	} {
		if got := at(c.x, c.y); got != c.want {
			t.Errorf("%s is %v at %g, %g, want %v", c.what, got, c.x, c.y, c.want)
		}
	}
	if got := at(100+50, 100-5); got == red {
		t.Error("the red fill clipped to the first square shows past it")
	}
	count := func(x0, x1 float64, pred func(color.NRGBA) bool) int {
		n := 0
		for y := 5.0; y < 95; y++ {
			for x := x0; x < x1; x++ {
				if pred(at(x, y)) {
					n++
				}
			}
		}
		return n
	}
	dark := count(205, 295, func(c color.NRGBA) bool { return c.R < 64 && c.G < 64 && c.B < 64 })
	if dark < 400 || dark > 5000 {
		t.Errorf("the cross hatch has %d dark points of 8100, want its lines on white", dark)
	}
	reds := count(305, 395, func(c color.NRGBA) bool { return c.R > 150 && c.G < 120 })
	greens := count(305, 395, func(c color.NRGBA) bool { return c.G > 150 && c.R < 120 })
	if reds < 1000 || greens < 1000 {
		t.Errorf("the bitmap pattern has %d red and %d green points, want it tiled with both", reds, greens)
	}
	if !strings.Contains(string(data), ">Tiny</text>") || !strings.Contains(string(data), `x="300 320 340 360"`) {
		t.Errorf("the SVG lacks the small text or the spaced text's positions:\n%s", data)
	}
	golden.Check(t, "testdata", "emf-features", img, golden.Tolerance{})
}

// pngBytes is a 2 by 2 PNG of one colour.
func pngBytes(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A dual EMF draws from its EMF+ records and leaves out its EMF drawing
// but for what follows GetDC: its solid fills, gradient, outline, path,
// transformed ellipse, clipped fill, centred text and image, and not the
// black rectangle its EMF records draw over them.
func TestADualEMFDrawsFromItsEMFPlusRecords(t *testing.T) {
	data, err := SVG(metafiletest.Plus(pngBytes(t, color.NRGBA{128, 0, 128, 255})))
	if err != nil {
		t.Fatal(err)
	}
	img := render(t, data)
	scale := float64(img.Bounds().Dx()) / 400
	at := func(x, y float64) color.NRGBA { return img.NRGBAAt(int(x*scale), int(y*scale)) }
	for _, c := range []struct {
		x, y float64
		want color.NRGBA
		what string
	}{
		{50, 50, color.NRGBA{255, 0, 0, 255}, "the red rectangle"},
		{150, 170, color.NRGBA{0, 128, 0, 255}, "the path triangle"},
		{340, 140, color.NRGBA{255, 255, 0, 255}, "the ellipse the world transform moves"},
		{50, 150, color.NRGBA{255, 0, 255, 255}, "the fill inside its clip"},
		{370, 170, color.NRGBA{0, 255, 255, 255}, "the GetDC square"},
		{360, 30, color.NRGBA{128, 0, 128, 255}, "the image"},
	} {
		if got := at(c.x, c.y); got != c.want {
			t.Errorf("%s is %v at %g, %g, want %v", c.what, got, c.x, c.y, c.want)
		}
	}
	if got := at(250, 180); got == (color.NRGBA{255, 0, 255, 255}) {
		t.Error("the clipped fill shows past its clip")
	}
	if got := at(150, 50); got == (color.NRGBA{0, 0, 0, 255}) {
		t.Error("the EMF records' black rectangle is drawn over the EMF+ drawing")
	}
	left, right := at(205, 50), at(295, 50)
	if left.B <= 150 || left.G >= 100 || right.G <= 150 || right.B >= 100 {
		t.Errorf("the gradient runs %v to %v, want blue to green", left, right)
	}
	if !strings.Contains(string(data), ">Plus</text>") || !strings.Contains(string(data), `text-anchor="middle"`) {
		t.Errorf("the SVG lacks its centred text:\n%s", data)
	}
	golden.Check(t, "testdata", "emfplus", img, golden.Tolerance{})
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
	f.Add(metafiletest.Features())
	f.Add(metafiletest.Plus([]byte("\x89PNG\r\n\x1a\nnot really")))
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
