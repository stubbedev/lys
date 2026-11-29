package render

import (
	"encoding/binary"
	"image"
	"math"
)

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

// texels is what a mapped composite samples: a raster canvas's pixels
// or an *image.RGBA's, counted from its top-left corner, read in place,
// or another source's through at.
type texels struct {
	cv  *Canvas
	img *image.RGBA
	at  func(px, py int) Color
}

// tap is the texel at (px, py), transparent outside src.
func (t texels) tap(src Rect, px, py int) Color {
	if px < src.X || py < src.Y || px >= src.X+src.W || py >= src.Y+src.H {
		return 0
	}
	switch {
	case t.cv != nil:
		return t.cv.get(px, py)
	case t.img != nil:
		return rgbaColor(t.img, t.img.Rect.Min.X+px, t.img.Rect.Min.Y+py)
	}
	return t.at(px, py)
}

// row is texel row ty's bytes from its first texel, and whether they are
// an *image.RGBA's, R, G, B, A, rather than a canvas's Colors; nil for
// a source read through at.
func (t texels) row(ty int) ([]byte, bool) {
	switch {
	case t.cv != nil:
		return t.cv.data[(ty-t.cv.area.Y)*t.cv.stride:], false
	case t.img != nil:
		return t.img.Pix[t.img.PixOffset(t.img.Rect.Min.X, t.img.Rect.Min.Y+ty):], true
	}
	return nil, false
}

// firstTexel is the byte offset of texel column 0 in a row of t.
func (t texels) firstTexel() int {
	if t.cv != nil {
		return -t.cv.area.X * 4
	}
	return 0
}

// texelAt is the texel at byte offset o of a row of texels, RGBA bytes
// when rgba.
func texelAt(row []byte, o int, rgba bool) Color {
	v := binary.LittleEndian.Uint32(row[o:])
	if rgba {
		return Color(v&0xff00ff00 | v&0xff<<16 | v>>16&0xff)
	}
	return Color(v)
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
// its weight and its complement, whether the column samples src at all
// and whether each of its two texels lies inside it, and, over a raster
// source, the left texel's byte offset in a source row.
type axisCol struct {
	ix          int
	fx, gx      float32
	in          bool
	left, right bool
	at          int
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
		n := max(dst.W, c.w)
		c.axisCols = make([]axisCol, n)
		c.axisRows = [2][]texelRow{make([]texelRow, n), make([]texelRow, n)}
	}
	cols := c.axisCols[:dst.W]
	for i := range cols {
		ix, fx, ok := axisSample(m.Inv[0], float32(dst.X+i)+0.5, 0)
		col := axisCol{ix: ix, fx: fx, gx: 1 - fx, in: ok && ix >= src.X-1 && ix < src.X+src.W}
		col.left, col.right = col.in && ix >= src.X, col.in && ix+1 < src.X+src.W
		col.at = t.firstTexel() + ix*4
		cols[i] = col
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
			blendTexelRow(bottom, cols, src, iy+1, t)
		default:
			blendTexelRow(top, cols, src, iy, t)
			blendTexelRow(bottom, cols, src, iy+1, t)
		}
		have, held = iy, true
		c.blendAxisRow(dst.X, y, cols, top, bottom, fy)
	}
}

// blendAxisRow blends composite row y, from x0 on, of the vertical blend
// by fy between the texel rows above and below each column.
func (c *Canvas) blendAxisRow(x0, y int, cols []axisCol, top, bottom []texelRow, fy float32) {
	gy := 1 - fy
	row := c.data[c.at(x0, y):]
	top, bottom = top[:len(cols)], bottom[:len(cols)]
	for i := range cols {
		if !cols[i].in {
			continue
		}
		tp, bt := &top[i], &bottom[i]
		if *tp == (texelRow{}) && *bt == (texelRow{}) {
			continue
		}
		out := min(255, uint32(float32(tp[0]*gy)+float32(bt[0]*fy)+0.5))<<24 |
			min(255, uint32(float32(tp[1]*gy)+float32(bt[1]*fy)+0.5))<<16 |
			min(255, uint32(float32(tp[2]*gy)+float32(bt[2]*fy)+0.5))<<8 |
			min(255, uint32(float32(tp[3]*gy)+float32(bt[3]*fy)+0.5))
		if out == 0 {
			continue
		}
		src, ok := c.shade(Color(out))
		if !ok {
			return
		}
		px := row[i*4 : i*4+4]
		binary.LittleEndian.PutUint32(px, uint32(src.overClamped(Color(binary.LittleEndian.Uint32(px)))))
		c.touched++
	}
}

// blendTexelRow fills out with texel row ty's horizontal blend at each
// column: transparent outside src.
func blendTexelRow(out []texelRow, cols []axisCol, src Rect, ty int, t texels) {
	out = out[:len(cols)]
	if ty < src.Y || ty >= src.Y+src.H {
		clear(out)
		return
	}
	row, rgba := t.row(ty)
	for i := range cols {
		col := &cols[i]
		if !col.in {
			continue
		}
		var l, r Color
		switch {
		case row != nil:
			if col.left {
				l = texelAt(row, col.at, rgba)
			}
			if col.right {
				r = texelAt(row, col.at+4, rgba)
			}
		default:
			l, r = t.tap(src, col.ix, ty), t.tap(src, col.ix+1, ty)
		}
		if l|r == 0 {
			out[i] = texelRow{}
			continue
		}
		out[i] = texelRow{
			float32(float32(l>>24)*col.gx) + float32(float32(r>>24)*col.fx),
			float32(float32(l>>16&0xff)*col.gx) + float32(float32(r>>16&0xff)*col.fx),
			float32(float32(l>>8&0xff)*col.gx) + float32(float32(r>>8&0xff)*col.fx),
			float32(float32(l&0xff)*col.gx) + float32(float32(r&0xff)*col.fx),
		}
	}
}
