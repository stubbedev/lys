package confined

import (
	"fmt"
	"image"
	"sync"

	"github.com/stubbedev/lys/lib/parallel"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The tiles Markesteijn's demosaic works in, as LibRaw's
// xtrans_interpolate does: 512 pixels square, overlapping by 16, the
// image's outer 8 pixels filled from their neighbours.
const (
	xtransSide    = 512
	xtransOverlap = 16
	xtransBorder  = 8
	xtransDirs    = 4
)

// hexOffset is a neighbour's offset.
type hexOffset struct{ dx, dy int }

// xtransHexes are the neighbours Markesteijn's demosaic reads around
// each pixel of a 6x6 X-Trans pattern, by its position modulo three: a
// non-green pixel's hexagon of greens, a green pixel's of the others;
// and the row and column modulo three of its solitary greens.
type xtransHexes struct {
	hex          [3][3][8]hexOffset
	sgrow, sgcol int
}

// newXTransHexes maps the hexagons of pattern c as Frank Markesteijn's
// algorithm does (LibRaw's allhex); false where c is not a pattern it
// maps every hexagon of.
func newXTransHexes(c cfa) (xtransHexes, bool) {
	orth := [12]int{1, 0, 0, 1, -1, 0, 0, -1, 1, 0, 0, 1}
	patt := [2][16]int{
		{0, 1, 0, -1, 2, 0, -1, 0, 1, 1, 1, -1, 0, 0, 0, 0},
		{0, 1, 0, -2, 1, 0, -2, 0, 1, 1, -2, -2, 1, -1, -1, 1},
	}
	colour := func(row, col int) int { return c.at((col+6)%6, (row+6)%6) }
	var x xtransHexes
	var set [3][3][8]bool
	solitary := false
	for row := range 3 {
		for col := range 3 {
			g := 0
			if colour(row, col) == 1 {
				g = 1
			}
			ng := 0
			for d := 0; d < 10; d += 2 {
				if colour(row+orth[d], col+orth[d+2]) == 1 {
					ng = 0
				} else {
					ng++
				}
				if ng == 4 {
					x.sgrow, x.sgcol, solitary = row, col, true
				}
				if ng != g+1 {
					continue
				}
				for k := range 8 {
					v := orth[d]*patt[g][2*k] + orth[d+1]*patt[g][2*k+1]
					h := orth[d+2]*patt[g][2*k] + orth[d+3]*patt[g][2*k+1] //nolint:gosec // d is at most 8 of orth's 12
					i := k ^ (g * 2 & d)
					x.hex[row][col][i], set[row][col][i] = hexOffset{h, v}, true
				}
			}
		}
	}
	for row := range 3 {
		for col := range 3 {
			for _, ok := range set[row][col] {
				if !ok {
					return xtransHexes{}, false
				}
			}
		}
	}
	return x, solitary
}

// The counts of each colour of the 6x6 patterns Markesteijn's demosaic
// takes, as LibRaw checks them: red and blue each, and green.
const (
	xtransMinRed, xtransMaxRed     = 6, 10
	xtransMinGreen, xtransMaxGreen = 16, 24
)

// isXTrans reports whether c is a 6x6 pattern Markesteijn's demosaic
// takes: of six to ten red, 16 to 24 green and six to ten blue pixels,
// every hexagon mapped.
func isXTrans(c cfa) bool {
	if c.rows != 6 || c.cols != 6 {
		return false
	}
	var count [3]int
	for _, k := range c.colour {
		count[k]++
	}
	if count[0] < xtransMinRed || count[0] > xtransMaxRed || count[2] < xtransMinRed || count[2] > xtransMaxRed ||
		count[1] < xtransMinGreen || count[1] > xtransMaxGreen {
		return false
	}
	_, ok := newXTransHexes(c)
	return ok
}

// markesteijn demosaics plane p of X-Trans pattern c by Frank
// Markesteijn's one-pass algorithm, as LibRaw's xtrans_interpolate(1)
// does: each non-green pixel's green bounded by its hexagon's, green
// interpolated in four directions, red and blue from them in each, the
// direction of the most homogeneous CIELab (camera RGB by toXYZ to XYZ
// of D50) chosen at each pixel, averaging those as homogeneous; the
// outer pixels the means of their neighbours of each colour. Its tiles
// spread over the background goroutines.
func markesteijn(p samplePlane, c cfa, toXYZ mat3) (rgbPlane, error) {
	hexes, _ := newXTransHexes(c)
	out := rgbPlane{w: p.w, h: p.h, v: make([]float32, 3*p.w*p.h)}
	x := xtransImage{p: p, c: c, hexes: hexes, gmin: make([]float32, p.w*p.h), gmax: make([]float32, p.w*p.h)}
	if err := x.bound(); err != nil {
		return rgbPlane{}, err
	}
	var tiles []image.Point
	for top := 3; top < p.h-19; top += xtransSide - xtransOverlap {
		for left := 3; left < p.w-19; left += xtransSide - xtransOverlap {
			tiles = append(tiles, image.Pt(left, top))
		}
	}
	parallel.Each(len(tiles), func() func(int) {
		t := newXTransTile(toXYZ, p.w, p.h)
		return func(i int) { t.run(&x, tiles[i].Y, tiles[i].X, out) }
	})
	x.border(out)
	return out, nil
}

// xtransImage is the image Markesteijn's demosaic reads: its samples,
// pattern and hexagons, and each non-green pixel's least and greatest
// green of its hexagon.
type xtransImage struct {
	p          samplePlane
	c          cfa
	hexes      xtransHexes
	gmin, gmax []float32
}

func (x *xtransImage) colour(row, col int) int { return x.c.at(col%6, row%6) }

// channel is pixel (row, col)'s channel k as LibRaw's image holds it:
// its sample in its colour's, a non-green pixel's least green in green
// and its greatest in the fourth, 0 elsewhere.
func (x *xtransImage) channel(row, col, k int) float32 {
	i := row*x.p.w + col
	own := x.colour(row, col)
	switch {
	case k == own:
		return x.p.v[i]
	case k == 1:
		return x.gmin[i]
	case k == 3 && own != 1:
		return x.gmax[i]
	}
	return 0
}

// bound sets each non-green pixel's least and greatest green of the
// first six of a hexagon, walking the rows as LibRaw does: down to a
// non-green pixel's partner below on the row after a solitary green's,
// which shares its bounds, back up and on three columns; along a
// solitary green's row, a run of non-green pixels sharing the first's.
// Damaged where the walk does not end, as LibRaw throws.
func (x *xtransImage) bound() error {
	w, h := x.p.w, x.p.h
	retries := 0
	for row := 2; row < h-2; row++ {
		lo, hi := float32(1), float32(0)
		for col := 2; col < w-2; col++ {
			if x.colour(row, col) == 1 {
				lo, hi = 1, 0
				continue
			}
			if hi == 0 {
				for _, o := range x.hexes.hex[row%3][col%3][:6] {
					v := x.p.v[(row+o.dy)*w+col+o.dx]
					lo, hi = min(lo, v), max(hi, v)
				}
			}
			x.gmin[row*w+col], x.gmax[row*w+col] = lo, hi
			switch (row - x.hexes.sgrow) % 3 {
			case 1:
				if row < h-3 {
					row++
					col--
				}
			case 2:
				lo, hi = 1, 0
				if col += 2; col < w-3 && row > 2 {
					row--
					if retries++; retries > w*h {
						return fmt.Errorf("%w: an X-Trans pattern whose greens' bounds do not end", ErrDamaged)
					}
				}
			}
		}
	}
	return nil
}

// border fills the outer pixels (and, of an image too small for a
// tile, every pixel) with each missing colour the mean of that colour
// among its pixel and its eight neighbours within the image, as
// LibRaw's border_interpolate does; among those within two, three or
// more pixels where none of it lies so near.
func (x *xtransImage) border(out rgbPlane) {
	w, h := x.p.w, x.p.h
	inner := func(row, col int) bool {
		return row >= xtransBorder && row < h-xtransBorder && col >= xtransBorder && col < w-xtransBorder && h-19 > 3 && w-19 > 3
	}
	parallel.Each(h, func() func(int) {
		return func(row int) {
			for col := range w {
				if inner(row, col) {
					continue
				}
				own := x.colour(row, col)
				var v [3]float32
				for k := range 3 {
					v[k] = x.p.v[row*w+col]
					for r := 1; k != own && r < 6; r++ {
						sum, n := float32(0), 0
						for y := max(row-r, 0); y <= min(row+r, h-1); y++ {
							for xx := max(col-r, 0); xx <= min(col+r, w-1); xx++ {
								if x.colour(y, xx) == k {
									sum += x.p.v[y*w+xx]
									n++
								}
							}
						}
						if n > 0 {
							v[k] = sum / float32(n)
							break
						}
					}
				}
				copy(out.v[3*(row*w+col):], v[:])
			}
		}
	})
}

// xtransTile is one goroutine's buffers for a tile: its columns, its
// four directions' RGB, its CIELab, their derivatives and homogeneity,
// and the matrix CIELab is taken by.
type xtransTile struct {
	side  int
	rgb   [xtransDirs][]float32
	lab   []float32
	drv   [xtransDirs][]float32
	homo  [xtransDirs][]uint8
	toXYZ mat3
}

// newXTransTile is the buffers of a tile of an image w x h: as wide and
// high as it is, up to xtransSide.
func newXTransTile(toXYZ mat3, w, h int) *xtransTile {
	side := min(xtransSide, w)
	n := side * min(xtransSide, h)
	t := &xtransTile{side: side, lab: make([]float32, 3*n), toXYZ: toXYZ}
	for d := range xtransDirs {
		t.rgb[d] = make([]float32, 3*n)
		t.drv[d] = make([]float32, n)
		t.homo[d] = make([]uint8, n)
	}
	return t
}

// at3 is the index of tile pixel (row, col)'s channel k.
func (t *xtransTile) at3(row, col, k int) int { return 3*(row*t.side+col) + k }

// run demosaics the tile at (top, left) into out.
func (t *xtransTile) run(x *xtransImage, top, left int, out rgbPlane) {
	w, h := x.p.w, x.p.h
	mrow, mcol := min(top+xtransSide, h-3), min(left+xtransSide, w-3)
	rgb0 := t.rgb[0]
	for row := top; row < mrow; row++ {
		for col := left; col < mcol; col++ {
			for k := range 3 {
				rgb0[t.at3(row-top, col-left, k)] = x.channel(row, col, k)
			}
		}
	}
	for d := 1; d < xtransDirs; d++ {
		copy(t.rgb[d], rgb0)
	}
	span := image.Rect(left, top, mcol, mrow)
	t.greens(x, span)
	t.solitary(x, span)
	t.redBlue(x, span)
	t.blocks(x, span)
	t.homogeneity(mrow-top, mcol-left)
	if h-top < xtransSide+4 {
		mrow = h - top + 2
	} else {
		mrow -= top
	}
	if w-left < xtransSide+4 {
		mcol = w - left + 2
	} else {
		mcol -= left
	}
	for row := min(top, xtransBorder); row < mrow-xtransBorder; row++ {
		for col := min(left, xtransBorder); col < mcol-xtransBorder; col++ {
			var hm [xtransDirs]int
			for d := range xtransDirs {
				for v := -2; v <= 2; v++ {
					for hh := -2; hh <= 2; hh++ {
						hm[d] += int(t.homo[d][(row+v)*t.side+col+hh])
					}
				}
			}
			best := hm[0]
			for d := 1; d < xtransDirs; d++ {
				best = max(best, hm[d])
			}
			best -= best >> 3
			var avg [3]float32
			n := float32(0)
			for d := range xtransDirs {
				if hm[d] >= best {
					for k := range 3 {
						avg[k] += t.rgb[d][t.at3(row, col, k)]
					}
					n++
				}
			}
			o := 3 * ((row+top)*w + col + left)
			for k := range 3 {
				out.v[o+k] = avg[k] / n
			}
		}
	}
}

func clip1(v float32) float32 { return min(max(v, 0), 1) }

// greens interpolates each non-green pixel's green horizontally,
// vertically and along both diagonals, bounded by its hexagon's.
func (t *xtransTile) greens(x *xtransImage, span image.Rectangle) {
	top, left, mrow, mcol := span.Min.Y, span.Min.X, span.Max.Y, span.Max.X
	for row := top; row < mrow; row++ {
		swap := 0
		if (row-x.hexes.sgrow)%3 == 0 {
			swap = 1
		}
		for col := left; col < mcol; col++ {
			f := x.colour(row, col)
			if f == 1 {
				continue
			}
			hex := &x.hexes.hex[row%3][col%3]
			g := func(o hexOffset, k int) float32 { return x.channel(row+k*o.dy, col+k*o.dx, 1) }
			own := func(o hexOffset, k int) float32 { return x.channel(row+k*o.dy, col+k*o.dx, f) }
			self := x.channel(row, col, f)
			var est [4]float32
			est[0] = float32(174*(g(hex[1], 1)+g(hex[0], 1))) - float32(46*(g(hex[1], 2)+g(hex[0], 2)))
			est[1] = float32(223*g(hex[3], 1)) + float32(33*g(hex[2], 1)) + float32(92*(self-own(hex[2], -1)))
			for k := range 2 {
				est[2+k] = float32(164*g(hex[4+k], 1)) + float32(92*g(hex[4+k], -2)) + float32(33*(2*self-own(hex[4+k], 3)-own(hex[4+k], -3)))
			}
			lo, hi := x.gmin[row*x.p.w+col], x.gmax[row*x.p.w+col]
			for k := range 4 {
				t.rgb[k^swap][t.at3(row-top, col-left, 1)] = min(max(est[k]/256, lo), hi)
			}
		}
	}
}

// solitary interpolates red and blue at each solitary green pixel, in
// each direction.
func (t *xtransTile) solitary(x *xtransImage, span image.Rectangle) {
	top, left, mrow, mcol := span.Min.Y, span.Min.X, span.Max.Y, span.Max.X
	sgrow, sgcol := x.hexes.sgrow, x.hexes.sgcol
	for row := (top-sgrow+4)/3*3 + sgrow; row < mrow-2; row += 3 {
		for col := (left-sgcol+4)/3*3 + sgcol; col < mcol-2; col += 3 {
			h := x.colour(row, col+1)
			if h == 1 {
				break
			}
			r, c := row-top, col-left
			var colour [3][6]float32
			var diff [6]float32
			dir, step := 0, hexOffset{1, 0}
			for d := range 6 {
				buf := t.rgb[dir]
				hh := h
				for k := 1; k <= 2; k++ {
					o := hexOffset{step.dx * k, step.dy * k}
					p, m := t.at3(r+o.dy, c+o.dx, 0), t.at3(r-o.dy, c-o.dx, 0)
					g := 2*buf[t.at3(r, c, 1)] - buf[p+1] - buf[m+1]
					colour[hh][d] = g + buf[p+hh] + buf[m+hh]
					if d > 1 {
						e := buf[p+1] - buf[m+1] - buf[p+hh] + buf[m+hh]
						diff[d] += float32(e*e) + float32(g*g)
					}
					hh ^= 2
				}
				if d > 1 && d&1 == 1 && diff[d-1] < diff[d] { //nolint:gosec // d is past 1
					colour[0][d], colour[2][d] = colour[0][d-1], colour[2][d-1]
				}
				if d < 2 || d&1 == 1 {
					buf[t.at3(r, c, 0)] = clip1(colour[0][d] / 2)
					buf[t.at3(r, c, 2)] = clip1(colour[2][d] / 2)
					dir++
				}
				step = hexOffset{step.dy, step.dx}
				h ^= 2
			}
		}
	}
}

// redBlue interpolates red at each blue pixel and blue at each red one,
// in each direction.
func (t *xtransTile) redBlue(x *xtransImage, span image.Rectangle) {
	top, left, mrow, mcol := span.Min.Y, span.Min.X, span.Max.Y, span.Max.X
	for row := top + 3; row < mrow-3; row++ {
		for col := left + 3; col < mcol-3; col++ {
			f := 2 - x.colour(row, col)
			if f == 1 {
				continue
			}
			r, cc := row-top, col-left
			near, far := hexOffset{1, 0}, hexOffset{0, 3}
			nearIsColumn := false
			if (row-x.hexes.sgrow)%3 != 0 {
				near, far, nearIsColumn = hexOffset{0, 1}, hexOffset{3, 0}, true
			}
			for d := range xtransDirs {
				buf := t.rgb[d]
				g0 := buf[t.at3(r, cc, 1)]
				gAt := func(o hexOffset) float32 { return buf[t.at3(r+o.dy, cc+o.dx, 1)] }
				neg := func(o hexOffset) hexOffset { return hexOffset{-o.dx, -o.dy} }
				forced := d > 1 || (d&1 == 1) == nearIsColumn
				i := far
				if forced || absf(g0-gAt(near))+absf(g0-gAt(neg(near))) < 2*(absf(g0-gAt(far))+absf(g0-gAt(neg(far)))) {
					i = near
				}
				p, m := t.at3(r+i.dy, cc+i.dx, 0), t.at3(r-i.dy, cc-i.dx, 0)
				buf[t.at3(r, cc, f)] = clip1((buf[p+f] + buf[m+f] + 2*g0 - buf[p+1] - buf[m+1]) / 2)
			}
		}
	}
}

func absf(v float32) float32 { return max(v, -v) }

// blocks interpolates red and blue at the green pixels of 2x2 blocks of
// green, in each direction.
func (t *xtransTile) blocks(x *xtransImage, span image.Rectangle) {
	top, left, mrow, mcol := span.Min.Y, span.Min.X, span.Max.Y, span.Max.X
	for row := top + 2; row < mrow-2; row++ {
		if (row-x.hexes.sgrow)%3 == 0 {
			continue
		}
		for col := left + 2; col < mcol-2; col++ {
			if (col-x.hexes.sgcol)%3 == 0 {
				continue
			}
			hex := &x.hexes.hex[row%3][col%3]
			r, c := row-top, col-left
			for d := range xtransDirs {
				buf := t.rgb[d]
				a, b := hex[2*d], hex[2*d+1]
				pa, pb := t.at3(r+a.dy, c+a.dx, 0), t.at3(r+b.dy, c+b.dx, 0)
				g0 := buf[t.at3(r, c, 1)]
				if a.dx+b.dx != 0 || a.dy+b.dy != 0 {
					g := float32(3*g0) - 2*buf[pa+1] - buf[pb+1]
					for _, k := range []int{0, 2} {
						buf[t.at3(r, c, k)] = clip1((g + 2*buf[pa+k] + buf[pb+k]) / 3)
					}
					continue
				}
				g := 2*g0 - buf[pa+1] - buf[pb+1]
				for _, k := range []int{0, 2} {
					buf[t.at3(r, c, k)] = clip1((g + buf[pa+k] + buf[pb+k]) / 2)
				}
			}
		}
	}
}

// homogeneity takes each direction's RGB to CIELab, its second
// derivatives along the direction, and counts at each pixel the
// neighbours of each direction whose derivative is within eight times
// the least of all directions.
func (t *xtransTile) homogeneity(mrow, mcol int) {
	steps := [xtransDirs]hexOffset{{1, 0}, {0, 1}, {1, 1}, {-1, 1}}
	for d := range xtransDirs {
		for row := 2; row < mrow-2; row++ {
			for col := 2; col < mcol-2; col++ {
				i := t.at3(row, col, 0)
				t.cielab(t.rgb[d][i:i+3], t.lab[i:i+3])
			}
		}
		s := steps[d]
		for row := 3; row < mrow-3; row++ {
			for col := 3; col < mcol-3; col++ {
				o, p, m := t.at3(row, col, 0), t.at3(row+s.dy, col+s.dx, 0), t.at3(row-s.dy, col-s.dx, 0)
				g := 2*t.lab[o] - t.lab[p] - t.lab[m]
				a := 2*t.lab[o+1] - t.lab[p+1] - t.lab[m+1] + g*500/232
				b := 2*t.lab[o+2] - t.lab[p+2] - t.lab[m+2] - g*500/580
				t.drv[d][row*t.side+col] = float32(g*g) + float32(a*a) + float32(b*b)
			}
		}
	}
	for d := range xtransDirs {
		clear(t.homo[d])
	}
	for row := 4; row < mrow-4; row++ {
		for col := 4; col < mcol-4; col++ {
			i := row*t.side + col
			tr := t.drv[0][i]
			for d := 1; d < xtransDirs; d++ {
				tr = min(tr, t.drv[d][i])
			}
			tr *= 8
			for d := range xtransDirs {
				n := uint8(0)
				for v := -1; v <= 1; v++ {
					for h := -1; h <= 1; h++ {
						if t.drv[d][i+v*t.side+h] <= tr {
							n++
						}
					}
				}
				t.homo[d][i] = n
			}
		}
	}
}

// cielabSteps are the steps of 0..1 cielabTable samples, as LibRaw's
// cbrt table does.
const cielabSteps = 0xffff

// cielabTable is CIELab's cube root (linear near black) at each of
// cielabSteps steps of 0..1.
var cielabTable = sync.OnceValue(func() []float32 {
	t := make([]float32, cielabSteps+1)
	for i := range t {
		v := float64(i) / cielabSteps
		if v > 0.008856 {
			t[i] = float32(gomath.Cbrt(v))
		} else {
			t[i] = float32(float64(7.787*v) + 16.0/116)
		}
	}
	return t
})

// cielab is camera RGB rgb in CIELab, as LibRaw's cielab takes it: to
// XYZ, each relative to D50's white and clipped to 0..1, through
// cielabTable.
func (t *xtransTile) cielab(rgb, lab []float32) {
	xyz := t.toXYZ.apply([3]float64{float64(rgb[0]), float64(rgb[1]), float64(rgb[2])})
	var f [3]float64
	table := cielabTable()
	for k := range 3 {
		f[k] = float64(table[int(min(max(xyz[k]/pcsWhite[k], 0), 1)*cielabSteps)])
	}
	lab[0] = float32(float64(116*f[1]) - 16)
	lab[1] = float32(500 * (f[0] - f[1]))
	lab[2] = float32(200 * (f[1] - f[2]))
}
