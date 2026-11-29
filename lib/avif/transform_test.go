package avif

import (
	"image"
	"testing"
)

// A picture with a clean aperture, a rotation and a mirror shows as
// avifdec writes it: libavif's conversion of its planes cut, turned a
// quarter anti-clockwise and flipped top for bottom, or flipped left
// for right.
func TestTransformsShowAsAvifdecShowsThem(t *testing.T) {
	for _, name := range []string{"transformed", "mirrored"} {
		f, err := parseFile(fixture(t, name+".avif"))
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.primaryPicture()
		if err != nil {
			t.Fatal(err)
		}
		fp := loadPlanes(t, name+"-0")
		img, err := toImage(&fp.planes, fp.alpha, fp.premultiplied, fp.sig)
		if err != nil {
			t.Fatal(err)
		}
		sameImage(t, name, p.show.apply(img), loadPNG(t, name+"-0.shown"), false)
	}
}

// Every rotation and mirror moves a corner pixel where its definition
// says: irot turns anti-clockwise, imir 0 flips top for bottom and
// imir 1 left for right; a clean aperture alone is copied out.
func TestEveryTransformMovesPixelsAsDefined(t *testing.T) {
	src := image.NewNRGBA64(image.Rect(0, 0, 3, 2))
	src.Pix[0] = 1
	src.Pix[len(src.Pix)-8] = 2
	for _, c := range []struct {
		t        transform
		w, h     int
		first    image.Point
		lastSeen image.Point
	}{
		{transform{turns: 1}, 2, 3, image.Pt(0, 2), image.Pt(1, 0)},
		{transform{turns: 2}, 3, 2, image.Pt(2, 1), image.Pt(0, 0)},
		{transform{turns: 3}, 2, 3, image.Pt(1, 0), image.Pt(0, 2)},
		{transform{mirror: true}, 3, 2, image.Pt(0, 1), image.Pt(2, 0)},
		{transform{mirror: true, mirrorX: true}, 3, 2, image.Pt(2, 0), image.Pt(0, 1)},
		{transform{crop: &cropRect{0, 0, 2, 1}}, 2, 1, image.Pt(0, 0), image.Pt(-1, -1)},
	} {
		in := *src
		in.Pix = append([]uint8(nil), src.Pix...)
		got := c.t.apply(&in).(*image.NRGBA64)
		if got.Rect.Dx() != c.w || got.Rect.Dy() != c.h {
			t.Errorf("%+v: %v", c.t, got.Rect)
			continue
		}
		if got.Pix[got.PixOffset(c.first.X, c.first.Y)] != 1 {
			t.Errorf("%+v: the first pixel is not at %v", c.t, c.first)
		}
		if c.lastSeen.X >= 0 && got.Pix[got.PixOffset(c.lastSeen.X, c.lastSeen.Y)] != 2 {
			t.Errorf("%+v: the last pixel is not at %v", c.t, c.lastSeen)
		}
		if w, h := c.t.size(3, 2); w != c.w || h != c.h {
			t.Errorf("%+v sizes 3x2 to %dx%d", c.t, w, h)
		}
	}
}
