package render

import "bytes"

// differenceTile is the side, in device pixels, of the tiles
// Differences compares and reports.
const differenceTile = 32

// Differences appends to dst rects of device pixels, within region,
// that cover every pixel at which l and other differ: the tiles of
// differenceTile pixels a side holding one, merged along each band of
// tiles and down the bands. A cross-fade between the two changes only
// those pixels, so a frame of it owes no other. It reports false, with
// dst as it was, for a recording's layers, whose pixels a player holds.
func (l *Layer) Differences(other *Layer, region Rect, dst []Rect) ([]Rect, bool) {
	if l.cv.rec != nil || other.cv.rec != nil {
		return dst, false
	}
	r := region.Intersect(l.cv.Rect()).Intersect(other.cv.Rect())
	first := len(dst)
	for ty := r.Y; ty < r.Y+r.H; ty += differenceTile {
		th := min(differenceTile, r.Y+r.H-ty)
		band := len(dst)
		for tx := r.X; tx < r.X+r.W; tx += differenceTile {
			tile := Rect{X: tx, Y: ty, W: min(differenceTile, r.X+r.W-tx), H: th}
			if !l.differsIn(other, tile) {
				continue
			}
			if n := len(dst); n > band && dst[n-1].X+dst[n-1].W == tx {
				dst[n-1].W += tile.W
				continue
			}
			dst = append(dst, tile)
		}
		dst = extendDown(dst, first, band)
	}
	return dst, true
}

// extendDown merges each rect of dst from band on into the rect of
// dst[first:band] that spans the same columns and ends where it
// starts, dropping it.
func extendDown(dst []Rect, first, band int) []Rect {
	kept := band
	for _, b := range dst[band:] {
		merged := false
		for i := first; i < band; i++ {
			if a := &dst[i]; a.X == b.X && a.W == b.W && a.Y+a.H == b.Y {
				a.H += b.H
				merged = true
				break
			}
		}
		if !merged {
			dst[kept] = b
			kept++
		}
	}
	return dst[:kept]
}

// differsIn reports whether l and other differ at a pixel of tile.
func (l *Layer) differsIn(other *Layer, tile Rect) bool {
	for y := tile.Y; y < tile.Y+tile.H; y++ {
		if !bytes.Equal(l.cv.row(tile.X, y, tile.W), other.cv.row(tile.X, y, tile.W)) {
			return true
		}
	}
	return false
}
