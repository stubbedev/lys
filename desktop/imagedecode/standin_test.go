package imagedecode

import (
	"image"
	"testing"
)

// A stand-in scales a picture down as far as an eighth of each side
// while it stays a quarter as wide as the view shows it, and a picture
// under two megapixels has none.
func TestAStandInScalesAsFarAsTheViewAllows(t *testing.T) {
	for _, c := range []struct {
		size, box image.Point
		want      uint
	}{
		{image.Pt(6000, 4000), image.Pt(2048, 2048), 3},
		{image.Pt(6000, 4000), image.Pt(2880, 1800), 3},
		{image.Pt(6000, 4000), image.Pt(8000, 8000), 2},
		{image.Pt(2400, 1600), image.Pt(640, 480), 3},
		{image.Pt(1900, 1000), image.Pt(4000, 4000), 0},
		{image.Pt(1600, 1200), image.Pt(320, 240), 0},
	} {
		if got := standInShift(c.size, c.box); got != c.want {
			t.Errorf("a %v picture for a %v view stands in at 1/%d, want 1/%d", c.size, c.box, 1<<got, 1<<c.want)
		}
	}
}

// A picture only a little larger than the size wanted decodes whole:
// no scale-down keeps both its sides at least that large.
func TestAtLeastShiftKeepsBothSides(t *testing.T) {
	for _, c := range []struct {
		size       image.Point
		side       int
		max, shift uint
	}{
		{image.Pt(6000, 4000), 256, jpegCodec.maxShift, 3},
		{image.Pt(6000, 4000), 32, jpegCodec.maxShift, 3},
		{image.Pt(6000, 4000), 32, pngCodec.maxShift, 7},
		{image.Pt(4000, 300), 256, jpegCodec.maxShift, 0},
		{image.Pt(1024, 1024), 256, jpegCodec.maxShift, 2},
		{image.Pt(1020, 1020), 256, jpegCodec.maxShift, 1},
		{image.Pt(100, 100), 256, jpegCodec.maxShift, 0},
	} {
		if got := atLeastShift(c.size, image.Pt(c.side, c.side), c.max); got != c.shift {
			t.Errorf("a %v picture for %d pixels decodes at 1/%d, want 1/%d", c.size, c.side, 1<<got, 1<<c.shift)
		}
	}
}
