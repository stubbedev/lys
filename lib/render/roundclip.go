package render

import (
	"encoding/binary"
	"math"
)

// RoundedClip is a rounded clip's device box and radii, clockwise from
// the top left, as DeviceBox gives them. Under one, every drawing call
// keeps to the box: its source is scaled by the box's anti-aliased
// coverage of each pixel before it blends, the coverage a
// RoundedRectCorners of the box would give the pixel. The zero value
// clips nothing.
type RoundedClip struct{ Box, Radii [4]float32 }

// Active reports whether rc clips at all.
func (rc RoundedClip) Active() bool { return rc.Box[2] > rc.Box[0] && rc.Box[3] > rc.Box[1] }

// cov is the coverage byte rc gives the device pixel (x, y).
func (rc RoundedClip) cov(x, y int) uint8 {
	return CoverageByte(EdgeCoverage(BoxDistance(float32(x)+0.5, float32(y)+0.5, rc.Box, rc.Radii)))
}

// cells splits rc's box into a three by three grid, row by row: the
// corners, the cells at indexes 0, 2, 6 and 8, hold every pixel the
// rounding covers partly; the others the box covers whole.
func (rc RoundedClip) cells() [9]Rect {
	ceil := func(v float32) int { return int(math.Ceil(float64(v))) }
	b, r := rc.Box, rc.Radii
	x0, y0, x2, y2 := int(b[0]), int(b[1]), int(b[2]), int(b[3])
	split := func(lo, hi, near, far int) [4]int {
		a := min(lo+near, hi)
		return [4]int{lo, a, max(a, hi-far), hi}
	}
	xs := split(x0, x2, ceil(max(r[0], r[3])), ceil(max(r[1], r[2])))
	ys := split(y0, y2, ceil(max(r[0], r[1])), ceil(max(r[2], r[3])))
	var out [9]Rect
	for j := range 3 {
		for i := range 3 {
			out[j*3+i] = Rect{X: xs[i], Y: ys[j], W: xs[i+1] - xs[i], H: ys[j+1] - ys[j]}
		}
	}
	return out
}

// ClipState is the clip PushClipRounded replaced, for PopClipRounded.
type ClipState struct {
	rect  Rect
	round RoundedClip
}

// PushClipRounded narrows subsequent drawing to r with radii, rounded
// as RoundedRectCorners rounds it, and to the current clip. A recording
// canvas records the rounded clip with each call, which a GPU player
// draws in the same pass; a raster canvas draws each call's pixels the
// rounding covers partly on their own and blends them scaled. Rounded
// clips do not nest, and nothing that overwrites pixels (Clear) or
// blends by another mode than source-over runs under one. It returns
// the clip it replaced; restore it with PopClipRounded.
func (c *Canvas) PushClipRounded(r Rect, radii Corners) ClipState {
	if c.round.Active() {
		panic("render: a rounded clip pushed inside another")
	}
	prev := ClipState{rect: c.clip, round: c.round}
	box, rc := DeviceBox(r, radii, c.num, c.denom)
	c.round = RoundedClip{Box: box, Radii: rc}
	c.clip = c.clip.Intersect(c.MapRect(r))
	return prev
}

// PopClipRounded restores a clip PushClipRounded returned.
func (c *Canvas) PopClipRounded(prev ClipState) {
	c.clip, c.round = prev.rect, prev.round
}

// refuseRounded panics for a call no rounded clip can keep to.
func (c *Canvas) refuseRounded(call string) {
	if c.round.Active() {
		panic("render: " + call + " under a rounded clip")
	}
}

// rounded runs draw, a source-over drawing call on c, under c's rounded
// clip: over the cells the box covers whole as it is, clipped to each,
// and over each corner cell into a buffer of its own, whose pixels then
// blend over c scaled by their coverage. The rounded clip is lifted
// while draw runs, so the call draws as it would unclipped.
func (c *Canvas) rounded(draw func()) {
	round, clip := c.round, c.clip
	c.round = RoundedClip{}
	defer func() { c.round, c.clip = round, clip }()
	for i, cell := range round.cells() {
		in := clip.Intersect(cell)
		if in.Empty() {
			continue
		}
		if i == 0 || i == 2 || i == 6 || i == 8 {
			c.roundedCorner(round, in, draw)
			continue
		}
		c.clip = in
		draw()
	}
}

// roundedCorner draws draw into a transparent buffer standing for c's
// pixels in q, then blends each pixel it drew over c scaled by round's
// coverage of it.
func (c *Canvas) roundedCorner(round RoundedClip, q Rect, draw func()) {
	n := q.W * q.H * 4
	if cap(c.corner) < n {
		c.corner = make([]byte, n)
	}
	buf := c.corner[:n]
	clear(buf)
	data, stride, area := c.data, c.stride, c.area
	c.data, c.stride, c.area, c.clip = buf, q.W*4, q, q
	draw()
	c.data, c.stride, c.area = data, stride, area
	for y := q.Y; y < q.Y+q.H; y++ {
		row := buf[(y-q.Y)*q.W*4:]
		for x := q.X; x < q.X+q.W; x++ {
			src := Color(binary.LittleEndian.Uint32(row[(x-q.X)*4:]))
			if src == 0 {
				continue
			}
			cov := round.cov(x, y)
			if cov == 0 {
				continue
			}
			if cov != 255 {
				src = src.Scale(cov)
			}
			c.set(x, y, src.overClamped(c.get(x, y)))
		}
	}
}
