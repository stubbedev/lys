package render

import (
	"fmt"
	"math"
	"runtime"

	memory "github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// Affine is a 2-D affine map in device pixels: (x, y) goes to
// (A·x + C·y + E, B·x + D·y + F). The zero value maps everything to the
// origin; Identity leaves points where they are.
type Affine struct{ A, B, C, D, E, F float64 }

// Identity is the affine map that moves nothing.
var Identity = Affine{A: 1, D: 1}

// Translate is the map moving by (dx, dy).
func Translate(dx, dy float64) Affine { return Affine{A: 1, D: 1, E: dx, F: dy} }

// Scale is the map scaling about the origin.
func Scale(sx, sy float64) Affine { return Affine{A: sx, D: sy} }

// Rotate is the map rotating about the origin by deg degrees, clockwise
// on screen (y grows downward), as a GSK snapshot rotation does.
func Rotate(deg float64) Affine {
	s, c := gomath.Sincos(deg * math.Pi / 180)
	return Affine{A: c, B: s, C: -s, D: c}
}

// Mul is m∘n: the map applying n first, then m. A chain of snapshot
// operations t1, t2, t3 on a point is t1.Mul(t2).Mul(t3).
func (m Affine) Mul(n Affine) Affine {
	return Affine{
		A: float64(m.A*n.A) + float64(m.C*n.B),
		B: float64(m.B*n.A) + float64(m.D*n.B),
		C: float64(m.A*n.C) + float64(m.C*n.D),
		D: float64(m.B*n.C) + float64(m.D*n.D),
		E: float64(m.A*n.E) + float64(m.C*n.F) + m.E,
		F: float64(m.B*n.E) + float64(m.D*n.F) + m.F,
	}
}

// About is m applied about the pivot (px, py) instead of the origin.
func (m Affine) About(px, py float64) Affine {
	return Translate(px, py).Mul(m).Mul(Translate(-px, -py))
}

// Apply maps the point (x, y).
func (m Affine) Apply(x, y float64) (float64, float64) {
	return float64(m.A*x) + float64(m.C*y) + m.E, float64(m.B*x) + float64(m.D*y) + m.F
}

// Invert returns the inverse map; false when m collapses an axis.
func (m Affine) Invert() (Affine, bool) {
	det := float64(m.A*m.D) - float64(m.B*m.C)
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return Affine{}, false
	}
	return Affine{
		A: m.D / det,
		B: -m.B / det,
		C: -m.C / det,
		D: m.A / det,
		E: (float64(m.C*m.F) - float64(m.D*m.E)) / det,
		F: (float64(m.B*m.E) - float64(m.A*m.F)) / det,
	}, true
}

// MapBounds is the smallest pixel rect covering r's image under m.
func (m Affine) MapBounds(r Rect) Rect { return mapBounds(m, r) }

// pointMap is a map of the plane a rect's bounds are taken under.
type pointMap interface {
	Apply(x, y float64) (float64, float64)
}

// mapBounds is the smallest pixel rect covering r's image under m.
func mapBounds[M pointMap](m M, r Rect) Rect {
	if r.Empty() {
		return Rect{}
	}
	x0, y0 := math.Inf(1), math.Inf(1)
	x1, y1 := math.Inf(-1), math.Inf(-1)
	for _, p := range [4][2]float64{
		{float64(r.X), float64(r.Y)},
		{float64(r.X + r.W), float64(r.Y)},
		{float64(r.X), float64(r.Y + r.H)},
		{float64(r.X + r.W), float64(r.Y + r.H)},
	} {
		x, y := m.Apply(p[0], p[1])
		x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
	}
	if math.IsNaN(x0) || math.IsNaN(y0) || math.IsNaN(x1) || math.IsNaN(y1) {
		return Rect{}
	}
	l, t := int(math.Floor(x0)), int(math.Floor(y0))
	return Rect{X: l, Y: t, W: int(math.Ceil(x1)) - l, H: int(math.Ceil(y1)) - t}
}

// isTranslate reports a whole-pixel translation, which composites as a
// straight copy.
func (m Affine) isTranslate() (dx, dy int, ok bool) {
	if m.A != 1 || m.B != 0 || m.C != 0 || m.D != 1 || m.E != math.Trunc(m.E) || m.F != math.Trunc(m.F) {
		return 0, 0, false
	}
	return int(m.E), int(m.F), true
}

// Layer is an offscreen buffer shaped like a canvas: the same device
// size and scale, so a widget subtree paints into it exactly as it
// would onto the canvas, to be drawn back transformed by Composite.
type Layer struct {
	buf []byte
	// mem holds buf off the Go heap for a layer that allocated it;
	// zero for one over a canvas's own pixels (LayerOf) or a recording.
	mem layerMem
	cv  *Canvas
	// blurA and blurB are the blur passes' ping-pong buffers, blurS
	// the downsampled copy a heavy blur runs on, and blurAcc the
	// vertical pass's per-column sums, all kept with the layer so a
	// backdrop blurred every frame allocates once.
	blurA, blurB, blurS, blurRow []Color
	blurAcc                      []uint32
	blurCols                     []upCol
	// scratch marks a pooled layer (ScratchLayer), which Release
	// returns.
	scratch bool
	// backing is what a player keeps for a recorded layer (SetBacking).
	backing Backing
	// need is what the rest of a recorded scratch layer's life reads of
	// it, while needing, as List.cull walks the List backwards.
	need    Rect
	needing bool
	ready   layerGeom
}

type layerGeom struct{ w, h, num, denom int }

// Backing is what a player keeps for a recorded layer: a raster layer
// for Paint, a GPU image for a GPU player.
type Backing interface {
	// Holds reports whether it still holds the layer's pixels at a
	// canvas size of w by h, over region.
	Holds(w, h int, region Rect) bool
	// Free hands what it holds back now.
	Free()
}

// rasterBacking is the raster layer Paint keeps for a recorded layer.
type rasterBacking struct{ *Layer }

func (b rasterBacking) Holds(w, h int, region Rect) bool {
	return b.buf != nil && b.cv.w == w && b.cv.h == h && covers(b.cv.area, region.Intersect(Rect{W: w, H: h}))
}

// Layer returns a layer of c's size and scale whose region (device
// pixels) is transparent, the layer's clip and all it holds: drawing
// lands only there, its pixels the region's alone, so a layer costs what
// it covers, not the whole canvas. old's buffer is reused whenever it is
// big enough, so a layer kept across frames allocates once, and again
// only when it grows.
func (c *Canvas) Layer(old *Layer, region Rect) *Layer {
	if c.rec != nil {
		return c.recordLayer(old, region)
	}
	region = region.Intersect(c.Rect())
	stride := Stride(region.W)
	n := max(stride*region.H, 4)
	l := old
	if l == nil || l.mem.s.Len() < n {
		if l != nil {
			l.Free()
		}
		l = newLayer(n)
	}
	l.buf = l.mem.s.Elems()[:n]
	if l.cv == nil {
		l.cv = NewScaled(l.buf, stride, c.w, c.h, c.num, c.denom)
	}
	l.cv.data, l.cv.stride = l.buf, stride
	l.cv.resetFrame(c.w, c.h, c.num, c.denom)
	l.cv.area = region
	l.cv.clip = region
	l.cv.ClearDevice(region, 0)
	return l
}

// ReuseLayer readies l to be composited again as it was last painted,
// without clearing or repainting it, and reports whether it could: a
// false return leaves l to Layer and a repaint. On a raster canvas l
// must be live, not a scratch layer, of c's size and scale, and hold
// region. On a recording canvas the player that last readied l must
// still hold its backing at c's size and scale, over region; no call is
// recorded, so the List composites l from that backing, and it is that
// player that is to play the List.
func (c *Canvas) ReuseLayer(l *Layer, region Rect) bool {
	if l == nil || l.cv == nil || l.scratch {
		return false
	}
	if c.rec != nil {
		if l.cv.rec == nil || !l.holds(c.geom(), region) {
			return false
		}
		l.cv.rec = c.rec
		l.cv.resetFrame(c.w, c.h, c.num, c.denom)
		l.cv.clip = l.cv.Rect().Intersect(region)
		return true
	}
	if l.buf == nil || l.cv.rec != nil || l.cv.geom() != c.geom() || !covers(l.cv.area, region.Intersect(c.Rect())) {
		return false
	}
	l.cv.alpha, l.cv.bright = 1, 0
	l.cv.rescaleAlpha()
	l.cv.clip = l.cv.Rect().Intersect(region)
	return true
}

// covers reports whether r holds all of o.
func covers(r, o Rect) bool { return o.Empty() || r.Intersect(o) == o }

func (c *Canvas) geom() layerGeom { return layerGeom{c.w, c.h, c.num, c.denom} }

func (l *Layer) holds(g layerGeom, region Rect) bool {
	return l.ready == g && l.backing != nil && l.backing.Holds(g.w, g.h, region)
}

// layerPixels holds the CPU layers' buffers off the Go heap: a layer is
// as big as what it covers, up to 33 MB for a whole 1080p 2x canvas, and
// its pages go back to the system when it is freed, rather than raising
// the GC's heap goal while it lives and lingering until a collection
// after.
var layerPixels memory.Shared

// layerMem is a layer buffer's memory and the cleanup that frees it
// should the layer be dropped without Free.
type layerMem struct {
	s       memory.Slice[byte]
	cleanup runtime.Cleanup
}

// newLayer is a layer over n fresh, zeroed bytes off the Go heap. Like
// make, it panics when the system has no memory left.
func newLayer(n int) *Layer {
	s, err := memory.MakeSlice[byte](&layerPixels, n)
	if err != nil {
		panic(fmt.Sprintf("render: a layer of %d bytes: %v", n, err))
	}
	l := &Layer{buf: s.Elems()}
	l.mem = layerMem{s: s, cleanup: runtime.AddCleanup(l, freeLayerPixels, s)}
	return l
}

// freeLayerPixels hands a layer buffer's pages back.
func freeLayerPixels(s memory.Slice[byte]) {
	if err := memory.FreeSlice(&layerPixels, s); err != nil {
		panic(fmt.Sprintf("render: free a layer: %v", err))
	}
}

// Free hands l's buffer back now, for a layer its owner is done with
// (a transition that landed): l must not be used after. Off the Go heap
// a dropped layer's buffer otherwise waits for a collection, which its
// own size no longer brings on. A layer over a canvas's pixels has none
// to free; a recorded layer frees its backing with it, a raster layer or
// what a player keeps that can be freed.
func (l *Layer) Free() {
	if l.backing != nil {
		l.backing.Free()
	}
	l.backing, l.ready = nil, layerGeom{}
	if l.mem.s.Len() == 0 {
		return
	}
	l.mem.cleanup.Stop()
	freeLayerPixels(l.mem.s)
	l.mem, l.buf = layerMem{}, nil
}

// LayerOf is a layer whose pixels are c's own, for the layer
// operations (ApplyFilters, masks, CrossFade, DrawLayer) on pixels a
// player holds in a canvas of its own.
func LayerOf(c *Canvas) *Layer {
	if c.rec != nil {
		panic("render: LayerOf a recording canvas")
	}
	return &Layer{buf: c.data, cv: c}
}

// Canvas is the layer's canvas to paint into.
func (l *Layer) Canvas() *Canvas { return l.cv }

// Composite draws the src device rect of l onto c through m (layer
// device pixels to canvas device pixels), bilinearly filtered, blended
// through c's opacity times alpha and clipped to c's clip. Pixels of l
// outside src count as transparent, so the drawn edge antialiases. A
// whole-pixel translation copies without filtering, and a map that
// scales and moves without turning filters in fixed point, each sample
// within 1 per channel of the float32 one a turned map takes.
func (c *Canvas) Composite(l *Layer, src Rect, m Affine, alpha float64) {
	if l == nil || src.Empty() {
		return
	}
	if c.rec != nil {
		c.record(opArgs{kind: opComposite, layer: l, r: src, aff: m, f: [6]float64{alpha}})
		return
	}
	if c.round.Active() {
		c.rounded(func() { c.Composite(l, src, m, alpha) })
		return
	}
	src = src.Intersect(l.cv.Rect())
	prev := c.PushAlpha(alpha)
	defer c.PopAlpha(prev)
	if c.alphaScale == 0 {
		return
	}
	dst := m.MapBounds(src).Intersect(c.clip).Intersect(c.Rect())
	if dst.Empty() {
		return
	}
	if dx, dy, ok := m.isTranslate(); ok {
		c.overShiftedBright(l.cv, dst.Intersect(Rect{X: src.X + dx, Y: src.Y + dy, W: src.W, H: src.H}), dx, dy)
		return
	}
	mp, ok := MappedOf(Affine3(m))
	if !ok {
		return
	}
	c.blendMapped(dst, src, &mp, texels{cv: l.cv})
}

// CrossFade blends other into l over region: each pixel becomes
// l·(1−t) + other·t, premultiplied channels alike - GSK's cross-fade,
// exact where drawing one over the other at partial opacity is not.
func (l *Layer) CrossFade(other *Layer, region Rect, t float64) {
	if l.cv.rec != nil {
		l.cv.record(opArgs{kind: opCrossFade, layer: l, other: other, r: region, f: [6]float64{t}})
		return
	}
	region = region.Intersect(l.cv.Rect()).Intersect(other.cv.Rect())
	w := crossFadeWeight(t)
	for y := region.Y; y < region.Y+region.H; y++ {
		l.cv.touched += crossFadeRow(l.cv.row(region.X, y, region.W), other.cv.row(region.X, y, region.W), w)
	}
}

// overShiftedBright is overShifted through c's brightness as well.
func (c *Canvas) overShiftedBright(src *Canvas, r Rect, dx, dy int) {
	if c.neutralBright() {
		c.overShifted(src, r, dx, dy)
		return
	}
	if r.Empty() || c.alphaScale == 0 {
		return
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if col := src.get(x-dx, y-dy); col != 0 {
				c.blend(x, y, col)
			}
		}
	}
}

// overShifted blends the pixels of src over c's device rect r, each
// from src's pixel (dx, dy) back, through c's opacity. Callers keep r
// inside c, its clip and src's shifted bounds.
func (c *Canvas) overShifted(src *Canvas, r Rect, dx, dy int) {
	if r.Empty() || c.alphaScale == 0 {
		return
	}
	for y := r.Y; y < r.Y+r.H; y++ {
		c.touched += overRow(c.row(r.X, y, r.W), src.row(r.X-dx, y-dy, r.W), c.alphaScale)
	}
}
