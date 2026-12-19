package onerender

import (
	"math"
	"strings"
)

// snapType is a scroll container's scroll-snap-type: the axes that snap and
// whether the container must rest on a snap position.
type snapType struct {
	x, y      bool
	mandatory bool
}

func parseSnapType(v string) snapType {
	var t snapType
	f := strings.Fields(asciiLower(v))
	if len(f) == 0 {
		return t
	}
	switch f[0] {
	case "x", "inline":
		t.x = true
	case "y", "block":
		t.y = true
	case "both":
		t.x, t.y = true, true
	}
	t.mandatory = len(f) > 1 && f[1] == "mandatory"
	return t
}

// snapAlign is the scroll-snap-align of an element on each axis.
type snapAlign struct{ x, y string }

func parseSnapAlign(v string) snapAlign {
	f := strings.Fields(asciiLower(v))
	ok := func(s string) string {
		switch s {
		case "start", "center", "end":
			return s
		}
		return ""
	}
	switch len(f) {
	case 1:
		a := ok(f[0])
		return snapAlign{x: a, y: a}
	case 2:
		// block axis first, then inline (horizontal writing: y then x)
		return snapAlign{y: ok(f[0]), x: ok(f[1])}
	}
	return snapAlign{}
}

// snapTypeOf reads the snap type that governs a scroll container. The
// viewport takes the root element's value, or the body's when the root has
// none, as it does overflow (CSS Scroll Snap 1 section 3).
func (p *Page) snapTypeOf(id NodeID) snapType {
	read := func(n NodeID) snapType {
		v, _ := p.computedValue(n, "", "scroll-snap-type")
		return parseSnapType(v)
	}
	t := read(id)
	if id == p.tree.root && !t.x && !t.y {
		for ch := p.tree.nodes[id].first; ch != NoNode; ch = p.tree.nodes[ch].next {
			if p.tree.nodes[ch].tag == "body" {
				return read(ch)
			}
		}
	}
	return t
}

// snapPositions lists the scroll offsets at which the snap areas of a scroll
// container align with its snapport on each axis, clamped to the scroll
// range (CSS Scroll Snap 1 section 5).
func (p *Page) snapPositions(id NodeID, f *Fragment, t snapType) (xs, ys []float64) {
	sd := f.scr
	var port Rect
	if id == p.tree.root {
		port = Rect{sd.cx, sd.cy, sd.cw, sd.ch}
	} else {
		cr, ok := p.BoundingClientRect(id)
		if !ok {
			return
		}
		port = Rect{cr.X + sd.cx, cr.Y + sd.cy, sd.cw, sd.ch}
	}
	pt, pr, pb, pl := p.scrollEdges(id, "scroll-padding", port.W)
	ox, oy := p.scrollOf(id, sd)
	tree := p.tree
	stack := []NodeID{}
	for ch := tree.nodes[id].first; ch != NoNode; ch = tree.nodes[ch].next {
		stack = append(stack, ch)
	}
	// reverse so areas come out in document order
	for i, j := 0, len(stack)-1; i < j; i, j = i+1, j-1 {
		stack[i], stack[j] = stack[j], stack[i]
	}
	visited := 0
	for len(stack) > 0 && visited < 100000 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		visited++
		if !tree.valid(n) || tree.nodes[n].kind != NodeElement || tree.nodes[n].synth {
			continue
		}
		if v, _ := p.computedValue(n, "", "scroll-snap-align"); v != "" && v != "none" {
			al := parseSnapAlign(v)
			if r, ok := p.BoundingClientRect(n); ok {
				mt, mr, mb, ml := p.scrollEdges(n, "scroll-margin", 0)
				if t.x && al.x != "" {
					l, rt := r.X-ml, r.X+r.W+mr
					switch al.x {
					case "start":
						xs = append(xs, ox+l-(port.X+pl))
					case "end":
						xs = append(xs, ox+rt-(port.X+port.W-pr))
					default:
						xs = append(xs, ox+float64((l+rt)/2)-(port.X+pl+float64((port.W-pl-pr)/2)))
					}
				}
				if t.y && al.y != "" {
					tp, bt := r.Y-mt, r.Y+r.H+mb
					switch al.y {
					case "start":
						ys = append(ys, oy+tp-(port.Y+pt))
					case "end":
						ys = append(ys, oy+bt-(port.Y+port.H-pb))
					default:
						ys = append(ys, oy+float64((tp+bt)/2)-(port.Y+pt+float64((port.H-pt-pb)/2)))
					}
				}
			}
		}
		// the areas of a nested scroll container are its own
		if nf := p.boxFragment(n); nf != nil && nf.scr != nil {
			continue
		}
		var kids []NodeID
		for ch := tree.nodes[n].first; ch != NoNode; ch = tree.nodes[ch].next {
			kids = append(kids, ch)
		}
		for i := len(kids) - 1; i >= 0; i-- {
			stack = append(stack, kids[i])
		}
	}
	for i := range xs {
		xs[i] = sd.clampX(xs[i])
	}
	for i := range ys {
		ys[i] = sd.clampY(ys[i])
	}
	return
}

// snapPick chooses the snap position a scroll ends on. A directional scroll
// (a key press) takes the position closest to where it would have ended
// among those ahead of where it began; any other scroll takes the closest of
// all. A container that does not require snapping (proximity) only snaps
// when a position is near: within a third of the snapport (an implementation choice,
// as the specification leaves the distance to the user agent).
func snapPick(positions []float64, cur, from, size float64, directional, mandatory bool) (float64, bool) {
	best, bestD, found := cur, math.Inf(1), false
	for _, s := range positions {
		if directional {
			dir := cur - from
			if dir == 0 || (s-from)*dir <= 0 {
				continue
			}
		}
		if d := math.Abs(s - cur); d < bestD {
			best, bestD, found = s, d, true
		}
	}
	if !found || (!mandatory && bestD > size/3) {
		return cur, false
	}
	return best, true
}

// snapAfterScroll settles a scroller on a snap position after a scroll
// (CSS Scroll Snap 1 section 6). dx and dy are how far the scroll moved it;
// directional marks a scroll with a direction (a key press).
func (p *Page) snapAfterScroll(id NodeID, dx, dy float64, directional bool) {
	f := p.boxFragment(id)
	if f == nil || f.scr == nil {
		return
	}
	t := p.snapTypeOf(id)
	if !t.x && !t.y {
		return
	}
	sd := f.scr
	xs, ys := p.snapPositions(id, f, t)
	cx, cy := p.scrollOf(id, sd)
	nx, ny := cx, cy
	if t.x {
		if v, ok := snapPick(xs, cx, cx-dx, sd.cw, directional, t.mandatory); ok {
			nx = v
		}
	}
	if t.y {
		if v, ok := snapPick(ys, cy, cy-dy, sd.ch, directional, t.mandatory); ok {
			ny = v
		}
	}
	if nx != cx || ny != cy {
		p.scrollToRaw(id, nx, ny)
	}
}
