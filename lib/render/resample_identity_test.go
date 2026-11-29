package render

import (
	"image"
	"math/rand/v2"
	"testing"
)

// A resample whose box reduce lands on the destination's size, as a
// power-of-two level's does, writes what the cubic pass at a scale of
// one writes: the reduced pixels themselves.
func TestAnExactBoxReduceSkipsTheCubicPassUnchanged(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	src := image.NewNRGBA(image.Rect(0, 0, 97, 61))
	for i := range src.Pix {
		src.Pix[i] = uint8(r.UintN(256))
	}
	for _, k := range []int{1, 2, 4, 8} {
		w, h := (97+k-1)/k, (61+k-1)/k
		got := image.NewRGBA(image.Rect(0, 0, w, h))
		if err := ResampleTo(got, src, src.Rect); err != nil {
			t.Fatal(err)
		}
		want := image.NewRGBA(got.Rect)
		cubicScale(want, boxReduce(src, src.Rect, max(1, min(97/w, 61/h))))
		for i := range got.Pix {
			if got.Pix[i] != want.Pix[i] {
				t.Fatalf("1/%d: byte %d is %d, the cubic pass writes %d", k, i, got.Pix[i], want.Pix[i])
			}
		}
	}
}
