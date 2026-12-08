package render

import (
	"bytes"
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
// the right texel's weight, and whether each of its two texels lies
// inside src; neither does for a column that samples nothing.
type axisCol struct {
	ix          int
	w           uint64
	left, right bool
}

// The axis path's weights: a horizontal one is a fraction of rowOne, a
// vertical one of colOne. A horizontal blend of two texels holds
// 255·rowOne in a 16-bit lane, four channels to a uint64; a vertical
// blend of two of those holds 255·rowOne·colOne plus its rounding half
// in a 32-bit lane, two channels to a uint64. Rounding a weight to
// 1/one moves a channel by at most 255/(2·one), so a sample lands
// within 255/(2·rowOne) + 255/(2·colOne), about 0.53, of the exact
// blend, and bilinear's float32 within far less than the rest of 1:
// the two round at most 1 apart.
const (
	rowBits = 8
	rowOne  = 1 << rowBits
	colBits = 12
	colOne  = 1 << colBits
	// pairLanes are the two 32-bit lanes of a uint64.
	pairLanes = 0x0000_ffff_0000_ffff
	// pairByte is a byte at the bottom of each 32-bit lane.
	pairByte = 0x0000_00ff_0000_00ff
	// pairHalf is half of rowOne·colOne in each 32-bit lane: the
	// vertical blend's rounding.
	pairHalf = (rowOne * colOne / 2) * (1 | 1<<32)
)

// texelRow is a texel row's horizontal blend at a column, scaled by
// rowOne, its channels in the 16-bit lanes of Color.spread.
type texelRow uint64

// weight is f, of [0, 1], in 1<<bits parts, rounded half up: f·2^(bits+1)
// is exact in float32, and the halving rounds in integers.
func weight(f float32, bits uint) uint64 {
	return (uint64(f*float32(uint64(2)<<bits)) + 1) >> 1
}

// lerpTexels is the horizontal blend l·(rowOne−w) + r·w of two
// premultiplied texels, exact in integers.
func lerpTexels(l, r Color, w uint64) texelRow {
	return texelRow(l.spread()*(rowOne-w) + r.spread()*w)
}

// lerp is the vertical blend of the horizontal blends t above and b
// below by w, t·(colOne−w) + b·w over rowOne·colOne, rounded half up,
// spread into lanes: two channels per 32-bit lane, none carrying into
// the next nor exceeding 255. Two equal rows blend to themselves
// rounded, as the weights leave them.
func (t texelRow) lerp(b texelRow, w uint64) uint64 {
	if t == b {
		return (uint64(t) + lanesHalf) >> rowBits & lanes
	}
	g := colOne - w
	lo := (uint64(t)&pairLanes*g + uint64(b)&pairLanes*w + pairHalf) >> (rowBits + colBits) & pairByte
	hi := (uint64(t)>>16&pairLanes*g + uint64(b)>>16&pairLanes*w + pairHalf) >> (rowBits + colBits) & pairByte
	return lo | hi<<16
}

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
// sample is placed once, and each texel row's horizontal blend once,
// kept for the composite rows below that it serves, from the first
// column that samples src to the last. It places every sample where
// bilinear does and blends the four texels in fixed point, across in
// four 16-bit lanes and down in two 32-bit ones (lerpTexels,
// texelRow.lerp), with no float in a pixel's arithmetic: its pixels are
// the same on every architecture, and each sample is within 1 per
// channel of bilinear's (rowBits).
func (c *Canvas) blendAxis(dst, src Rect, m *Mapped, t texels) {
	if cap(c.axisCols) < dst.W {
		n := max(dst.W, c.w)
		c.axisCols = make([]axisCol, n)
		c.axisRows = [2][]texelRow{make([]texelRow, n), make([]texelRow, n)}
	}
	cols := c.axisCols[:dst.W]
	first, last := dst.W, -1
	for i := range cols {
		ix, fx, ok := axisSample(m.Inv[0], float32(dst.X+i)+0.5, 0)
		col := axisCol{ix: ix, w: weight(fx, rowBits)}
		col.left, col.right = ok && ix >= src.X && ix < src.X+src.W, ok && ix+1 >= src.X && ix+1 < src.X+src.W
		if col.left || col.right {
			first, last = min(first, i), i
		}
		cols[i] = col
	}
	if last < 0 {
		return
	}
	cols = cols[first : last+1]
	top, bottom := c.axisRows[0][:len(cols)], c.axisRows[1][:len(cols)]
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
			c.blendTexelRow(bottom, top, cols, src, iy+1, t)
		default:
			c.blendTexelRow(top, nil, cols, src, iy, t)
			c.blendTexelRow(bottom, top, cols, src, iy+1, t)
		}
		have, held = iy, true
		c.blendAxisRow(dst.X+first, y, top, bottom, weight(fy, colBits))
	}
}

// blendAxisRow blends composite row y, from x0 on, of the vertical blend
// by w between the texel rows above and below each column, through the
// canvas's opacity and brightness as blend shades them.
func (c *Canvas) blendAxisRow(x0, y int, top, bottom []texelRow, w uint64) {
	if c.alphaScale == 0 {
		return
	}
	bright, scale := !c.neutralBright(), c.alphaScale
	row := c.data[c.at(x0, y):]
	row, bottom = row[:len(top)*4], bottom[:len(top)]
	for i, tp := range top {
		bt := bottom[i]
		if tp|bt == 0 {
			continue
		}
		src := tp.lerp(bt, w)
		if src == 0 {
			continue
		}
		if bright {
			src = brighten(gather(src), c.bright).spread()
		}
		if scale != 255 {
			src = scaleLanes(src, scale)
		}
		o := i * 4
		putPixel(row, o, overLanes(src, pixelAt(row, o)))
		c.touched++
	}
}

// axisChunk is how many columns of a texel row blendTexelRow reuses or
// blends together.
const axisChunk = 32

// blendTexelRow fills out with texel row ty's horizontal blend at each
// column: transparent outside src. Where above holds row ty-1's blend,
// each chunk of columns that reads the same texels from both rows
// copies above's; a column's texel moves monotonically with it, so a
// chunk reads only between its end columns' texels. It counts the
// columns it blends.
func (c *Canvas) blendTexelRow(out, above []texelRow, cols []axisCol, src Rect, ty int, t texels) {
	out = out[:len(cols)]
	if ty < src.Y || ty >= src.Y+src.H {
		clear(out)
		return
	}
	row, rgba := t.row(ty)
	var prev []byte
	if above != nil && row != nil && ty > src.Y {
		prev, _ = t.row(ty - 1)
	}
	first := t.firstTexel()
	for c0 := 0; c0 < len(cols); c0 += axisChunk {
		c1 := min(c0+axisChunk, len(cols))
		if prev != nil {
			a, b := cols[c0].ix, cols[c1-1].ix
			lo, hi := first+max(min(a, b), src.X)*4, first+min(max(a, b)+2, src.X+src.W)*4
			if lo >= hi || bytes.Equal(row[lo:hi], prev[lo:hi]) {
				copy(out[c0:c1], above[c0:c1])
				continue
			}
		}
		c.texelBlends += c1 - c0
		blendTexels(out[c0:c1], cols[c0:c1], src, ty, t, row, rgba)
	}
}

// texelOf is texel (px, ty) of t, read from row when it holds raster
// bytes, which start at byte first.
func texelOf(t texels, row []byte, rgba bool, first int, src Rect, px, ty int) Color {
	if row == nil {
		return t.tap(src, px, ty)
	}
	return texelAt(row, first+px*4, rgba)
}

// blendTexels is blendTexelRow's blend of the columns cols, from the
// texels of row, ty's: a canvas's two texels read as one word.
func blendTexels(out []texelRow, cols []axisCol, src Rect, ty int, t texels, row []byte, rgba bool) {
	out = out[:len(cols)]
	first := t.firstTexel()
	if row != nil && !rgba {
		for i := range cols {
			col := &cols[i]
			var p uint64
			switch at := first + col.ix*4; {
			case col.left && col.right:
				p = pairAt(row, at)
			case col.left:
				p = uint64(pixelAt(row, at))
			case col.right:
				p = uint64(pixelAt(row, at+4)) << 32
			}
			if p == 0 {
				out[i] = 0
				continue
			}
			out[i] = lerpTexels(Color(p&math.MaxUint32), Color(p>>32), col.w)
		}
		return
	}
	for i := range cols {
		col := &cols[i]
		var l, r Color
		if col.left {
			l = texelOf(t, row, rgba, first, src, col.ix, ty)
		}
		if col.right {
			r = texelOf(t, row, rgba, first, src, col.ix+1, ty)
		}
		if l|r == 0 {
			out[i] = 0
			continue
		}
		out[i] = lerpTexels(l, r, col.w)
	}
}
