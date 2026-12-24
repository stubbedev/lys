// The CSS box primitives: per-corner rounded fills, rounded border
// rings with per-side widths and colors, angled multi-stop linear
// gradients, and box shadows with offset, spread, blur, and inset —
// everything a CSS box paints behind its content. Every primitive is a
// per-pixel signed-distance coverage pass at the device scale and
// blends through the single blend site, so PushAlpha and
// PushBrightness apply by construction.
package render

import (
	"math"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/lru"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// Corners is a per-corner radius set in logical pixels, clockwise from
// the top-left.
type Corners struct {
	TopLeft, TopRight, BottomRight, BottomLeft int
}

// UniformCorners returns r on every corner.
func UniformCorners(r int) Corners { return Corners{r, r, r, r} }

// Insets is a per-side length set in logical pixels, in CSS order.
type Insets struct {
	Top, Right, Bottom, Left int
}

// UniformInsets returns v on every side.
func UniformInsets(v int) Insets { return Insets{v, v, v, v} }

// Zero reports whether every side is zero.
func (i Insets) Zero() bool { return i == Insets{} }

// Max is the widest of the four sides.
func (i Insets) Max() int { return max(i.Top, i.Right, i.Bottom, i.Left) }

// Union is the larger of i and o on each side.
func (i Insets) Union(o Insets) Insets {
	return Insets{Top: max(i.Top, o.Top), Right: max(i.Right, o.Right), Bottom: max(i.Bottom, o.Bottom), Left: max(i.Left, o.Left)}
}

// Shrink pulls r in by the insets, clamping at an empty rect.
func (i Insets) Shrink(r Rect) Rect {
	return Rect{
		X: r.X + i.Left,
		Y: r.Y + i.Top,
		W: max(0, r.W-i.Left-i.Right),
		H: max(0, r.H-i.Top-i.Bottom),
	}
}

// Grow pushes r out by the insets.
func (i Insets) Grow(r Rect) Rect {
	return Rect{X: r.X - i.Left, Y: r.Y - i.Top, W: r.W + i.Left + i.Right, H: r.H + i.Top + i.Bottom}
}

// GradientStop is one color stop of a gradient: Pos is the fraction
// of the gradient line (or ray, or turn), 0 at its start and 1 at its
// end.
type GradientStop struct {
	Pos   float64
	Color Color
}

// BoxShadow is one CSS box-shadow layer: an offset, a blur radius (the
// Gaussian spans two sigmas of it, CSS's convention, and ends there), a
// spread, and whether it paints inside the box instead of outside.
type BoxShadow struct {
	X, Y, Blur, Spread int
	Color              Color
	Inset              bool
}

// Extent returns how far an outer shadow paints beyond its box, per
// side; an inset shadow never paints outside. Callers owe these pixels
// damage.
func (s BoxShadow) Extent() Insets {
	if s.Color.A() == 0 {
		return Insets{}
	}
	return s.reach()
}

func (s BoxShadow) reach() Insets {
	if s.Inset {
		return Insets{}
	}
	reach := s.Spread + s.Blur
	return Insets{
		Top:    max(0, reach-s.Y),
		Right:  max(0, reach+s.X),
		Bottom: max(0, reach+s.Y),
		Left:   max(0, reach-s.X),
	}
}

// frect is a float32 rect in device pixels.
type frect struct{ x0, y0, x1, y1 float32 }

// fcorners are device-pixel radii, clockwise from top-left.
type fcorners [4]float32

// devBox maps a logical rect and radii to device space, scaling the
// radii down uniformly when adjacent ones overlap (the CSS rule).
func (c *Canvas) devBox(r Rect, radii Corners) (frect, fcorners) {
	d := c.MapRect(r)
	f := c.scale.float32()
	b := frect{float32(d.X), float32(d.Y), float32(d.X + d.W), float32(d.Y + d.H)}
	return b, clampRadii(b, deviceRadii(radii, f))
}

// deviceRadii is radii scaled by f to device pixels, none negative.
func deviceRadii(radii Corners, f float32) fcorners {
	return fcorners{
		max(0, float32(radii.TopLeft)*f),
		max(0, float32(radii.TopRight)*f),
		max(0, float32(radii.BottomRight)*f),
		max(0, float32(radii.BottomLeft)*f),
	}
}

// DeviceBox is the rounded box r with radii as the shape painters
// rasterize it at scale: its device rect as x0, y0,
// x1, y1 and its radii clockwise from top-left, scaled down together
// where adjacent ones overlap.
func DeviceBox(r Rect, radii Corners, scale DeviceScale) (box, rc [4]float32) {
	c := Canvas{scale: scale}
	b, r32 := c.devBox(r, radii)
	return b.array(), r32
}

// clampRadii applies CSS's overlap rule: when two radii on one side sum
// past its length, every radius shrinks by the same factor.
func clampRadii(b frect, rc fcorners) fcorners {
	w, h := b.x1-b.x0, b.y1-b.y0
	scale := float32(1)
	check := func(sum, side float32) {
		if sum > side && sum > 0 {
			scale = min(scale, side/sum)
		}
	}
	check(rc[0]+rc[1], w)
	check(rc[3]+rc[2], w)
	check(rc[0]+rc[3], h)
	check(rc[1]+rc[2], h)
	if scale < 1 {
		for i := range rc {
			rc[i] *= scale
		}
	}
	return rc
}

// BoxDistance is the signed distance from (px, py) to the rounded rect b
// (x0, y0, x1, y1) with per-corner radii rc: negative inside, positive
// outside, in device pixels. It works from the point's distances to its
// nearest edges, exact in half pixels, so a pixel the same distance
// from an edge gets the same value wherever the box sits and however
// long it is. Each step rounds on its own, in the shader's order.
func BoxDistance(px, py float32, b, rc [4]float32) float32 {
	left, top := px < (b[0]+b[2])*0.5, py < (b[1]+b[3])*0.5
	ex, ey := b[2]-px, b[3]-py
	if left {
		ex = px - b[0]
	}
	if top {
		ey = py - b[1]
	}
	var rad float32
	switch {
	case left && top:
		rad = rc[0]
	case top:
		rad = rc[1]
	case !left:
		rad = rc[2]
	default:
		rad = rc[3]
	}
	qx, qy := rad-ex, rad-ey
	return lengthF(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - rad
}

// RoundRectDistance is the signed distance from (px, py) to the box b
// (x0, y0, x1, y1) with every corner rounded by radius, at most half the
// shorter side: [BoxDistance] with four equal radii.
func RoundRectDistance(px, py float32, b [4]float32, radius float32) float32 {
	r := min(radius, float32((b[2]-b[0])*0.5), float32((b[3]-b[1])*0.5))
	return BoxDistance(px, py, b, [4]float32{r, r, r, r})
}

// solidSpan is the part of the device span sp whose pixel centers lie
// so far inside the rounded box b that BoxDistance puts its coverage at
// exactly 1: half a pixel in from each edge of a square box, the
// largest radius and a pixel and a half of a rounded one, which leaves
// any rounding of the distance well clear of the antialiased band.
func solidSpan(b, rc [4]float32, sp Rect) Rect {
	m := 0.5
	if r := max(rc[0], rc[1], rc[2], rc[3]); r > 0 {
		m = float64(r) + 1.5
	}
	x0, y0 := int(math.Ceil(float64(b[0])+m-0.5)), int(math.Ceil(float64(b[1])+m-0.5))
	x1, y1 := int(math.Floor(float64(b[2])-m-0.5))+1, int(math.Floor(float64(b[3])-m-0.5))+1
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return sp.Intersect(Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0})
}

// lengthF is sqrt(x*x + y*y), each product rounded on its own and the
// root correctly rounded.
func lengthF(x, y float32) float32 {
	return float32(math.Sqrt(float64(float32(x*x) + float32(y*y)))) // each conversion rounds its product, so neither fuses into an FMA
}

// sdBox is BoxDistance over an frect and its corners.
func sdBox(px, py float32, b frect, rc fcorners) float32 {
	return BoxDistance(px, py, b.array(), rc)
}

// solidRun returns the pixel-center x range [xa, xb] of row center py
// where the rounded rect covers fully: at least half a pixel inside
// every straight edge and outside the corner squares, where sdBox is at
// most -0.5 and coverage exactly 1. ok is false for a row with no such
// range. The painters fill the run without evaluating the distance
// field, which is what a large rounded surface's interior costs.
func solidRun(b frect, rc fcorners, py float32) (xa, xb float32, ok bool) {
	if py-b.y0 < 0.5 || b.y1-py < 0.5 {
		return 0, 0, false
	}
	xa, xb = b.x0+0.5, b.x1-0.5
	if py < b.y0+rc[0] {
		xa = max(xa, b.x0+rc[0])
	}
	if py < b.y0+rc[1] {
		xb = min(xb, b.x1-rc[1])
	}
	if py > b.y1-rc[2] {
		xb = min(xb, b.x1-rc[2])
	}
	if py > b.y1-rc[3] {
		xa = max(xa, b.x0+rc[3])
	}
	return xa, xb, xa <= xb
}

// EdgeCoverage maps a signed distance to anti-aliased pixel coverage.
func EdgeCoverage(d float32) float32 { return min(1, max(0, 0.5-d)) }

// span returns the device pixel span of b, clipped.
func (c *Canvas) span(b frect) Rect {
	x0, y0 := int(math.Floor(float64(b.x0))), int(math.Floor(float64(b.y0)))
	r := Rect{X: x0, Y: y0, W: int(math.Ceil(float64(b.x1))) - x0, H: int(math.Ceil(float64(b.y1))) - y0}
	return c.clip.Intersect(r)
}

// blendCovF blends col at coverage cov in [0, 1], the coverage
// quantized as floor(cov*255 + 0.5), as the shader does.
func blendCovF(c *Canvas, x, y int, col Color, cov float32) {
	if cov <= 0 {
		return
	}
	if cov >= 1 {
		c.blend(x, y, col)
		return
	}
	c.blend(x, y, col.Scale(CoverageByte(cov)))
}

// CoverageByte quantizes coverage, clamped to [0, 1], to 0..255,
// rounding half up.
func CoverageByte(cov float32) uint8 {
	cov = min(max(cov, 0), 1)
	return uint8(math.Floor(float64(float32(cov*255) + 0.5))) // the conversion rounds the product, so it cannot fuse into an FMA
}

// RoundedRectCorners blends col over r with each corner rounded by its
// own radius, anti-aliased. Radii that overlap scale down together, per
// CSS.
func (c *Canvas) RoundedRectCorners(r Rect, radii Corners, col Color) {
	if c.rec != nil {
		c.record(opArgs{kind: opRRect, r: r, radii: radii, col: col})
		return
	}
	if c.round.Active() {
		c.rounded(func() { c.RoundedRectCorners(r, radii, col) })
		return
	}
	if col == 0 {
		return
	}
	b, rc := c.devBox(r, radii)
	b32 := b.array()
	sp := c.span(b)
	for y := sp.Y; y < sp.Y+sp.H; y++ {
		py := float32(y) + 0.5
		c.coverageRow(y, sp.X, sp.X+sp.W, col, func(x int) float32 { return BoxDistance(float32(x)+0.5, py, b32, rc) })
	}
}

func (c *Canvas) coverageRow(y, x0, x1 int, col Color, sd func(x int) float32) {
	for ; x0 < x1; x0++ {
		c.sdEvals++
		d := sd(x0)
		if d <= -0.5 {
			break
		}
		if d >= 2 {
			x0 += int(d - 1)
			continue
		}
		blendCovF(c, x0, y, col, EdgeCoverage(d))
	}
	for ; x1 > x0; x1-- {
		c.sdEvals++
		d := sd(x1 - 1)
		if d <= -0.5 {
			break
		}
		if d >= 2 {
			x1 -= int(d - 1)
			continue
		}
		blendCovF(c, x1-1, y, col, EdgeCoverage(d))
	}
	c.blendRun(x0, x1, y, col)
}

// RoundedBorder strokes the ring between r's rounded outline and its
// inner edge, inset per side by widths: a CSS border. The inner corner
// radii shrink by the adjacent widths.
func (c *Canvas) RoundedBorder(r Rect, radii Corners, widths Insets, col Color) {
	c.RoundedBorderSides(r, radii, widths, [4]Color{col, col, col, col})
}

// RoundedBorderSides is RoundedBorder with a color per side (top,
// right, bottom, left). A ring pixel takes the color of the side it is
// relatively closest to, which splits the corners along their
// diagonals the way CSS borders join.
func (c *Canvas) RoundedBorderSides(r Rect, radii Corners, widths Insets, cols [4]Color) {
	if c.rec != nil {
		c.record(opArgs{kind: opBorder, r: r, radii: radii, ins: widths, cols: cols})
		return
	}
	if c.round.Active() {
		c.rounded(func() { c.RoundedBorderSides(r, radii, widths, cols) })
		return
	}
	if widths.Zero() {
		return
	}
	g := c.borderRing(r, radii, widths)
	b, rc, w, in, irc := g.outer, g.radii, g.widths, g.inner, g.iradii
	innerEmpty := in.x1 <= in.x0 || in.y1 <= in.y0
	b32, rc32, in32, irc32, inv := b.array(), rc, in.array(), irc, SideReciprocals(w)
	// ring is a pixel's coverage and side, in float32 as the shader
	// computes them.
	ring := func(x, y int) (float32, int) {
		px, py := float32(x)+0.5, float32(y)+0.5
		cov := EdgeCoverage(BoxDistance(px, py, b32, rc32))
		if cov > 0 && !innerEmpty {
			cov = min(cov, 1-EdgeCoverage(BoxDistance(px, py, in32, irc32)))
		}
		if cov <= 0 {
			return 0, 0
		}
		return cov, borderSide(px, py, b32, inv)
	}
	sp := c.span(b)
	// Across the top and bottom bands, clear of the corners' radii
	// and of the side widths a pixel could be closer to, coverage and
	// side vary only by row: one pixel stands for the run.
	runX0 := min(max(sp.X, int(math.Ceil(float64(b.x0+max(rc[0], rc[3], w[3]))))+1), sp.X+sp.W)
	runX1 := max(min(sp.X+sp.W, int(math.Floor(float64(b.x1-max(rc[1], rc[2], w[1]))))-1), runX0)
	// Down the side columns, rows clear of the corners and of the
	// bands, past every width a pixel there could be closer to, vary
	// only by column: one row's cells stand for them all.
	reachY := max(rc[0], rc[1], rc[2], rc[3], w[0], w[1], w[2], w[3]) + 2
	colY0, colY1 := b.y0+reachY, b.y1-reachY
	var cols1, cols2 []ringCell
	for y := sp.Y; y < sp.Y+sp.H; y++ {
		py := float32(y) + 0.5
		if !innerEmpty && (py < in.y0 || py > in.y1) && runX1 > runX0 {
			for x := sp.X; x < runX0; x++ {
				c.ringPixel(x, y, ring, cols)
			}
			if cov, side := ring(runX0, y); cov > 0 {
				col := cols[side]
				if cov < 1 {
					col = col.Scale(CoverageByte(cov))
				}
				c.blendRun(runX0, runX1, y, col)
			}
			for x := runX1; x < sp.X+sp.W; x++ {
				c.ringPixel(x, y, ring, cols)
			}
			continue
		}
		// The inner shape's solid run is the ring's hole: coverage 0,
		// skipped whole.
		hs, he := sp.X+sp.W, sp.X+sp.W
		if xa, xb, hole := solidRun(in, irc, py); hole && !innerEmpty {
			hs = min(max(sp.X, int(math.Ceil(float64(xa-0.5)))), sp.X+sp.W)
			he = min(max(hs, int(math.Floor(float64(xb-0.5)))+1), sp.X+sp.W)
		}
		if py > colY0 && py < colY1 {
			if cols1 == nil {
				n1, n2 := max(0, hs-sp.X), max(0, sp.X+sp.W-he)
				if cap(c.ringCells) < n1+n2 {
					c.ringCells = make([]ringCell, n1+n2)
				}
				cols1, cols2 = c.ringCells[:n1], c.ringCells[n1:n1+n2]
				ringColumn(cols1, sp.X, y, ring)
				ringColumn(cols2, he, y, ring)
			}
			c.ringColumnRow(sp.X, y, cols1, cols)
			c.ringColumnRow(he, y, cols2, cols)
			continue
		}
		for x := sp.X; x < hs; x++ {
			c.ringPixel(x, y, ring, cols)
		}
		for x := he; x < sp.X+sp.W; x++ {
			c.ringPixel(x, y, ring, cols)
		}
	}
}

// ring is a border's geometry in device pixels: the outer box and
// radii, the side widths (top, right, bottom, left), and the inner box
// and radii, each inner radius shrunk by its corner's wider side.
type ring struct {
	outer, inner  frect
	radii, iradii fcorners
	widths        [4]float32
}

// borderRing is the ring RoundedBorderSides strokes.
func (c *Canvas) borderRing(r Rect, radii Corners, widths Insets) ring {
	b, rc := c.devBox(r, radii)
	f := c.scale.float32()
	w := [4]float32{
		float32(widths.Top) * f, float32(widths.Right) * f,
		float32(widths.Bottom) * f, float32(widths.Left) * f,
	}
	return ring{
		outer: b, radii: rc, widths: w,
		inner: frect{b.x0 + w[3], b.y0 + w[0], b.x1 - w[1], b.y1 - w[2]},
		iradii: fcorners{
			max(0, rc[0]-max(w[3], w[0])),
			max(0, rc[1]-max(w[0], w[1])),
			max(0, rc[2]-max(w[1], w[2])),
			max(0, rc[3]-max(w[2], w[3])),
		},
	}
}

// BorderRing is RoundedBorderSides' ring at scale:
// the outer box (x0, y0, x1, y1) and radii, the inner box and radii,
// and the side widths, top, right, bottom, left.
func BorderRing(r Rect, radii Corners, widths Insets, scale DeviceScale) (outer, oradii, inner, iradii, w [4]float32) {
	c := Canvas{scale: scale}
	g := c.borderRing(r, radii, widths)
	return g.outer.array(), g.radii, g.inner.array(), g.iradii, g.widths
}

// array is b as x0, y0, x1, y1.
func (b frect) array() [4]float32 { return [4]float32{b.x0, b.y0, b.x1, b.y1} }

// ringCell is a ring column's coverage and side.
type ringCell struct {
	cov  float32
	side int
}

// ringColumn fills out with the ring's cells from x0 on, on a row
// between the corners and clear of the top and bottom bands, where
// they hold for every such row.
func ringColumn(out []ringCell, x0, y int, ring func(x, y int) (float32, int)) {
	for i := range out {
		out[i].cov, out[i].side = ring(x0+i, y)
	}
}

// ringColumnRow blends a row of ring cells from x0 on.
func (c *Canvas) ringColumnRow(x0, y int, cells []ringCell, cols [4]Color) {
	for i, cell := range cells {
		if cell.cov > 0 {
			blendCovF(c, x0+i, y, cols[cell.side], cell.cov)
		}
	}
}

// ringPixel blends one border ring pixel by its coverage and side.
func (c *Canvas) ringPixel(x, y int, ring func(x, y int) (float32, int), cols [4]Color) {
	if cov, side := ring(x, y); cov > 0 {
		blendCovF(c, x, y, cols[side], cov)
	}
}

// borderSide picks the side a ring pixel belongs to: the one whose
// width-normalized distance from its edge (the distance times the
// side's reciprocal width, inv) is smallest, skipping zero-width sides,
// whose inv is 0.
func borderSide(px, py float32, b, inv [4]float32) int {
	d := [4]float32{py - b[1], b[2] - px, b[3] - py, px - b[0]}
	best, bestV := 0, float32(math.Inf(1))
	for i := range 4 {
		if inv[i] == 0 {
			continue
		}
		if v := d[i] * inv[i]; v < bestV {
			best, bestV = i, v
		}
	}
	return best
}

// SideReciprocals are a border's reciprocal side widths (top, right,
// bottom, left), 0 for a side of no width: what borderSide, on the CPU
// and in the shader, scales each side's distance by.
func SideReciprocals(w [4]float32) [4]float32 {
	var inv [4]float32
	for i, v := range w {
		if v > 0 {
			inv[i] = Reciprocal(v)
		}
	}
	return inv
}

// boxShadowRaster is BoxShadow's cached raster for the box r, the
// box's device rect, the raster's core size, and the device rect the
// shadow covers once the core is stretched to the box.
// boxShadowSpan is the device rect BoxShadow paints for the box r: its
// mask's span, worked out without building the mask.
func (c *Canvas) boxShadowSpan(r Rect, radii Corners, s BoxShadow) Rect {
	dev := c.MapRect(r)
	kw, kh, rc := shadowCore(dev, radii, s, c.scale)
	g := shadowGeometryOf(kw, kh, rc, s, c.scale)
	return Rect{X: dev.X + g.x0, Y: dev.Y + g.y0, W: g.w + dev.W - kw, H: g.h + dev.H - kh}
}

func (c *Canvas) boxShadowRaster(r Rect, radii Corners, s BoxShadow) (Rect, *ShadowMask, int, int, Rect) {
	dev := c.MapRect(r)
	kw, kh, rc := shadowCore(dev, radii, s, c.scale)
	ras := boxShadows.Fetch(boxShadowKey{
		w: kw, h: kh, rc: rc,
		x: s.X, y: s.Y, blur: s.Blur, spread: s.Spread, inset: s.Inset,
		scale: c.scale,
	}, func() (*ShadowMask, int) { return costed(buildBoxShadow(kw, kh, rc, s, c.scale)) })
	full := Rect{X: dev.X + ras.x0, Y: dev.Y + ras.y0, W: ras.w + dev.W - kw, H: ras.h + dev.H - kh}
	return dev, ras, kw, kh, full
}

// BoxShadow paints one CSS box-shadow layer for the box r with the
// given corner radii. An outer shadow is the box offset and grown by
// the spread, blurred, and clipped to outside the box itself (so a
// translucent box never shows its own shadow through); an inset shadow
// fills the box's inside except the offset, spread-shrunk hole,
// blurred at the hole's edge. The blur is Gaussian with sigma half the
// blur radius, evaluated per pixel from the silhouette's signed
// distance.
func (c *Canvas) BoxShadow(r Rect, radii Corners, s BoxShadow) {
	if c.rec != nil {
		c.record(opArgs{kind: opBoxShadow, r: r, radii: radii, sh: s})
		return
	}
	if c.round.Active() {
		c.rounded(func() { c.BoxShadow(r, radii, s) })
		return
	}
	if s.Color.A() == 0 || c.clip.Empty() {
		return
	}
	dev, ras, kw, kh, full := c.boxShadowRaster(r, radii, s)
	c.blendStretched(dev, ras, kw, kh, full, s.Color)
}

// blendStretched blends col through ras, the mask of a kw x kh core box,
// over the part of full the clip shows, for the device box dev: a longer
// box repeats the core's middle row and column, where every edge is
// straight.
func (c *Canvas) blendStretched(dev Rect, ras *ShadowMask, kw, kh int, full Rect, col Color) {
	midX, midY := kw/2, kh/2
	area := c.clip.Intersect(full)
	if area.Empty() {
		return
	}
	stretch := func(b, full, core, mid int) int {
		switch {
		case b < mid:
			return b
		case b >= mid+full-core:
			return b - (full - core)
		}
		return mid
	}
	// Box-relative columns of the stretched middle, clipped to the area.
	m0 := min(max(dev.X+midX, area.X), area.X+area.W)
	m1 := min(max(dev.X+midX+dev.W-kw, m0), area.X+area.W)
	for y := area.Y; y < area.Y+area.H; y++ {
		sy := stretch(y-dev.Y, dev.H, kh, midY) - ras.y0
		row := ras.cov[sy*ras.w : (sy+1)*ras.w]
		at := func(x int) int { return stretch(x-dev.X, dev.W, kw, midX) - ras.x0 }
		c.blendMask(area.X, y, row[at(area.X):at(area.X)+m0-area.X], col)
		if m1 > m0 {
			if q := row[midX-ras.x0]; q != 0 {
				c.blendRun(m0, m1, y, col.Scale(q))
			}
		}
		if end := area.X + area.W; end > m1 {
			c.blendMask(m1, y, row[at(m1):at(m1)+end-m1], col)
		}
	}
}

// shadowCore is the box a shadow's raster is built for, dev itself,
// or, past the extent its corners reach (radius, offset, spread and
// blur), a core just long enough to hold both corners and one straight
// middle row or column; and the device radii, overlapping ones scaled
// to dev (CSS).
func shadowCore(dev Rect, radii Corners, s BoxShadow, scale DeviceScale) (w, h int, rc fcorners) {
	f := scale.float32()
	rc = clampRadii(frect{0, 0, float32(dev.W), float32(dev.H)}, deviceRadii(radii, f))
	reach := max(rc[0], rc[1], rc[2], rc[3]) + float32(float32(max(abs(s.X), abs(s.Y))+abs(s.Spread))*f) + blurReach(s.Blur, f)
	core := 2*(int(math.Ceil(float64(reach)))+2) + 1
	return min(dev.W, core), min(dev.H, core), rc
}

// boxShadowKey identifies a CSS box-shadow's coverage: everything but
// the color and the box's position, which the field does not depend on
// (device boxes sit on whole pixels).
type boxShadowKey struct {
	w, h               int
	rc                 fcorners
	x, y, blur, spread int
	inset              bool
	scale              DeviceScale
}

// ShadowMask is a box-shadow's coverage field over its core box's
// span, whose top-left sits at (x0, y0) from the box's, immutable once
// made: a GPU renderer keys its atlas by its ID.
type ShadowMask struct {
	covRaster
	x0, y0 int
}

// Origin is the mask's top-left from its core box's.
func (r *ShadowMask) Origin() (x0, y0 int) { return r.x0, r.y0 }

// BoxShadowMask is how BoxShadow paints s for the box r at scale: the
// cached mask of a core box coreW x coreH, the box's device rect, and
// the core's size. A shadow pixel (x, y) takes the
// mask's coverage at (stretch(x-box.X, box.W, coreW), stretch(y-box.Y,
// box.H, coreH)) less Origin, where stretch maps the box's columns onto
// the core's, repeating its middle one across a longer box: b below
// core/2 stays b, b from core/2+full-core on drops full-core, and the
// rest is core/2.
func BoxShadowMask(r Rect, radii Corners, s BoxShadow, scale DeviceScale) (m *ShadowMask, box Rect, coreW, coreH int) {
	c := Canvas{scale: scale}
	box, m, coreW, coreH, _ = c.boxShadowRaster(r, radii, s)
	return m, box, coreW, coreH
}

// BoxShadowHollow is the part of the device plane the shadow BoxShadow
// paints for the box r at scale goes around and leaves untouched: the box
// under an outer shadow, what the blur does not reach under an inset one.
func BoxShadowHollow(r Rect, radii Corners, s BoxShadow, scale DeviceScale) Solid {
	c := Canvas{scale: scale}
	dev := c.MapRect(r)
	rc := clampRadii(frect{0, 0, float32(dev.W), float32(dev.H)}, deviceRadii(radii, scale.float32()))
	if !s.Inset {
		return SolidOf(dev.box(), rc)
	}
	b, brc := shadowGeometryOf(dev.W, dev.H, rc, s, scale).unshaded()
	return SolidOf(b.array(), brc).shifted(dev.X, dev.Y)
}

var boxShadows = lru.New[boxShadowKey, *ShadowMask](rasterCacheBudget)

// buildBoxShadow rasterizes one shadow layer's coverage for a w x h
// device box at the origin: an outer shadow is the box offset and
// grown by the spread, blurred, and clipped to outside the box itself;
// an inset shadow fills the box's inside except the offset,
// spread-shrunk hole, blurred at the hole's edge. The blur is Gaussian
// with sigma half the blur radius, evaluated per pixel from the
// silhouette's signed distance.
func buildBoxShadow(w, h int, rc fcorners, s BoxShadow, scale DeviceScale) *ShadowMask {
	g := shadowGeometryOf(w, h, rc, s, scale)
	ras := &ShadowMask{x0: g.x0, y0: g.y0}
	ras.w, ras.h = g.w, g.h
	ras.cov = make([]uint8, max(0, ras.w*ras.h))
	x0, y0 := g.x0, g.y0
	box, rc := g.box, g.rc
	put := func(x, y int, cov float32) {
		if cov > 0 {
			ras.cov[(y-y0)*ras.w+(x-x0)] = CoverageByte(cov)
		}
	}
	blur := newBlurEdge(g.reach)
	if !s.Inset {
		sb, src := g.shape(1)
		for y := y0; y < y0+ras.h; y++ {
			py := float32(y) + 0.5
			// The box's own solid run is fully covered: no shadow there.
			xa, xb, solid := solidRun(box, rc, py)
			for x := x0; x < x0+ras.w; x++ {
				px := float32(x) + 0.5
				if solid && px >= xa && px <= xb {
					continue
				}
				if outside := 1 - EdgeCoverage(sdBox(px, py, box, rc)); outside > 0 {
					put(x, y, blur.cov(sdBox(px, py, sb, src))*outside)
				}
			}
		}
		return ras
	}
	hole, hrc := g.shape(-1)
	deep, drc := g.unshaded()
	deepOK := deep.x1 > deep.x0 && deep.y1 > deep.y0
	for y := y0; y < y0+ras.h; y++ {
		py := float32(y) + 0.5
		xa, xb, skip := solidRun(deep, drc, py)
		skip = skip && deepOK
		for x := x0; x < x0+ras.w; x++ {
			px := float32(x) + 0.5
			if skip && px >= xa && px <= xb {
				continue
			}
			if inside := EdgeCoverage(sdBox(px, py, box, rc)); inside > 0 {
				put(x, y, (1-blur.cov(sdBox(px, py, hole, hrc)))*inside)
			}
		}
	}
	return ras
}

// shadowGeometry is a box-shadow layer's shapes for a w x h device box
// at the origin: the box and its radii, the offset and spread, the
// blur's reach, and the span its mask covers.
type shadowGeometry struct {
	box            frect
	rc             fcorners
	ox, oy, spread float32
	reach          float32
	x0, y0, w, h   int
}

// blurReach is how far a CSS blur radius of blur logical pixels reaches
// in device pixels at scale f: the blur radius itself, two sigmas, where
// BoxShadow.Extent says the shadow ends.
func blurReach(blur int, f float32) float32 { return float32(float32(blur) * f) }

func shadowGeometryOf(w, h int, rc fcorners, s BoxShadow, scale DeviceScale) shadowGeometry {
	f := scale.float32()
	g := shadowGeometry{box: frect{0, 0, float32(w), float32(h)}, rc: rc}
	g.ox, g.oy = float32(float32(s.X)*f), float32(float32(s.Y)*f)
	g.spread = float32(s.Spread) * f
	g.reach = blurReach(s.Blur, f)
	span := g.box
	if !s.Inset {
		sb, _ := g.shape(1)
		span = frect{sb.x0 - g.reach, sb.y0 - g.reach, sb.x1 + g.reach, sb.y1 + g.reach}
	}
	ext := s.reach()
	x0 := max(int(math.Floor(float64(span.x0))), -divFloor(ext.Left*scale.Num, scale.Denom))
	y0 := max(int(math.Floor(float64(span.y0))), -divFloor(ext.Top*scale.Num, scale.Denom))
	x1 := max(x0, min(int(math.Ceil(float64(span.x1))), w+divFloor(ext.Right*scale.Num, scale.Denom)))
	y1 := max(y0, min(int(math.Ceil(float64(span.y1))), h+divFloor(ext.Bottom*scale.Num, scale.Denom)))
	g.x0, g.y0, g.w, g.h = x0, y0, x1-x0, y1-y0
	return g
}

// shape is the silhouette the shadow blurs: the box offset and grown by
// the spread (sign 1), or shrunk by it (-1, an inset shadow's hole),
// with its radii.
func (g shadowGeometry) shape(sign float32) (frect, fcorners) {
	grow := float32(g.spread * sign)
	sb := frect{g.box.x0 + g.ox - grow, g.box.y0 + g.oy - grow, g.box.x1 + g.ox + grow, g.box.y1 + g.oy + grow}
	var src fcorners
	for i := range g.rc {
		if g.rc[i] > 0 {
			src[i] = max(0, g.rc[i]+grow)
		}
	}
	if sb.x1 < sb.x0 {
		m := (sb.x0 + sb.x1) / 2
		sb.x0, sb.x1 = m, m
	}
	if sb.y1 < sb.y0 {
		m := (sb.y0 + sb.y1) / 2
		sb.y0, sb.y1 = m, m
	}
	return sb, clampRadii(sb, src)
}

// unshaded is the rounded box inside an inset shadow's hole deeper than the
// blur reaches, where the shadow is nothing; its edges cross where the blur
// reaches the middle.
func (g shadowGeometry) unshaded() (frect, fcorners) {
	hole, rc := g.shape(-1)
	for i := range rc {
		rc[i] = max(0, rc[i]-g.reach)
	}
	return frect{hole.x0 + g.reach, hole.y0 + g.reach, hole.x1 - g.reach, hole.y1 - g.reach}, rc
}

// blurEdgeStep is the distance, in device pixels, between a blur
// edge's tabulated samples.
const blurEdgeStep = 1.0 / 32

// blurEdge is the coverage of a blurred silhouette by signed distance:
// the edge convolved with a Gaussian of sigma half the reach, truncated
// at the reach and renormalized (shadowTail's kernel, continuous), so
// 50% on the edge itself, full from the reach inside and nothing from
// the reach outside. It is tabulated once a mask over the reach and read
// by linear interpolation, a mask's tens of thousands of pixels costing
// a few thousand erfc evaluations. A blur under half a pixel of sigma is
// the plain antialiased edge.
type blurEdge struct {
	sharp bool
	reach float32
	table []float32
}

func newBlurEdge(reach float32) blurEdge {
	sigma := float64(reach) / 2
	if sigma <= 0.5 {
		return blurEdge{sharp: true}
	}
	n := int(math.Ceil(float64(2*reach/blurEdgeStep))) + 2
	e := blurEdge{reach: reach, table: make([]float32, n)}
	scale := sigma * math.Sqrt2
	cut := float64(0.5 * gomath.Erfc(float64(reach)/scale))
	for i := range e.table {
		d := min(float64(float64(i)*blurEdgeStep)-float64(reach), float64(reach))
		e.table[i] = float32(min(1, max(0, (float64(0.5*gomath.Erfc(d/scale))-cut)/(1-float64(2*cut)))))
	}
	return e
}

// cov is the edge's coverage at signed distance d: full from the reach
// inside, none from the reach outside.
func (e blurEdge) cov(d float32) float32 {
	if e.sharp {
		return EdgeCoverage(d)
	}
	if d <= -e.reach {
		return 1
	}
	if d >= e.reach {
		return 0
	}
	t := float32((d + e.reach) / blurEdgeStep)
	i := int(t)
	frac := t - float32(i)
	return e.table[i] + float32((e.table[i+1]-e.table[i])*frac)
}

// PushBrightness multiplies the color channels of everything painted
// until the matching PopBrightness by f: CSS's filter: brightness().
// Nested pushes multiply. Channels clamp at the pixel's alpha, so the
// result stays a valid premultiplied color. It returns the previous
// factor; restore it with PopBrightness.
func (c *Canvas) PushBrightness(f float64) float64 {
	prev := c.bright
	if prev == 0 {
		prev = 1
	}
	c.bright = prev * math.Max(0, f)
	return prev
}

// PopBrightness restores a factor returned by PushBrightness.
func (c *Canvas) PopBrightness(prev float64) { c.bright = prev }

// brighten scales a premultiplied color's RGB by f, clamped to alpha,
// in float32 as the shader does: each channel floor(v*f + 0.5).
func brighten(col Color, f float64) Color {
	a, f32 := uint32(col.A()), float32(f)
	ch := func(v uint8) uint32 {
		return min(a, uint32(math.Floor(float64(float32(float32(v)*f32)+0.5))))
	}
	return Color(uint32(col.A())<<24 | ch(col.R())<<16 | ch(col.G())<<8 | ch(col.B()))
}

// RoundedRectRegion decomposes the rounded rect r into the rects a
// rectangle-only region (a wl_region) can carry: per pixel row, the
// pixels whose centers lie inside the shape, with consecutive rows of
// the same span merged. Radii that overlap scale down together, per
// CSS. A plain rect is one rect.
func RoundedRectRegion(r Rect, radii Corners) []Rect {
	if r.Empty() {
		return nil
	}
	b := frect{float32(r.X), float32(r.Y), float32(r.X + r.W), float32(r.Y + r.H)}
	rc := clampRadii(b, fcorners{
		max(0, float32(radii.TopLeft)), max(0, float32(radii.TopRight)),
		max(0, float32(radii.BottomRight)), max(0, float32(radii.BottomLeft)),
	})
	// inset is how far a corner of radius rad pulls the edge in at the
	// row whose center sits dy into the corner's square.
	inset := func(rad, dy float32) float32 {
		d := rad - dy
		return rad - float32(math.Sqrt(float64(max(0, float32(rad*rad)-float32(d*d)))))
	}
	var out []Rect
	for y := r.Y; y < r.Y+r.H; y++ {
		cy := float32(y) + 0.5
		var left, right float32
		if dy := cy - b.y0; dy < rc[0] {
			left = inset(rc[0], dy)
		}
		if dy := b.y1 - cy; dy < rc[3] {
			left = max(left, inset(rc[3], dy))
		}
		if dy := cy - b.y0; dy < rc[1] {
			right = inset(rc[1], dy)
		}
		if dy := b.y1 - cy; dy < rc[2] {
			right = max(right, inset(rc[2], dy))
		}
		// A column is in when its center is: x + 0.5 >= x0 + left.
		x0 := r.X + int(math.Ceil(float64(left-0.5)))
		x1 := r.X + r.W - int(math.Ceil(float64(right-0.5)))
		if x1 <= x0 {
			continue
		}
		if n := len(out); n > 0 && out[n-1].X == x0 && out[n-1].X+out[n-1].W == x1 && out[n-1].Y+out[n-1].H == y {
			out[n-1].H++
			continue
		}
		out = append(out, Rect{X: x0, Y: y, W: x1 - x0, H: 1})
	}
	return out
}

// PaintGrain blends a fine luminance noise over the rounded rect r:
// each device pixel lightens or darkens by a hashed amount up to
// opacity, the etching of frosted glass. The noise is anchored at the
// logical origin (ox, oy) - the surface it belongs to - so it moves
// with the surface and repaints identically: a pure function of the
// pixel's offset from the origin, deterministic on every machine.
func (c *Canvas) PaintGrain(r Rect, radii Corners, opacity float64, ox, oy int) {
	if c.rec != nil {
		c.record(opArgs{kind: opGrain, r: r, radii: radii, f: [6]float64{opacity}, i: [5]int{ox, oy}})
		return
	}
	if c.round.Active() {
		c.rounded(func() { c.PaintGrain(r, radii, opacity, ox, oy) })
		return
	}
	if opacity <= 0 || c.clip.Empty() {
		return
	}
	b, rc := c.devBox(r, radii)
	b32, rc32 := b.array(), rc
	o := c.MapRect(Rect{X: ox, Y: oy})
	strength := GrainStrength(opacity)
	sp := c.span(b)
	for y := sp.Y; y < sp.Y+sp.H; y++ {
		py := float32(y) + 0.5
		xa, xb, solid := solidRun(b, rc, py)
		for x := sp.X; x < sp.X+sp.W; x++ {
			px := float32(x) + 0.5
			cov := uint32(255)
			if !solid || px < xa || px > xb {
				cov = uint32(CoverageByte(EdgeCoverage(BoxDistance(px, py, b32, rc32))))
			}
			ink, amt := grainInk(grainNoise(x-o.X, y-o.Y))
			if a := amt * 2 * strength / 255 * cov / 255; a > 0 {
				c.blend(x, y, ink.Scale(intconv.Must[uint8](a)))
			}
		}
	}
}

// GrainStrength is PaintGrain's opacity as the 0..255 factor its noise
// scales by.
func GrainStrength(opacity float64) uint32 {
	return uint32(math.Round(math.Min(opacity, 1) * 255))
}

// grainInk is the noise n as what PaintGrain blends: above the midpoint
// white lightens, below it black darkens, each by amt out of 127.
func grainInk(n uint32) (ink Color, amt uint32) {
	if n < 128 {
		return RGB(0, 0, 0), 127 - n
	}
	return RGB(255, 255, 255), n - 128
}

// GrainTile is PaintGrain at full strength as w x h premultiplied BGRA
// pixels whose top left is the origin: a renderer without PaintGrain
// draws it at the strength's alpha, within one level of PaintGrain's
// blend, for the same grain at the same offsets.
func GrainTile(w, h int) []byte {
	pix := make([]byte, w*h*4)
	black := RGB(0, 0, 0)
	for y := range h {
		row := pix[y*w*4 : (y+1)*w*4]
		for x := range w {
			ink, amt := grainInk(grainNoise(x, y))
			a := byte(amt * 2) //nolint:gosec // amt is at most 127
			px := row[x*4 : x*4+4]
			px[3] = a
			if ink != black {
				px[0], px[1], px[2] = a, a, a
			}
		}
	}
	return pix
}

// grainNoise is a hashed byte for a pixel offset: white noise without
// a texture to store, the same for the same offset everywhere. The
// shader's grainNoise repeats it.
func grainNoise(x, y int) uint32 {
	h := uint32(x&0xffffffff)*0x27d4eb2d ^ uint32(y&0xffffffff)*0x165667b1
	h ^= h >> 15
	h *= 0x85ebca6b
	h ^= h >> 13
	return h & 0xff
}
