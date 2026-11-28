package render

import "math"

// Mapped is a projective map from canvas device pixels to a source's,
// held and evaluated in float32 in a fixed operation order, each
// product rounded on its own: the CPU's layer composites and turned
// icons sample through it, and a GPU shader evaluates the same rows in
// the same order, so both land each pixel center on the same source
// point. Inv maps a pixel center into the source; Fwd is the forward
// map's last row, whose sign at the source point rejects points behind
// the viewer.
type Mapped struct {
	Inv [3][3]float32
	Fwd [3]float32
}

// MappedOf is m (source to canvas) as a Mapped; false when m collapses
// the plane.
func MappedOf(m M3) (Mapped, bool) {
	inv, ok := m.Invert()
	if !ok {
		return Mapped{}, false
	}
	var out Mapped
	for r := range 3 {
		for c := range 3 {
			out.Inv[r][c] = float32(inv[r*3+c])
		}
		out.Fwd[r] = float32(m[6+r])
	}
	return out, true
}

// row is (r0*x + r1*y) + r2, each product rounded on its own.
func row(r [3]float32, x, y float32) float32 {
	return float32(float32(r[0]*x)+float32(r[1]*y)) + r[2]
}

// At is the source point the center of canvas pixel (x, y) maps to;
// false behind the viewer.
func (m *Mapped) At(x, y int) (float32, float32, bool) {
	qx, qy := float32(x)+0.5, float32(y)+0.5
	w := row(m.Inv[2], qx, qy)
	sx, sy := row(m.Inv[0], qx, qy)/w, row(m.Inv[1], qx, qy)/w
	if fw := row(m.Fwd, sx, sy); !(fw > 1e-9) {
		return 0, 0, false
	}
	return sx, sy, true
}

// texels is what a mapped composite samples: a raster canvas's pixels,
// read in place, or another source's through at.
type texels struct {
	cv *Canvas
	at func(px, py int) Color
}

// tap is the texel at (px, py), transparent outside src.
func (t texels) tap(src Rect, px, py int) Color {
	if px < src.X || py < src.Y || px >= src.X+src.W || py >= src.Y+src.H {
		return 0
	}
	if t.cv != nil {
		return t.cv.get(px, py)
	}
	return t.at(px, py)
}

// bilinear is the bilinear blend of the four texels around (x, y) in
// float32, each premultiplied channel weighted alike so the result
// stays premultiplied, rounded half up; texels outside src are
// transparent, so a sampled edge antialiases. Four transparent texels
// blend to transparent without the arithmetic.
func bilinear(src Rect, x, y float32, t texels) Color {
	x0, y0 := float32(math.Floor(float64(x))), float32(math.Floor(float64(y)))
	fx, fy := x-x0, y-y0
	ix, iy := int(x0), int(y0)
	if ix < src.X-1 || iy < src.Y-1 || ix >= src.X+src.W || iy >= src.Y+src.H {
		return 0
	}
	c00, c10, c01, c11 := t.tap(src, ix, iy), t.tap(src, ix+1, iy), t.tap(src, ix, iy+1), t.tap(src, ix+1, iy+1)
	if c00|c10|c01|c11 == 0 {
		return 0
	}
	gx, gy := 1-fx, 1-fy
	return Color(bilerp(c00, c10, c01, c11, 24, gx, fx, gy, fy) | bilerp(c00, c10, c01, c11, 16, gx, fx, gy, fy) |
		bilerp(c00, c10, c01, c11, 8, gx, fx, gy, fy) | bilerp(c00, c10, c01, c11, 0, gx, fx, gy, fy))
}

// bilerp is one channel, at shift, of the bilinear blend: the top and
// bottom pairs across by fx, then the two down by fy, rounded half up,
// in place. Every weight and texel is at least zero, so the rounding's
// floor is the conversion's truncation.
func bilerp(c00, c10, c01, c11 Color, shift uint, gx, fx, gy, fy float32) uint32 {
	top := float32(float32(c00>>shift&0xff)*gx) + float32(float32(c10>>shift&0xff)*fx)
	bottom := float32(float32(c01>>shift&0xff)*gx) + float32(float32(c11>>shift&0xff)*fx)
	v := float32(top*gy) + float32(bottom*fy)
	return min(255, uint32(v+0.5)) << shift
}

// blendMapped blends, over the device rect dst, the source texels at
// supplies within src, sampled bilinearly half a texel below where m
// maps each pixel center.
func (c *Canvas) blendMapped(dst, src Rect, m *Mapped, at texels) {
	if m.axisAligned() {
		c.blendAxis(dst, src, m, at)
		return
	}
	for y := dst.Y; y < dst.Y+dst.H; y++ {
		for x := dst.X; x < dst.X+dst.W; x++ {
			sx, sy, ok := m.At(x, y)
			if !ok {
				continue
			}
			if col := bilinear(src, sx-0.5, sy-0.5, at); col != 0 {
				c.blend(x, y, col)
			}
		}
	}
}

// axisAligned reports a map that scales and moves without turning or
// tilting: a source x depends on the canvas x alone, and y on y, and w
// is 1.
func (m *Mapped) axisAligned() bool {
	return m.Inv[0][1] == 0 && m.Inv[1][0] == 0 && m.Inv[2] == [3]float32{0, 0, 1} && m.Fwd == [3]float32{0, 0, 1}
}

// axisCol is one canvas column's sample: the texel column left of it,
// its weight and its complement, and whether the column samples src.
type axisCol struct {
	ix     int
	fx, gx float32
	in     bool
}

// texelRow is a texel row's horizontal blend at each column, per
// channel A, R, G, B.
type texelRow [4]float32

// axisSample is where coordinate q of a canvas pixel center lands, half
// a texel back, under the map row r, as At and bilinear place it; false
// where the map overflows, which At rejects.
func axisSample(r [3]float32, q float32, axis int) (i int, f float32, ok bool) {
	s := row(r, q*float32(1-axis), q*float32(axis)) - 0.5
	if math.IsInf(float64(s), 0) || math.IsNaN(float64(s)) {
		return 0, 0, false
	}
	s0 := float32(math.Floor(float64(s)))
	return int(s0), s - s0, true
}

// blendAxis is blendMapped through an axis-aligned map: each column's
// sample is placed once, and each texel row's horizontal blend once per
// composite row it serves, kept for the next row down. The arithmetic is
// bilinear's, so are the pixels.
func (c *Canvas) blendAxis(dst, src Rect, m *Mapped, t texels) {
	if cap(c.axisCols) < dst.W {
		c.axisCols = make([]axisCol, dst.W)
		c.axisRows = [2][]texelRow{make([]texelRow, dst.W), make([]texelRow, dst.W)}
	}
	cols := c.axisCols[:dst.W]
	for i := range cols {
		ix, fx, ok := axisSample(m.Inv[0], float32(dst.X+i)+0.5, 0)
		cols[i] = axisCol{ix: ix, fx: fx, gx: 1 - fx, in: ok && ix >= src.X-1 && ix < src.X+src.W}
	}
	top, bottom := c.axisRows[0][:dst.W], c.axisRows[1][:dst.W]
	have, held := 0, false
	for y := dst.Y; y < dst.Y+dst.H; y++ {
		iy, fy, ok := axisSample(m.Inv[1], float32(y)+0.5, 1)
		if !ok || iy < src.Y-1 || iy >= src.Y+src.H {
			continue
		}
		switch {
		case held && iy == have:
		case held && iy == have+1:
			top, bottom = bottom, top
			c.blendTexelRow(bottom, cols, src, iy+1, t)
		default:
			c.blendTexelRow(top, cols, src, iy, t)
			c.blendTexelRow(bottom, cols, src, iy+1, t)
		}
		have, held = iy, true
		gy := 1 - fy
		for i, col := range cols {
			if !col.in {
				continue
			}
			tp, bt := &top[i], &bottom[i]
			if *tp == (texelRow{}) && *bt == (texelRow{}) {
				continue
			}
			var out uint32
			for ch := range 4 {
				v := float32(tp[ch]*gy) + float32(bt[ch]*fy)
				out |= min(255, uint32(v+0.5)) << (24 - 8*ch)
			}
			if out != 0 {
				c.blend(dst.X+i, y, Color(out))
			}
		}
	}
}

// blendTexelRow fills out with texel row ty's horizontal blend at each
// column: transparent outside src.
func (c *Canvas) blendTexelRow(out []texelRow, cols []axisCol, src Rect, ty int, t texels) {
	for i, col := range cols {
		if !col.in {
			continue
		}
		l, r := t.tap(src, col.ix, ty), t.tap(src, col.ix+1, ty)
		if l|r == 0 {
			out[i] = texelRow{}
			continue
		}
		for ch := range 4 {
			shift := uint(24 - 8*ch)
			out[i][ch] = float32(float32(l>>shift&0xff)*col.gx) + float32(float32(r>>shift&0xff)*col.fx)
		}
	}
}
