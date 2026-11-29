package render

import (
	"fmt"
	"image"
	"image/color"
	"math/rand/v2"
	"runtime"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// refDrawImageMapped is DrawImageMapped through the closure-fed
// bilinear sample, pixel by pixel.
func refDrawImageMapped(c *Canvas, img image.Image, src Rect, m Affine) {
	b := img.Bounds()
	src = src.Intersect(Rect{X: b.Min.X, Y: b.Min.Y, W: b.Dx(), H: b.Dy()})
	if src.Empty() || c.alphaScale == 0 {
		return
	}
	dst := m.MapBounds(src).Intersect(c.clip).Intersect(c.Rect())
	mp, ok := MappedOf(Affine3(m.Mul(Translate(float64(b.Min.X), float64(b.Min.Y)))))
	if !ok {
		return
	}
	local := Rect{X: src.X - b.Min.X, Y: src.Y - b.Min.Y, W: src.W, H: src.H}
	at := func(px, py int) Color { return pixelColor(img, nil, b.Min.X+px, b.Min.Y+py) }
	for y := dst.Y; y < dst.Y+dst.H; y++ {
		for x := dst.X; x < dst.X+dst.W; x++ {
			sx, sy, ok := mp.At(x, y)
			if !ok {
				continue
			}
			if col := refBilinear(local, sx-0.5, sy-0.5, at); col != 0 {
				c.blend(x, y, col)
			}
		}
	}
}

// noisyImages is a premultiplied RGBA picture with an offset origin,
// its sub-image, and the same pixels in a type read through At.
func noisyImages() (whole *image.RGBA, sub image.Image, other image.Image) {
	r := rand.New(rand.NewPCG(3, 5))
	whole = image.NewRGBA(image.Rect(4, 3, 40, 30))
	nrgba := image.NewNRGBA64(whole.Rect)
	for y := whole.Rect.Min.Y; y < whole.Rect.Max.Y; y++ {
		for x := whole.Rect.Min.X; x < whole.Rect.Max.X; x++ {
			c := premulNoise(r, RGB(30, 160, 90))
			whole.SetRGBA(x, y, color.RGBA{R: c.R(), G: c.G(), B: c.B(), A: c.A()})
			nrgba.Set(x, y, color.RGBA{R: c.R(), G: c.G(), B: c.B(), A: c.A()})
		}
	}
	return whole, whole.SubImage(image.Rect(10, 8, 33, 26)), nrgba
}

// A picture drawn through a map lands the pixels the closure-fed
// bilinear sample gives, scaled and moved (the fast axis path), turned,
// from a sub-image with its own origin and from a type read through At,
// under the canvas's clip, opacity and brightness.
func TestDrawImageMappedMatchesTheClosureFedSample(t *testing.T) {
	whole, sub, other := noisyImages()
	maps := []Affine{
		Translate(-3, 2),
		Translate(1.25, -0.5).Mul(Scale(0.83, 0.83)),
		Translate(-6, -4).Mul(Scale(1.7, 1.31)),
		Rotate(23).About(20, 14),
	}
	for _, cc := range compositeCases()[:12] {
		for name, img := range map[string]image.Image{"whole": whole, "sub": sub, "other": other, "still": NewStillImage(whole)} {
			for i, m := range maps {
				got, _, _ := cc.canvases()
				want, _, _ := cc.canvases()
				src := Rect{X: 6, Y: 5, W: 30, H: 22}
				got.DrawImageMapped(img, src, m)
				refDrawImageMapped(want, img, src, m)
				assertSamePixels(t, fmt.Sprintf("%s %s map %d", cc.name, name, i), got, want)
			}
		}
	}
}

// A recorded DrawImageMapped plays as the raster one draws.
func TestDrawImageMappedRecordsWhatItDraws(t *testing.T) {
	whole, sub, _ := noisyImages()
	m := Translate(2.5, -1).Mul(Scale(1.4, 0.9))
	for name, img := range map[string]image.Image{"whole": whole, "sub": sub} {
		rec := NewRecorder(compositeW, compositeH, 120, 120)
		rec.DrawImageMapped(img, Rect{X: 0, Y: 0, W: 64, H: 64}, m)
		l := rec.Recording()
		got := New(make([]byte, Stride(compositeW)*compositeH), Stride(compositeW), compositeW, compositeH)
		l.Paint(got)
		l.End()
		want := New(make([]byte, Stride(compositeW)*compositeH), Stride(compositeW), compositeW, compositeH)
		want.DrawImageMapped(img, Rect{X: 0, Y: 0, W: 64, H: 64}, m)
		assertSamePixels(t, name, got, want)
	}
}

// TestAGrowingMappedCompositeAllocatesOnce is the gate of a genie slide's
// frames, each compositing its card's layer wider: an axis-aligned mapped
// composite sizes its scratch to the canvas the first time, so the
// composites after it allocate nothing however they grow.
func TestAGrowingMappedCompositeAllocatesOnce(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	cv, _ := newTestCanvas(400, 100)
	card := Rect{W: 50, H: 20}
	l := cv.Layer(nil, card)
	l.Canvas().FillRect(card, RGB(255, 255, 255))
	cv.Composite(l, card, Scale(1.5, 1), 1)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := 2; i <= 7; i++ {
		cv.Composite(l, card, Scale(float64(i), 1), 1)
	}
	runtime.ReadMemStats(&after)
	if n := after.Mallocs - before.Mallocs; n != 0 {
		t.Errorf("six mapped composites, each wider than the last, allocated %d times, want none", n)
	}
}
