package render

import (
	"fmt"
	"image"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// channelGap is the largest difference between a channel of a and the
// same channel of b.
func channelGap(a, b Color) int {
	gap := 0
	for shift := 0; shift < 32; shift += 8 {
		d := int(a>>shift&0xff) - int(b>>shift&0xff)
		gap = max(gap, d, -d)
	}
	return gap
}

// assertWithinOne fails on a pixel of got more than 1 per channel from
// want's.
func assertWithinOne(t *testing.T, name string, got, want *Canvas) {
	t.Helper()
	for y := range got.h {
		for x := range got.w {
			if g, w := got.get(x, y), want.get(x, y); channelGap(g, w) > 1 {
				t.Fatalf("%s: (%d,%d) = %#08x, the float32 sample's %#08x: %d apart, want at most 1", name, x, y, g, w, channelGap(g, w))
			}
		}
	}
}

// The axis path's sample, blended in fixed point, lands within 1 per
// channel of bilinear's float32 one: over random texels, saturated and
// clear ones among them, at random points and at the fractions its
// weights round at, inside src and across its edges, where the texels
// outside are transparent.
func TestAnAxisSampleIsWithinOneOfTheFloatSample(t *testing.T) {
	fractions := [...]float32{
		0, math.Nextafter32(0, 1), 0.5,
		math.Nextafter32(0.5/axisOne, 0), 0.5 / axisOne, math.Nextafter32(0.5/axisOne, 1),
		math.Nextafter32(1-0.5/axisOne, 0), 1 - 0.5/axisOne, math.Nextafter32(1, 0),
	}
	r := rand.New(rand.NewPCG(750, 1))
	src := Rect{X: 2, Y: 1, W: 6, H: 5}
	var grid [8][10]Color
	at := func(px, py int) Color { return grid[py][px] }
	differ := 0
	const samples = 1 << 18
	for i := range samples {
		if i%256 == 0 {
			shared := premulNoise(r, RGB(30, 160, 90))
			for y := range grid {
				for x := range grid[y] {
					grid[y][x] = premulNoise(r, shared)
					if r.IntN(6) == 0 {
						grid[y][x] = 0xffff_ffff
					}
				}
			}
		}
		x := float32(src.X-2) + r.Float32()*float32(src.W+3)
		y := float32(src.Y-2) + r.Float32()*float32(src.H+3)
		if i%2 == 0 {
			x = float32(math.Floor(float64(x))) + fractions[r.IntN(len(fractions))]
			y = float32(math.Floor(float64(y))) + fractions[r.IntN(len(fractions))]
		}
		got, want := refAxisBilinear(src, x, y, at), bilinear(src, x, y, texels{at: at})
		switch gap := channelGap(got, want); {
		case gap > 1:
			t.Fatalf("at (%v, %v) the axis sample is %#08x, bilinear's %#08x: %d apart, want at most 1", x, y, got, want, gap)
		case gap == 1:
			differ++
		}
	}
	t.Logf("%d of %d samples 1 apart, the rest the same", differ, samples)
}

// Each channel of the fixed-point blend stays in its own lane: a texel
// lit in one channel alone blends, at every pair of weights, to that
// channel's exact rounding and leaves the other three clear, and four
// saturated texels blend to saturation without carrying.
func TestTheAxisBlendKeepsEachChannelInItsLane(t *testing.T) {
	weights := []uint64{axisOne}
	for w := uint64(0); w < axisOne; w += 13 {
		weights = append(weights, w)
	}
	for shift := 0; shift < 32; shift += 8 {
		lit := Color(0xff) << shift
		for _, wx := range weights {
			for _, wy := range weights {
				got := lerpTexels(lit, 0, wx).lerp(lerpTexels(lit, lit, wx), wy)
				exact := (255*(axisOne-wx)*(axisOne-wy) + 255*axisOne*wy + axisOne*axisOne/2) >> (2 * axisBits)
				if want := Color(exact) << shift; got != want {
					t.Fatalf("channel at bit %d, weights %d, %d: blended %#08x, want %#08x", shift, wx, wy, got, want)
				}
				if got := lerpTexels(0xffff_ffff, 0xffff_ffff, wx).lerp(lerpTexels(0xffff_ffff, 0xffff_ffff, wx), wy); got != 0xffff_ffff {
					t.Fatalf("saturated texels at weights %d, %d blended %#08x, want 0xffffffff", wx, wy, got)
				}
			}
		}
	}
}

// A layer and a picture composited through a map that scales and moves
// land within 1 per channel of the float32 sample, onto a clear canvas:
// at random scales, flipped, magnified many times and shrunk past one
// texel a pixel, at random offsets and opacities, from a src reaching
// past the layer, and from pictures read in place, from a sub-image and
// through At.
func TestAScaledCompositeIsWithinOneOfTheFloatSample(t *testing.T) {
	const w, h = 48, 36
	r := rand.New(rand.NewPCG(750, 2))
	whole, sub, other := noisyImages()
	pictures := []image.Image{whole, sub, other}
	clear := func() *Canvas { return New(make([]byte, Stride(w)*h), Stride(w), w, h) }
	for i := range 640 {
		base := clear()
		l := base.Layer(nil, base.Rect())
		shared := premulNoise(r, RGB(200, 90, 40))
		for y := range h {
			for x := range w {
				l.cv.set(x, y, premulNoise(r, shared))
			}
		}
		axis := func() float64 {
			s := []float64{0.11, 0.5, 0.83, 0.95, 1.04, 1.08, 1.7, 3.3, 7.9}[r.IntN(9)] * (1 + (r.Float64()-0.5)/8)
			if r.IntN(4) == 0 {
				return -s
			}
			return s
		}
		m := Translate(r.Float64()*60-12, r.Float64()*44-8).Mul(Scale(axis(), axis()))
		if mp, ok := MappedOf(Affine3(m)); !ok || !mp.axisAligned() {
			t.Fatalf("map %v is not axis-aligned", m)
		}
		src := Rect{X: r.IntN(12) - 4, Y: r.IntN(10) - 4, W: 6 + r.IntN(w), H: 4 + r.IntN(h)}
		alpha := []float64{1, 0.7, 0.31, 0.02}[i%4]
		name := fmt.Sprintf("case %d %v src %+v alpha %v", i, m, src, alpha)
		got, want := clear(), clear()
		got.Composite(l, src, m, alpha)
		refCompositeMapped(want, l, src, m, alpha, floatSample)
		assertWithinOne(t, "layer "+name, got, want)
		l.Free()
		pic := pictures[i%len(pictures)]
		got, want = clear(), clear()
		got.PushAlpha(alpha)
		want.PushAlpha(alpha)
		got.DrawImageMapped(pic, src, m)
		refDrawImageMapped(want, pic, src, m, floatSample)
		assertWithinOne(t, fmt.Sprintf("picture %d %s", i%len(pictures), name), got, want)
	}
}

// A card's layer composited through a lift's scales does about an
// entry's work for each pixel it blends: it blends at most the scaled
// card's pixels, and each of the card's texel rows once across the
// columns it spans, about one texel pair a pixel, not one per row of
// pixels it serves, allocating nothing once its scratch is sized.
// Clipped away, it blends nothing and reads no texel.
func TestALiftedCompositeDoesAnEntrysWorkPerPixel(t *testing.T) {
	const w, h = 400, 300
	cv := New(make([]byte, Stride(w)*h), Stride(w), w, h)
	cv.ClearDevice(cv.Rect(), RGB(250, 250, 250))
	card := Rect{X: 100, Y: 80, W: 200, H: 140}
	l := cv.Layer(nil, card)
	defer l.Free()
	l.Canvas().RoundedRect(card, 16, RGBA(30, 30, 40, 240))
	cx, cy := float64(card.X)+float64(card.W)/2, float64(card.Y)+float64(card.H)/2
	cv.Composite(l, card, Scale(1.08, 1.08).About(cx, cy), 0.7)
	cv.ResetTouched()
	cv.Composite(l, card, Translate(0, -8), 0.7)
	entry := cv.ResetTouched()
	for _, s := range []float64{0.92, 0.97, 1.04, 1.08} {
		cv.texelBlends = 0
		allocs := testbuild.Mallocs(func() { cv.Composite(l, card, Scale(s, s).About(cx, cy), 0.7) })
		blended, texels := cv.ResetTouched(), cv.texelBlends
		cols, rows := int(math.Ceil(s*float64(card.W)))+1, int(math.Ceil(s*float64(card.H)))+1
		if blended == 0 || blended > cols*rows {
			t.Errorf("at scale %v the card blended %d pixels, want some and at most its scaled %dx%d; it blended %d entering", s, blended, cols, rows, entry)
		}
		if texels > card.H*cols {
			t.Errorf("at scale %v the card blended %d texel pairs, want each of its %d texel rows once across its %d columns, %d", s, texels, card.H, cols, card.H*cols)
		}
		if limit := int(float64(blended)/s) + 2*cols; texels > limit {
			t.Errorf("at scale %v the card blended %d texel pairs for %d pixels, want about one a pixel, the %v more rows a shrink reads, at most %d", s, texels, blended, 1/s, limit)
		}
		if testbuild.AllocBudgetsHold && allocs != 0 {
			t.Errorf("at scale %v the composite allocated %d times, want none", s, allocs)
		}
	}
	cv.texelBlends = 0
	prev := cv.PushClipDevice(Rect{W: 10, H: 10})
	cv.Composite(l, card, Scale(1.08, 1.08).About(cx, cy), 0.7)
	cv.PopClip(prev)
	if blended, texels := cv.ResetTouched(), cv.texelBlends; blended != 0 || texels != 0 {
		t.Errorf("clipped away, the card blended %d pixels and %d texel pairs, want none", blended, texels)
	}
}
