package buffer

import "github.com/stubbedev/lys/lib/render"

const maxRegionRects = 4

// Region is a bounded set of rects covering what was added, possibly
// more: disjoint rects stay apart unless the box around them is hardly
// bigger, so two thin bars at a window's far edges do not cost the
// window between them. The zero value is empty.
type Region struct {
	rects [maxRegionRects]render.Rect
	n     int
}

// RegionOf is the region covering r.
func RegionOf(r render.Rect) Region {
	var g Region
	g.Add(r)
	return g
}

// Rects is the region's rects, valid until the next change.
func (g *Region) Rects() []render.Rect { return g.rects[:g.n] }

// Empty reports whether the region covers nothing.
func (g *Region) Empty() bool { return g.n == 0 }

// Clear empties the region.
func (g *Region) Clear() { g.n = 0 }

// Area is the pixels of the region's rects.
func (g *Region) Area() int {
	total := 0
	for _, r := range g.Rects() {
		total += rectArea(r)
	}
	return total
}

// Add covers r too, merging it with any rect worth merging, cutting
// out of it what a rect it crosses but is not worth merging with holds,
// and at the bound merging with whichever grows least: two bands that
// cross at a window's corner cover their pixels, not the window.
func (g *Region) Add(r render.Rect) {
	if r.Empty() {
		return
	}
	for i := 0; i < g.n; {
		if worthMerging(g.rects[i], r) {
			r = r.Union(g.rects[i])
			g.Remove(i)
			i = 0
			continue
		}
		i++
	}
	var bufs [2][4 * maxRegionRects]render.Rect
	pieces, spare := append(bufs[0][:0], r), bufs[1][:0]
	for _, o := range g.Rects() {
		cut := spare[:0]
		for _, piece := range pieces {
			cut = piece.AppendSubtract(cut, o)
		}
		pieces, spare = cut, pieces
	}
	for _, piece := range pieces {
		g.place(piece)
	}
}

// place adds r, which crosses no rect of the region, as a rect of its
// own, or at the bound merged with whichever grows least.
func (g *Region) place(r render.Rect) {
	if g.n == maxRegionRects {
		at := 0
		for i := 1; i < g.n; i++ {
			if rectArea(g.rects[i].Union(r)) < rectArea(g.rects[at].Union(r)) {
				at = i
			}
		}
		r = r.Union(g.rects[at])
		g.Remove(at)
	}
	g.rects[g.n] = r
	g.n++
}

// AddRegion covers o too.
func (g *Region) AddRegion(o *Region) {
	for _, r := range o.Rects() {
		g.Add(r)
	}
}

// Clip drops what lies outside bounds.
func (g *Region) Clip(bounds render.Rect) {
	n := 0
	for _, r := range g.Rects() {
		if r = r.Intersect(bounds); !r.Empty() {
			g.rects[n] = r
			n++
		}
	}
	g.n = n
}

// Remove drops the i-th of Rects, moving the last into its place.
func (g *Region) Remove(i int) {
	g.n--
	g.rects[i] = g.rects[g.n]
}

func rectArea(r render.Rect) int { return r.W * r.H }

func worthMerging(a, b render.Rect) bool {
	return rectArea(a.Union(b)) <= 2*(rectArea(a)+rectArea(b))
}
