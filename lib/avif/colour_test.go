package avif

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixturePlanes is a picture libavif decoded, as testdata/README says
// avifref dumps it: its planes, its alpha plane (nil without one),
// whether that is premultiplied, and the colour coding it is in.
type fixturePlanes struct {
	planes
	alpha         *plane
	premultiplied bool
	sig           signal
}

func loadPlanes(t *testing.T, name string) fixturePlanes {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "ref", name+".planes.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(z)
	head, err := br.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	var fp fixturePlanes
	var lay, full, mc, cp, alphaKind int
	if _, err := fmt.Sscanf(head, "AVIFPLANES %d %d %d %d %d %d %d %d\n", &fp.width, &fp.height, &fp.depth, &lay, &full, &mc, &cp, &alphaKind); err != nil {
		t.Fatalf("%s: header %q: %v", name, head, err)
	}
	fp.layout = layout(lay)
	fp.sig = signal{primaries: uint16(cp), matrix: uint16(mc), fullRange: full == 1}
	read := func(w, h int) []uint16 {
		b := make([]byte, 2*w*h)
		if _, err := io.ReadFull(br, b); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		v := make([]uint16, w*h)
		for i := range v {
			v[i] = binary.LittleEndian.Uint16(b[2*i:])
		}
		return v
	}
	fp.pix[0], fp.stride[0] = read(fp.width, fp.height), fp.width
	if fp.layout != layout400 {
		sx, sy := fp.layout.shift()
		cw, ch := (fp.width+sx)>>sx, (fp.height+sy)>>sy
		for i := 1; i < 3; i++ {
			fp.pix[i], fp.stride[i] = read(cw, ch), cw
		}
	}
	if alphaKind != 0 {
		fp.alpha = &plane{pix: read(fp.width, fp.height), stride: fp.width}
		fp.premultiplied = alphaKind == 2
	}
	return fp
}

func loadPNG(t *testing.T, name string) image.Image {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "ref", name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return img
}

// refPixel is a reference pixel as 16-bit straight or premultiplied
// RGBA, as its PNG stores it: libavif's samples, unconverted. A
// premultiplied reference has its colour held to its alpha, as toImage
// holds it.
func refPixel(img image.Image, x, y int, premultiplied bool) [4]uint16 {
	var v [4]uint16
	switch m := img.(type) {
	case *image.NRGBA:
		c := m.NRGBAAt(x, y)
		v = [4]uint16{uint16(c.R) * 0x101, uint16(c.G) * 0x101, uint16(c.B) * 0x101, uint16(c.A) * 0x101}
	case *image.NRGBA64:
		c := m.NRGBA64At(x, y)
		v = [4]uint16{c.R, c.G, c.B, c.A}
	default:
		c := color.NRGBA64Model.Convert(img.At(x, y)).(color.NRGBA64)
		if c.A != 0xffff {
			panic(fmt.Sprintf("a reference PNG decodes to a %T with alpha", img))
		}
		v = [4]uint16{c.R, c.G, c.B, c.A}
	}
	if premultiplied {
		for i := range 3 {
			v[i] = min(v[i], v[3])
		}
	}
	return v
}

// gotPixel is a pixel of an image toImage made, as its buffer stores
// it, widened to 16 bits.
func gotPixel(img image.Image, x, y int) [4]uint16 {
	r := rasterOf(img)
	p := r.at(x, y)
	var v [4]uint16
	for i := range v {
		if r.bpp == 4 {
			v[i] = uint16(p[i]) * 0x101
		} else {
			v[i] = uint16(p[2*i])<<8 | uint16(p[2*i+1])
		}
	}
	return v
}

// sameImage fails unless got holds want's pixels exactly.
func sameImage(t *testing.T, name string, got, want image.Image, premultiplied bool) {
	t.Helper()
	if got.Bounds().Size() != want.Bounds().Size() {
		t.Fatalf("%s: %v, want %v", name, got.Bounds().Size(), want.Bounds().Size())
	}
	bad := 0
	for y := range want.Bounds().Dy() {
		for x := range want.Bounds().Dx() {
			g, w := gotPixel(got, x, y), refPixel(want, x, y, premultiplied)
			if g != w {
				if bad < 5 {
					t.Errorf("%s: pixel %d,%d is %v, libavif's %v", name, x, y, g, w)
				}
				bad++
			}
		}
	}
	if bad > 0 {
		t.Errorf("%s: %d of %d pixels differ", name, bad, want.Bounds().Dx()*want.Bounds().Dy())
	}
}

func refNames(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("testdata", "ref", "*.planes.gz"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no reference planes: %v", err)
	}
	names := make([]string, len(paths))
	for i, p := range paths {
		names[i] = strings.TrimSuffix(filepath.Base(p), ".planes.gz")
	}
	return names
}

// Every layout, depth, range, matrix and alpha kind libavif decoded
// converts to the RGBA libavif's own converter made of the same planes,
// to the bit, in the image type of its depth and alpha.
func TestPlanesConvertAsLibavifConvertsThem(t *testing.T) {
	for _, name := range refNames(t) {
		fp := loadPlanes(t, name)
		img, err := toImage(&fp.planes, fp.alpha, fp.premultiplied, fp.sig)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		want := map[[2]bool]string{
			{false, false}: "*image.RGBA", {false, true}: "*image.RGBA64",
		}[[2]bool{fp.alpha != nil && !fp.premultiplied, fp.depth > 8}]
		if fp.alpha != nil && !fp.premultiplied {
			want = map[bool]string{false: "*image.NRGBA", true: "*image.NRGBA64"}[fp.depth > 8]
		}
		if got := fmt.Sprintf("%T", img); got != want {
			t.Errorf("%s: a %s, want a %s", name, got, want)
		}
		sameImage(t, name, img, loadPNG(t, name), fp.premultiplied)
	}
}

// The codings libavif does not convert are refused by name rather than
// shown in the wrong colours.
func TestUnconvertibleCodingsAreRefused(t *testing.T) {
	for _, c := range []struct {
		l   layout
		sig signal
	}{
		{layout444, signal{matrix: 3, fullRange: true}},
		{layout444, signal{matrix: 10, fullRange: true}},
		{layout444, signal{matrix: 11, fullRange: true}},
		{layout444, signal{matrix: 13, fullRange: true}},
		{layout444, signal{matrix: 14, fullRange: true}},
		{layout444, signal{matrix: 15, fullRange: true}},
		{layout444, signal{matrix: mcYCgCo}},
		{layout420, signal{matrix: mcIdentity, fullRange: true}},
		{layout422, signal{matrix: mcIdentity, fullRange: true}},
	} {
		if _, err := newReformat(8, c.l, c.sig); err == nil || !strings.Contains(err.Error(), "unsupported") {
			t.Errorf("%v %+v converts: %v", c.l, c.sig, err)
		}
	}
	for _, sig := range []signal{{matrix: mcIdentity}, {matrix: mcYCgCo, fullRange: true}, {matrix: mcBT2020NCL}, {matrix: mcChromaDerivedNCL, primaries: 9}} {
		if _, err := newReformat(10, layout444, sig); err != nil {
			t.Errorf("%+v: %v", sig, err)
		}
	}
}

// Samples past their depth, which a corrupt stream can hold, clamp to
// it as libavif clamps them, instead of indexing past the tables.
func TestOutOfRangeSamplesClamp(t *testing.T) {
	p := planes{width: 2, height: 2, depth: 10, layout: layout420}
	p.pix[0], p.stride[0] = []uint16{0xffff, 1023, 0, 0x8000}, 2
	p.pix[1], p.stride[1] = []uint16{0xffff}, 1
	p.pix[2], p.stride[2] = []uint16{1023}, 1
	img, err := toImage(&p, &plane{pix: []uint16{0xffff, 1023, 0, 512}, stride: 2}, false, signal{matrix: mcBT601, fullRange: true})
	if err != nil {
		t.Fatal(err)
	}
	if a, b := gotPixel(img, 0, 0), gotPixel(img, 1, 0); a != b {
		t.Errorf("an out-of-range sample converts to %v, the depth's maximum to %v", a, b)
	}
}
