package vp6

// The samples a filter takes before and after those it makes, and the
// side of the area an interpolated block is made of.
const (
	tapsBefore = 1
	tapsAfter  = 2
	areaSize   = tapsBefore + blockSize + tapsAfter + 1
)

// interpolation is how the bicubic or bilinear filter is chosen for a
// block (section 11.4).
type interpolation uint8

const (
	bilinearOnly interpolation = iota
	bicubicOnly
	// chosen is by the block's vector and variance.
	chosen
)

// predictor makes the blocks of a frame from those of its references. The
// fields but for limit last until a frame changes them.
type predictor struct {
	interpolation interpolation
	// longest is the longest component of a luma vector, and variance
	// the least of a block, that the bicubic filter is chosen for.
	longest, variance int32
	// taps is the row of bicubic in use.
	taps int32

	// deblock is set where edges are filtered, bounded by limit.
	deblock bool
	limit   int32
}

// area is the samples around a block that filters read, the block at
// tapsBefore, tapsBefore.
type area [areaSize * areaSize]uint8

// fetch copies the area around the block at x, y of p. Past the plane its
// edges go on.
func (a *area) fetch(p *plane, x, y int) samples {
	x, y = x-tapsBefore, y-tapsBefore
	for row := range areaSize {
		line := p.pix[p.origin+min(max(y+row, 0), p.height-1)*p.stride:][:p.width]
		out := a[row*areaSize:][:areaSize]
		if x >= 0 && x+areaSize <= p.width {
			copy(out, line[x:])
			continue
		}
		for i := range out {
			out[i] = line[min(max(x+i, 0), p.width-1)]
		}
	}
	return samples{a[:], tapsBefore*areaSize + tapsBefore, areaSize}
}

// block predicts dst, the block at x, y of its plane, from ref by v, a
// vector in the kind's fractions of a sample.
func (p *predictor) block(dst samples, ref *plane, x, y int, v vector, kind planeKind) {
	if v == (vector{}) {
		dst.copy(ref.block(x, y))
		return
	}
	shift := kind.fraction()
	left, top := x+int(v.x>>shift), y+int(v.y>>shift)
	var a area
	var src samples
	if !p.deblock && left >= tapsBefore && top >= tapsBefore && left+blockSize+tapsAfter <= ref.width && top+blockSize+tapsAfter <= ref.height {
		src = ref.block(left, top)
	} else {
		src = a.fetch(ref, left, top)
		if p.deblock {
			p.filterEdges(&a, v, shift)
		}
	}
	mask := int32(1)<<shift - 1
	fx, fy := v.x&mask, v.y&mask
	if fx|fy == 0 {
		dst.copy(src)
		return
	}
	eighths := chroma.fraction() - shift
	fx, fy = fx<<eighths, fy<<eighths
	if kind == luma && p.sharp(src, v) {
		interpolateBicubic(dst, src, &bicubic[p.taps][fx], &bicubic[p.taps][fy])
	} else {
		interpolateBilinear(dst, src, fx, fy)
	}
}

// whole is the whole samples of a component of a vector, towards zero.
func whole(v int32, shift uint) int32 { return v / (1 << shift) }

// sharp reports whether the block of luma that src is around is made by
// the bicubic filter. Chroma never is.
func (p *predictor) sharp(src samples, v vector) bool {
	if p.interpolation != chosen {
		return p.interpolation == bicubicOnly
	}
	if max(v.x, -v.x) > p.longest || max(v.y, -v.y) > p.longest {
		return false
	}
	if p.variance == 0 {
		return true
	}
	shift := luma.fraction()
	src.at += int(whole(v.x, shift)-v.x>>shift) + int(whole(v.y, shift)-v.y>>shift)*src.stride
	return src.variance() >= p.variance
}

// variance is that of every other sample of every other row.
func (s samples) variance() int32 {
	var sum, squares int32
	for y := 0; y < blockSize; y += 2 {
		row := s.row(y)
		for x := 0; x < blockSize; x += 2 {
			v := int32(row[x])
			sum += v
			squares += v * v
		}
	}
	return (squares<<4 - sum*sum) >> 8
}

func interpolateBilinear(dst, src samples, fx, fy int32) {
	for y := range blockSize {
		out := dst.row(y)
		upper := (*[blockSize + 1]uint8)(src.pix[src.at+y*src.stride:])
		lower := (*[blockSize + 1]uint8)(src.pix[src.at+(y+1)*src.stride:])
		for x := range out {
			a := (int32(upper[x])*(8-fx) + int32(upper[x+1])*fx + 4) >> 3
			b := (int32(lower[x])*(8-fx) + int32(lower[x+1])*fx + 4) >> 3
			out[x] = uint8((a*(8-fy) + b*fy + 4) >> 3) //nolint:gosec // a mean of bytes
		}
	}
}

func filter4(a, b, c, d uint8, taps *[4]int32) uint8 {
	return clip((int32(a)*taps[0] + int32(b)*taps[1] + int32(c)*taps[2] + int32(d)*taps[3] + 64) >> 7)
}

func interpolateBicubic(dst, src samples, across, down *[4]int32) {
	const rows = tapsBefore + blockSize + tapsAfter
	var mid [rows][blockSize]uint8
	for y := range mid {
		row := (*[rows]uint8)(src.pix[src.at+(y-tapsBefore)*src.stride-tapsBefore:])
		for x := range mid[y] {
			mid[y][x] = filter4(row[x], row[x+1], row[x+2], row[x+3], across)
		}
	}
	for y := range blockSize {
		out := dst.row(y)
		for x := range out {
			out[x] = filter4(mid[y][x], mid[y+1][x], mid[y+2][x], mid[y+3][x], down)
		}
	}
}

// filterEdges smooths the edges between the reference's blocks that cross
// the block v points to (section 11.3).
func (p *predictor) filterEdges(a *area, v vector, shift uint) {
	if x, crosses := edge(v.x, shift); crosses {
		p.filterEdge(a, x, 1, areaSize)
	}
	if y, crosses := edge(v.y, shift); crosses {
		p.filterEdge(a, y*areaSize, areaSize, 1)
	}
}

// edge is where in the area the edge that a component of a vector moves a
// block over is, and whether there is one: a vector of whole blocks, but
// for its fraction, crosses none.
func edge(v int32, shift uint) (at int, crosses bool) {
	w := whole(v, shift)
	past := -w & (blockSize - 1)
	return tapsBefore + int(w-v>>shift+past), past != 0
}

// filterEdge filters the edge before each of the samples from at on,
// along apart; across is the step over the edge.
func (p *predictor) filterEdge(a *area, at, across, along int) {
	for range areaSize {
		before, after := int32(a[at-across]), int32(a[at])
		d := p.bound((int32(a[at-2*across]) - 3*before + 3*after - int32(a[at+across]) + 4) >> 3)
		a[at-across], a[at] = clip(before+d), clip(after-d)
		at += along
	}
}

// bound is d up to the limit, then falling to nothing at twice it.
func (p *predictor) bound(d int32) int32 {
	size := max(d, -d)
	if size >= 2*p.limit {
		return 0
	}
	size = p.limit - max(size-p.limit, p.limit-size)
	if d < 0 {
		return -size
	}
	return size
}
