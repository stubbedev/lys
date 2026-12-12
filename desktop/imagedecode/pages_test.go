package imagedecode

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// flatNRGBA is a w x h picture of one colour.
func flatNRGBA(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}

var green = color.NRGBA{G: 255, A: 255}

// pageOf decodes page n of data and is its size and middle pixel.
func pageOf(t *testing.T, data []byte, n int) (image.Point, color.NRGBA) {
	t.Helper()
	p, err := OpenPage(bytes.NewReader(data), int64(len(data)), n)
	if err != nil {
		t.Fatalf("page %d: %v", n+1, err)
	}
	if mimeType, need, err := p.Measure(); err != nil || need <= 0 || mimeType == "" {
		t.Fatalf("page %d measures as %q of %d bytes, %v", n+1, mimeType, need, err)
	}
	img, err := p.Decode("page")
	if err != nil {
		t.Fatalf("decoding page %d: %v", n+1, err)
	}
	b := img.Bounds()
	return b.Size(), rgba(img, b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2)
}

// A TIFF of three directories has three pages, each decoding as its
// own picture, and none past them; a reduced image standing for one is
// no page of its own.
func TestPagedTIFFDecodesEachPage(t *testing.T) {
	data := imagedecodetest.PagedTIFF(flatNRGBA(6, 4, red), flatNRGBA(3, 5, green), flatNRGBA(7, 2, blue))
	n, err := Pages(bytes.NewReader(data), int64(len(data)))
	if n != 3 || err != nil {
		t.Fatalf("the TIFF has %d pages, %v; want 3", n, err)
	}
	for i, want := range []struct {
		size image.Point
		c    color.NRGBA
	}{{image.Pt(6, 4), red}, {image.Pt(3, 5), green}, {image.Pt(7, 2), blue}} {
		if size, c := pageOf(t, data, i); size != want.size || c != want.c {
			t.Errorf("page %d is %v of %v, want %v of %v", i+1, size, c, want.size, want.c)
		}
	}
	for _, n := range []int{-1, 3} {
		if _, err := OpenPage(bytes.NewReader(data), int64(len(data)), n); err == nil {
			t.Errorf("page %d of three opened", n+1)
		}
	}
	thumbed := imagedecodetest.TIFFRaw("II*\x00", imagedecodetest.RGBIFD(flatNRGBA(6, 4, red), false,
		imagedecodetest.RGBIFD(flatNRGBA(2, 2, red), true, imagedecodetest.RGBIFD(flatNRGBA(3, 3, green), false, nil))))
	if n, err := Pages(bytes.NewReader(thumbed), int64(len(thumbed))); n != 2 || err != nil {
		t.Fatalf("the TIFF of two pages and a thumbnail has %d pages, %v; want 2", n, err)
	}
	if size, c := pageOf(t, thumbed, 1); size != image.Pt(3, 3) || c != green {
		t.Errorf("past the thumbnail, page 2 is %v of %v, want the green 3x3 page", size, c)
	}
}

// A TIFF whose link to its second directory leads past its end, or back
// to its first, has its first page alone, and says the rest is damaged.
func TestPagedTIFFBrokenChainKeepsItsFirstPage(t *testing.T) {
	for name, link := range map[string]func(data []byte) uint32{
		"past the end": func(data []byte) uint32 { return uint32(len(data)) + 1000 },
		"to itself":    func(data []byte) uint32 { return binary.LittleEndian.Uint32(data[4:]) },
	} {
		data := imagedecodetest.PagedTIFF(flatNRGBA(6, 4, red), flatNRGBA(3, 5, green))
		binary.LittleEndian.PutUint32(data[len(data)-4:], link(data))
		n, err := Pages(bytes.NewReader(data), int64(len(data)))
		if n != 1 || !errors.Is(err, ErrPagesDamaged) {
			t.Fatalf("%s: the TIFF has %d pages, %v; want 1, damaged", name, n, err)
		}
		if size, c := pageOf(t, data, 0); size != image.Pt(6, 4) || c != red {
			t.Errorf("%s: page 1 is %v of %v, want the red 6x4 page", name, size, c)
		}
		if _, err := OpenPage(bytes.NewReader(data), int64(len(data)), 1); !errors.Is(err, ErrPagesDamaged) {
			t.Errorf("%s: page 2 opens with %v, want damaged", name, err)
		}
	}
}

// An MPO's pages are its first picture, the file, and each other its
// index lists, decoding as its own JPEG.
func TestMPOPagesAreItsPictures(t *testing.T) {
	data := imagedecodetest.MPO(nil, imagedecodetest.JPEG(24, 16, red), imagedecodetest.JPEG(8, 8, blue), imagedecodetest.JPEG(16, 8, green))
	n, err := Pages(bytes.NewReader(data), int64(len(data)))
	if n != 3 || err != nil {
		t.Fatalf("the MPO has %d pages, %v; want 3", n, err)
	}
	for i, want := range []struct {
		size image.Point
		c    color.NRGBA
	}{{image.Pt(24, 16), red}, {image.Pt(8, 8), blue}, {image.Pt(16, 8), green}} {
		if size, c := pageOf(t, data, i); size != want.size || !near(c, want.c) {
			t.Errorf("page %d is %v of %v, want %v of %v", i+1, size, c, want.size, want.c)
		}
	}
}

// An MPO whose second entry runs past the file's end has its first
// page alone, damaged; one whose second picture is no JPEG counts it,
// and it fails to decode while the first decodes.
func TestMPOBrokenSecondPicture(t *testing.T) {
	first, second := imagedecodetest.JPEG(24, 16, red), imagedecodetest.JPEG(8, 8, blue)
	past := imagedecodetest.MPO([]uint32{0, uint32(len(second)) + 4096}, first, second)
	if n, err := Pages(bytes.NewReader(past), int64(len(past))); n != 1 || !errors.Is(err, ErrPagesDamaged) {
		t.Errorf("the MPO whose second picture runs past its end has %d pages, %v; want 1, damaged", n, err)
	}
	garbage := bytes.Repeat([]byte{0x5a}, len(second))
	broken := imagedecodetest.MPO(nil, first, garbage)
	if n, err := Pages(bytes.NewReader(broken), int64(len(broken))); n != 2 || err != nil {
		t.Fatalf("the MPO of a garbled second picture has %d pages, %v; want 2", n, err)
	}
	if size, c := pageOf(t, broken, 0); size != image.Pt(24, 16) || !near(c, red) {
		t.Errorf("page 1 is %v of %v, want the red 24x16 picture", size, c)
	}
	p, err := OpenPage(bytes.NewReader(broken), int64(len(broken)), 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Decode("page 2"); err == nil {
		t.Error("the garbled second picture decoded")
	}
	var out bytes.Buffer
	if _, err := p.WriteTo(&out); err != nil || !bytes.Equal(out.Bytes(), garbage) {
		t.Errorf("page 2 writes %d bytes, %v; want the garbled picture's %d", out.Len(), err, len(garbage))
	}
}

// A picture of one page, a JPEG without an index or a PNG, is its own
// one page; nothing past it opens.
func TestSinglePictureIsOnePage(t *testing.T) {
	for name, data := range map[string][]byte{
		"jpeg": imagedecodetest.JPEG(8, 8, red),
		"png":  imagedecodetest.PNG(flatNRGBA(4, 4, green)),
		"tiny": {1, 2},
	} {
		if n, err := Pages(bytes.NewReader(data), int64(len(data))); n != 1 || err != nil {
			t.Errorf("%s has %d pages, %v; want 1", name, n, err)
		}
		if _, err := OpenPage(bytes.NewReader(data), int64(len(data)), 1); err == nil {
			t.Errorf("page 2 of the %s opened", name)
		}
	}
}

func FuzzPages(f *testing.F) {
	f.Add(imagedecodetest.PagedTIFF(flatNRGBA(2, 2, red), flatNRGBA(1, 1, blue)))
	f.Add(imagedecodetest.MPO(nil, imagedecodetest.JPEG(8, 8, red), imagedecodetest.JPEG(8, 8, blue)))
	f.Fuzz(func(t *testing.T, data []byte) {
		r := bytes.NewReader(data)
		n, _ := Pages(r, int64(len(data)))
		if n < 1 || n > maxPages {
			t.Fatalf("%d pages", n)
		}
		for i := range n {
			p, err := OpenPage(r, int64(len(data)), i)
			if err != nil {
				t.Fatalf("page %d of %d: %v", i+1, n, err)
			}
			_, _, _ = p.Measure()
		}
	})
}
