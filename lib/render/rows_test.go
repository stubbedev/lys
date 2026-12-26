package render

import (
	"bytes"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestScaleIsUnormMulOnEveryLane(t *testing.T) {
	for k := range 256 {
		for ch := range 256 {
			col := Color(uint32(ch)<<24 | uint32(ch)<<16 | uint32(255-ch)<<8 | uint32(ch/2))
			if got, want := col.Scale(uint8(k)), modulateRef(col, uint8(k)); got != want {
				t.Fatalf("(%#08x).Scale(%d) = %#08x, want %#08x", col, k, got, want)
			}
		}
	}
}

func TestEveryPremultiplyIsUnormMul(t *testing.T) {
	for a := range 256 {
		for v := range 256 {
			s := Straight{R: uint8(v), G: uint8(255 - v), B: uint8(v / 2), A: uint8(a)}
			want := modulateRef(Color(0xff000000|uint32(v)<<16|uint32(255-v)<<8|uint32(v/2)), uint8(a))
			if got := s.Premultiply(); got != want {
				t.Fatalf("%+v.Premultiply() = %#08x, want %#08x", s, got, want)
			}
			if got := RGBA(s.R, s.G, s.B, s.A); got != want {
				t.Fatalf("RGBA(%+v) = %#08x, want %#08x", s, got, want)
			}
		}
	}
}

func TestMixMatchesThePerChannelCrossFade(t *testing.T) {
	for w := range uint64(256) {
		for a := range uint32(256) {
			for b := range uint32(256) {
				ref := (a*(255-uint32(w)) + b*uint32(w) + 127) / 255
				want := Color(ref<<24 | ref<<16 | ref<<8 | ref)
				if got := mix(Color(a*0x01010101), Color(b*0x01010101), w); got != want {
					t.Fatalf("mix(%d, %d, %d) = %#08x, want %#08x", a, b, w, got, want)
				}
			}
		}
	}
}

// The per-pixel passes the row kernels replaced, kept as the reference
// the kernels must match byte for byte.

func refCompositeShift(c *Canvas, l *Layer, src Rect, dx, dy int, alpha float64) {
	src = src.Intersect(l.cv.Rect())
	prev := c.PushAlpha(alpha)
	defer c.PopAlpha(prev)
	if c.alphaScale == 0 {
		return
	}
	dst := Translate(float64(dx), float64(dy)).MapBounds(src).Intersect(c.clip).Intersect(c.Rect())
	for y := dst.Y; y < dst.Y+dst.H; y++ {
		for x := dst.X; x < dst.X+dst.W; x++ {
			sx, sy := x-dx, y-dy
			if sx < src.X || sy < src.Y || sx >= src.X+src.W || sy >= src.Y+src.H {
				continue
			}
			if col := l.cv.get(sx, sy); col != 0 {
				c.blend(x, y, col)
			}
		}
	}
}

func refCrossFade(l, other *Layer, region Rect, t float64) {
	region = region.Intersect(l.cv.Rect()).Intersect(other.cv.Rect())
	t = min(1, max(0, t))
	w := uint32(math.Round(t * 255))
	for y := region.Y; y < region.Y+region.H; y++ {
		for x := region.X; x < region.X+region.W; x++ {
			a, b := l.cv.get(x, y), other.cv.get(x, y)
			if a == b {
				continue
			}
			mix := func(ca, cb uint8) uint32 { return (uint32(ca)*(255-w) + uint32(cb)*w + 127) / 255 }
			l.cv.set(x, y, Color(mix(a.A(), b.A())<<24|mix(a.R(), b.R())<<16|mix(a.G(), b.G())<<8|mix(a.B(), b.B())))
		}
	}
}

func refDrawLayer(c *Canvas, l *Layer, src Rect, mode BlendMode) {
	src = src.Intersect(l.cv.Rect()).Intersect(c.clip)
	for y := src.Y; y < src.Y+src.H; y++ {
		for x := src.X; x < src.X+src.W; x++ {
			col := l.cv.get(x, y)
			if col == 0 {
				continue
			}
			switch c.alphaScale {
			case 0:
				return
			case 255:
			default:
				col = col.Scale(c.alphaScale)
			}
			if mode == BlendNormal {
				c.set(x, y, col.over(c.get(x, y)))
				continue
			}
			c.set(x, y, blendPixel(mode, col, c.get(x, y)))
		}
	}
}

func refCompositeCrossFade(c *Canvas, from, to *Layer, region Rect, t float64) {
	mix := c.Layer(nil, region)
	defer mix.Free()
	refDrawLayer(mix.cv, from, region, BlendNormal)
	refCrossFade(mix, to, region, t)
	refCompositeShift(c, mix, region, 0, 0, 1)
}

// premulNoise is a random premultiplied color drawn from what pages
// hold: mostly transparent, opaque or one shared color, some translucent.
func premulNoise(r *rand.Rand, shared Color) Color {
	switch r.IntN(5) {
	case 0:
		return 0
	case 1:
		return shared
	case 2:
		return RGB(uint8(r.UintN(256)), uint8(r.UintN(256)), uint8(r.UintN(256)))
	}
	return RGBA(uint8(r.UintN(256)), uint8(r.UintN(256)), uint8(r.UintN(256)), uint8(r.UintN(256)))
}

// compositeCase is a canvas with a noisy background and two noisy
// layers over it, under a clip, an opacity and a brightness.
type compositeCase struct {
	name         string
	clip         Rect
	alpha        float64
	bright       float64
	region       Rect
	dx, dy       int
	t            float64
	seed         uint64
	from, to, bg []Color
}

const compositeW, compositeH = 37, 23

func compositeCases() []compositeCase {
	var cases []compositeCase
	r := rand.New(rand.NewPCG(7, 11))
	for i := range 48 {
		cc := compositeCase{
			clip:   Rect{X: r.IntN(8), Y: r.IntN(6), W: 20 + r.IntN(20), H: 12 + r.IntN(12)},
			alpha:  []float64{1, 0, 0.5, 0.31, 1}[i%5],
			bright: []float64{0, 1, 1.4, 0.6}[i%4],
			region: Rect{X: r.IntN(10) - 2, Y: r.IntN(8) - 2, W: 10 + r.IntN(30), H: 6 + r.IntN(20)},
			dx:     r.IntN(21) - 10,
			dy:     r.IntN(13) - 6,
			t:      []float64{0, 1, 0.5, 0.137, -0.2, 1.3, 0.999}[i%7],
			seed:   uint64(i),
		}
		shared := premulNoise(r, RGB(30, 40, 50))
		for _, p := range []*[]Color{&cc.from, &cc.to, &cc.bg} {
			*p = make([]Color, compositeW*compositeH)
			for j := range *p {
				(*p)[j] = premulNoise(r, shared)
			}
		}
		cc.name = fmt.Sprintf("case %d %+v alpha %v bright %v d(%d,%d) t %v", i, cc.region, cc.alpha, cc.bright, cc.dx, cc.dy, cc.t)
		cases = append(cases, cc)
	}
	return cases
}

// canvases builds the case's canvas and layers afresh.
func (cc *compositeCase) canvases() (*Canvas, *Layer, *Layer) {
	c := New(make([]byte, Stride(compositeW)*compositeH), Stride(compositeW), compositeW, compositeH)
	whole := c.Rect()
	from, to := c.Layer(nil, whole), c.Layer(nil, whole)
	for y := range compositeH {
		for x := range compositeW {
			i := y*compositeW + x
			c.set(x, y, cc.bg[i])
			from.cv.set(x, y, cc.from[i])
			to.cv.set(x, y, cc.to[i])
		}
	}
	c.touched = 0
	c.clip = cc.clip.Intersect(whole)
	c.bright = cc.bright
	c.PushAlpha(cc.alpha)
	return c, from, to
}

func assertSamePixels(t *testing.T, name string, got, want *Canvas) {
	t.Helper()
	if !bytes.Equal(got.data, want.data) {
		for y := range got.h {
			for x := range got.w {
				if g, w := got.get(x, y), want.get(x, y); g != w {
					t.Fatalf("%s: (%d,%d) = %#08x, want %#08x", name, x, y, g, w)
				}
			}
		}
	}
	if got.touched != want.touched {
		t.Fatalf("%s: touched %d pixels, want %d", name, got.touched, want.touched)
	}
}

func TestRowPassesMatchThePerPixelPasses(t *testing.T) {
	for _, cc := range compositeCases() {
		t.Run("composite translated", func(t *testing.T) {
			got, gl, _ := cc.canvases()
			want, wl, _ := cc.canvases()
			got.Composite(gl, cc.region, Translate(float64(cc.dx), float64(cc.dy)), 0.8)
			refCompositeShift(want, wl, cc.region, cc.dx, cc.dy, 0.8)
			assertSamePixels(t, cc.name, got, want)
		})
		t.Run("cross-fade", func(t *testing.T) {
			_, got, gto := cc.canvases()
			_, want, wto := cc.canvases()
			got.CrossFade(gto, cc.region, cc.t)
			refCrossFade(want, wto, cc.region, cc.t)
			assertSamePixels(t, cc.name, got.cv, want.cv)
		})
		t.Run("draw layer", func(t *testing.T) {
			for _, mode := range []BlendMode{BlendNormal, BlendMultiply} {
				got, gl, _ := cc.canvases()
				want, wl, _ := cc.canvases()
				got.DrawLayer(gl, cc.region, mode)
				refDrawLayer(want, wl, cc.region, mode)
				assertSamePixels(t, fmt.Sprintf("%s mode %v", cc.name, mode), got, want)
			}
		})
		t.Run("composite cross-fade", func(t *testing.T) {
			got, gfrom, gto := cc.canvases()
			want, wfrom, wto := cc.canvases()
			got.CompositeCrossFade(gfrom, gto, cc.region, cc.t)
			refCompositeCrossFade(want, wfrom, wto, cc.region, cc.t)
			assertSamePixels(t, cc.name, got, want)
		})
	}
}

func TestCompositeCrossFadeRecordsOneOpThatPlaysAsTheRasterOne(t *testing.T) {
	rec := NewRecorder(compositeW, compositeH, FractionalScale(120))
	whole := rec.Rect()
	from, to := rec.Layer(nil, whole), rec.Layer(nil, whole)
	from.Canvas().FillRect(Rect{W: 20, H: 10}, RGB(200, 10, 10))
	to.Canvas().FillRect(Rect{X: 10, Y: 5, W: 20, H: 10}, RGBA(10, 10, 200, 128))
	rec.CompositeCrossFade(from, to, whole, 0.4)
	l := rec.Recording()
	defer l.End()
	var kinds []opKind
	for _, o := range l.ops {
		kinds = append(kinds, o.kind)
	}
	if n := len(kinds); n == 0 || kinds[n-1] != opCrossFadeOver || slices.Contains(kinds, opScratch) {
		t.Fatalf("recorded %v, want it to end in one cross-fade over and hold no scratch layer", kinds)
	}
	got := New(make([]byte, Stride(compositeW)*compositeH), Stride(compositeW), compositeW, compositeH)
	l.Raster(got)
	ref := New(make([]byte, Stride(compositeW)*compositeH), Stride(compositeW), compositeW, compositeH)
	rf, rt := ref.Layer(nil, whole), ref.Layer(nil, whole)
	rf.Canvas().FillRect(Rect{W: 20, H: 10}, RGB(200, 10, 10))
	rt.Canvas().FillRect(Rect{X: 10, Y: 5, W: 20, H: 10}, RGBA(10, 10, 200, 128))
	ref.CompositeCrossFade(rf, rt, whole, 0.4)
	if !bytes.Equal(got.data, ref.data) {
		t.Error("the recorded cross-fade played back differs from the raster one")
	}
}

func TestCompositeCrossFadeRefusesALayerOfAnotherSize(t *testing.T) {
	c := New(make([]byte, Stride(8)*8), Stride(8), 8, 8)
	small := New(make([]byte, Stride(4)*4), Stride(4), 4, 4)
	defer func() {
		if recover() == nil {
			t.Error("a 4x4 layer cross-faded onto an 8x8 canvas did not panic")
		}
	}()
	c.CompositeCrossFade(LayerOf(small), c.Layer(nil, c.Rect()), c.Rect(), 0.5)
}

// BenchmarkCompositeCrossFade fades two 2880x1800 pages that share
// their background, as a Stack's pages do, over an opaque canvas.
func BenchmarkCompositeCrossFade(b *testing.B) {
	const w, h = 2880, 1800
	c := New(make([]byte, Stride(w)*h), Stride(w), w, h)
	c.ClearDevice(c.Rect(), RGB(250, 250, 250))
	from, to := c.Layer(nil, c.Rect()), c.Layer(nil, c.Rect())
	for _, l := range []*Layer{from, to} {
		l.Canvas().ClearDevice(l.Canvas().Rect(), RGB(240, 240, 240))
	}
	for y := 0; y < h; y += 60 {
		from.Canvas().ClearDevice(Rect{X: 300, Y: y, W: 1800, H: 40}, RGB(255, 255, 255))
		to.Canvas().ClearDevice(Rect{X: 300, Y: y + 20, W: 1800, H: 30}, RGBA(20, 20, 20, 200))
	}
	b.ResetTimer()
	for b.Loop() {
		c.CompositeCrossFade(from, to, c.Rect(), 0.4)
	}
}

func TestTheRowPassesAllocateNothing(t *testing.T) {
	cc := compositeCases()[3]
	c, from, to := cc.canvases()
	got := testbuild.AllocsPerRun(20, func() {
		c.CompositeCrossFade(from, to, cc.region, cc.t)
		c.Composite(from, cc.region, Translate(3, -2), 0.7)
		c.DrawLayer(to, cc.region, BlendNormal)
		from.CrossFade(to, cc.region, cc.t)
	})
	if got != 0 {
		t.Errorf("the row passes allocate %v times a run, want none", got)
	}
}

func TestClearInReportsATransparentRect(t *testing.T) {
	c := New(make([]byte, Stride(9)*5), Stride(9), 9, 5)
	for _, r := range []Rect{c.Rect(), {X: 1, Y: 1, W: 3, H: 2}, {X: 8, W: 1, H: 5}, {X: -4, Y: -4, W: 30, H: 30}} {
		if !c.ClearIn(r) {
			t.Errorf("a transparent canvas is not clear in %+v", r)
		}
	}
	c.set(8, 4, RGBA(0, 0, 0, 1))
	if c.ClearIn(c.Rect()) || c.ClearIn(Rect{X: 8, Y: 4, W: 1, H: 1}) {
		t.Error("a canvas with one faint pixel reads clear over it")
	}
	if !c.ClearIn(Rect{W: 8, H: 5}) {
		t.Error("the rect beside the one pixel does not read clear")
	}
	if NewRecorder(9, 5, DeviceScale{Num: 1, Denom: 1}).ClearIn(Rect{W: 9, H: 5}) {
		t.Error("a recording, which holds no pixels yet, reads clear")
	}
}

func TestEveryFilterLeavesATransparentLayerTransparent(t *testing.T) {
	c := New(make([]byte, Stride(40)*30), Stride(40), 40, 30)
	shape := FilterShape{Box: Rect{X: 5, Y: 5, W: 30, H: 20}, Radii: UniformCorners(6)}
	for kind := FilterBlur; kind <= FilterRefract; kind++ {
		l := c.Layer(nil, c.Rect())
		var f Filters
		f.Append(FilterOp{Kind: kind, Amount: 0.7, Bezel: 4, Shadow: DropShadow{DX: 3, DY: 3, Blur: 4, Color: RGB(255, 0, 0)}})
		ApplyFilters(l, c.Rect(), &f, shape)
		if !l.Canvas().ClearIn(c.Rect()) {
			t.Errorf("filter %d paints over a transparent layer", kind)
		}
		l.Free()
	}
}

// refBilinear is the closure-fed bilinear the texel reads replaced.
func refBilinear(src Rect, x, y float32, at func(px, py int) Color) Color {
	x0, y0 := float32(math.Floor(float64(x))), float32(math.Floor(float64(y)))
	fx, fy := x-x0, y-y0
	ix, iy := int(x0), int(y0)
	if ix < src.X-1 || iy < src.Y-1 || ix >= src.X+src.W || iy >= src.Y+src.H {
		return 0
	}
	tap := func(px, py int) [4]float32 {
		if px < src.X || py < src.Y || px >= src.X+src.W || py >= src.Y+src.H {
			return [4]float32{}
		}
		col := at(px, py)
		return [4]float32{float32(col.A()), float32(col.R()), float32(col.G()), float32(col.B())}
	}
	p00, p10, p01, p11 := tap(ix, iy), tap(ix+1, iy), tap(ix, iy+1), tap(ix+1, iy+1)
	gx, gy := 1-fx, 1-fy
	var ch [4]uint32
	for i := range ch {
		top := float32(p00[i]*gx) + float32(p10[i]*fx)
		bottom := float32(p01[i]*gx) + float32(p11[i]*fx)
		v := float32(top*gy) + float32(bottom*fy)
		ch[i] = uint32(min(255, max(0, math.Floor(float64(v+0.5)))))
	}
	return Color(ch[0]<<24 | ch[1]<<16 | ch[2]<<8 | ch[3])
}

// refAxisBilinear is blendAxis's sample of one pixel, taken alone: the
// four texels around (x, y), read through at, blended in fixed point at
// the weights of x's and y's fractions.
func refAxisBilinear(src Rect, x, y float32, at func(px, py int) Color) Color {
	x0, y0 := float32(math.Floor(float64(x))), float32(math.Floor(float64(y)))
	ix, iy := int(x0), int(y0)
	tap := func(px, py int) Color {
		if px < src.X || py < src.Y || px >= src.X+src.W || py >= src.Y+src.H {
			return 0
		}
		return at(px, py)
	}
	wx, wy := weight(x-x0, rowBits), weight(y-y0, colBits)
	return gather(lerpTexels(tap(ix, iy), tap(ix+1, iy), wx).lerp(lerpTexels(tap(ix, iy+1), tap(ix+1, iy+1), wx), wy))
}

// sampler is a closure-fed sample of the texels around (x, y).
type sampler func(src Rect, x, y float32, at func(px, py int) Color) Color

// refSample is the sample a mapped composite through mp takes: the
// fixed-point one through a map that scales and moves, the float32 one
// through any other.
func refSample(mp *Mapped) sampler {
	if mp.axisAligned() {
		return refAxisBilinear
	}
	return refBilinear
}

// floatSample is the float32 sample, through every map.
func floatSample(*Mapped) sampler { return refBilinear }

// refCompositeMapped is Composite through the closure-fed sample pick
// gives for the map, pixel by pixel.
func refCompositeMapped(c *Canvas, l *Layer, src Rect, m Affine, alpha float64, pick func(*Mapped) sampler) {
	src = src.Intersect(l.cv.Rect())
	prev := c.PushAlpha(alpha)
	defer c.PopAlpha(prev)
	if c.alphaScale == 0 {
		return
	}
	dst := m.MapBounds(src).Intersect(c.clip).Intersect(c.Rect())
	mp, ok := MappedOf(Affine3(m))
	if !ok {
		return
	}
	sample := pick(&mp)
	for y := dst.Y; y < dst.Y+dst.H; y++ {
		for x := dst.X; x < dst.X+dst.W; x++ {
			sx, sy, ok := mp.At(x, y)
			if !ok {
				continue
			}
			if col := sample(src, sx-0.5, sy-0.5, l.cv.get); col != 0 {
				c.blend(x, y, col)
			}
		}
	}
}

func TestAWarpedCompositeMatchesTheClosureFedOne(t *testing.T) {
	maps := []Affine{
		Scale(0.93, 0.93).About(18, 11),
		Rotate(17).About(15, 10),
		Translate(3.25, -1.5),
		Scale(1.7, 0.6),
	}
	for _, cc := range compositeCases() {
		for i, m := range maps {
			got, gl, _ := cc.canvases()
			want, wl, _ := cc.canvases()
			got.Composite(gl, cc.region, m, 0.8)
			refCompositeMapped(want, wl, cc.region, m, 0.8, refSample)
			assertSamePixels(t, fmt.Sprintf("%s map %d", cc.name, i), got, want)
		}
	}
}

// BenchmarkCompositeScaled composites a 1000x700 card scaled about its
// center, as a dropdown's exit does, over an opaque canvas.
func BenchmarkCompositeScaled(b *testing.B) {
	const w, h = 1200, 900
	c := New(make([]byte, Stride(w)*h), Stride(w), w, h)
	c.ClearDevice(c.Rect(), RGB(250, 250, 250))
	l := c.Layer(nil, c.Rect())
	card := Rect{X: 100, Y: 100, W: 1000, H: 700}
	l.Canvas().RoundedRect(card, 24, RGBA(30, 30, 40, 240))
	m := Scale(0.95, 0.95).About(600, 450)
	b.ResetTimer()
	for b.Loop() {
		c.Composite(l, card, m, 0.7)
	}
}

// BenchmarkCompositeShifted is BenchmarkCompositeScaled's card moved by
// whole pixels, as a dropdown's entry fades it in: the plain blend the
// scaled composite is held against.
func BenchmarkCompositeShifted(b *testing.B) {
	const w, h = 1200, 900
	c := New(make([]byte, Stride(w)*h), Stride(w), w, h)
	c.ClearDevice(c.Rect(), RGB(250, 250, 250))
	l := c.Layer(nil, c.Rect())
	card := Rect{X: 100, Y: 100, W: 1000, H: 700}
	l.Canvas().RoundedRect(card, 24, RGBA(30, 30, 40, 240))
	m := Translate(0, -8)
	b.ResetTimer()
	for b.Loop() {
		c.Composite(l, card, m, 0.7)
	}
}

// A recording knows a region is clear from what it recorded: after a
// transparent clear, or on a layer it readied, until something drawn
// reaches it; never on a target it did not clear, nor after a clear to
// a color. Whatever it calls clear, the raster painting the same calls
// holds clear.
func TestARecordingsClearInFollowsWhatItRecorded(t *testing.T) {
	steps := []struct {
		name string
		do   func(cv *Canvas)
		in   Rect
		want bool
	}{
		{"a target it did not clear", func(*Canvas) {}, Rect{X: 2, Y: 2, W: 8, H: 8}, false},
		{"after a transparent clear", func(cv *Canvas) { cv.ClearDevice(cv.Rect(), 0) }, Rect{X: 2, Y: 2, W: 8, H: 8}, true},
		{"beside a fill", func(cv *Canvas) { cv.FillRect(Rect{X: 20, Y: 20, W: 6, H: 6}, RGB(200, 0, 0)) }, Rect{X: 2, Y: 2, W: 8, H: 8}, true},
		{"under the fill", func(*Canvas) {}, Rect{X: 18, Y: 18, W: 4, H: 4}, false},
		{"after a clear to a color", func(cv *Canvas) { cv.ClearDevice(Rect{W: 12, H: 12}, RGB(9, 9, 9)) }, Rect{X: 2, Y: 2, W: 8, H: 8}, false},
	}
	rec := NewRecorder(compositeW, compositeH, FractionalScale(120))
	raster := New(make([]byte, Stride(compositeW)*compositeH), Stride(compositeW), compositeW, compositeH)
	raster.ClearDevice(raster.Rect(), RGB(1, 2, 3))
	for _, s := range steps {
		s.do(rec)
		s.do(raster)
		got := rec.ClearIn(s.in)
		if got != s.want {
			t.Errorf("%s: a recording reports clear %v, want %v", s.name, got, s.want)
		}
		if got && !raster.ClearIn(s.in) {
			t.Errorf("%s: a recording reports clear what the raster holds painted", s.name)
		}
	}
	l := rec.Layer(nil, Rect{X: 4, Y: 4, W: 30, H: 20})
	lc := l.Canvas()
	if !lc.ClearIn(Rect{X: 6, Y: 6, W: 10, H: 10}) {
		t.Error("a layer just readied reports its region not clear")
	}
	lc.RoundedRect(Rect{X: 8, Y: 8, W: 6, H: 6}, 2, RGB(0, 90, 0))
	if lc.ClearIn(Rect{X: 6, Y: 6, W: 10, H: 10}) {
		t.Error("a layer reports clear under what was drawn on it")
	}
	if !lc.ClearIn(Rect{X: 20, Y: 6, W: 10, H: 10}) {
		t.Error("a layer reports drawn a region nothing reached")
	}
	rec.Recording().End()
}
