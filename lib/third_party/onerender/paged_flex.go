package onerender

import (
	"math"
	"sort"
)

// Row flex containers in paged media (CSS Flexbox 1 section 12, CSS
// Fragmentation 3 section 4): the items of a flex line break on their own.
// Items that end before the end of a page stay on it; a monolithic item that
// would be cut by the page end starts the next page instead, and the line
// grows by what it was pushed down. Content below the line moves down with it.

// pageFlexLine is a flex line of a row flex container that holds several items.
type pageFlexLine struct {
	cont  *Fragment
	y0    float64 // strip offset of the container's top
	items []*Fragment
	// top and bottom bound the items' margin boxes in the strip.
	top, bottom float64
}

func newFlexLine(cont *Fragment, y0 float64, items []*Fragment) pageFlexLine {
	l := pageFlexLine{cont: cont, y0: y0, items: items, top: math.Inf(1), bottom: math.Inf(-1)}
	for _, c := range items {
		l.top = math.Min(l.top, y0+c.Y-math.Max(0, boxMargin(c, cont.W, EdgeTop)))
		l.bottom = math.Max(l.bottom, y0+c.Y+c.H+math.Max(0, boxMargin(c, cont.W, EdgeBottom)))
	}
	return l
}

// flexStraddle finds the flex line a page that shows the strip from start to
// limit ends inside of, when some item of it ends before limit and another
// either starts below it or is a monolithic one that it would cut. It
// returns the items to push, none when the others just start the next page.
func (fr *Fragmenter) flexStraddle(start, limit float64) (*pageFlexLine, []*Fragment) {
	k := sort.Search(len(fr.pageFlexLines), func(i int) bool { return fr.pageFlexLines[i].top >= limit-fragEps }) - 1
	for ; k >= 0 && fr.lineReach[k] > limit+fragEps; k-- {
		l := &fr.pageFlexLines[k]
		if l.top >= limit-fragEps || l.bottom <= limit+fragEps {
			continue
		}
		fits, late := false, false
		var strad []*Fragment
		for _, c := range l.items {
			top := l.y0 + c.Y
			bot := top + c.H
			switch {
			case bot <= limit+fragEps && top >= start-fragEps:
				fits = true
			case top >= limit-fragEps:
				late = true
			case top < limit-fragEps && bot > limit+fragEps && top > start+fragEps && isMonolithicIn(c, FragmentPages):
				strad = append(strad, c)
			}
		}
		if fits && (len(strad) > 0 || late) {
			return l, strad
		}
	}
	return nil, nil
}

// addForced adds a forced break at strip offset y.
func (fr *Fragmenter) addForced(y float64) {
	p := BreakPoint{End: y, Start: y, Forced: true}
	i := sort.Search(len(fr.points), func(i int) bool { return fr.points[i].End > y+fragEps })
	fr.points = append(fr.points, BreakPoint{})
	copy(fr.points[i+1:], fr.points[i:])
	fr.points[i] = p
	fr.index()
}

// pushFlexItems returns the strip with the items strad of line l moved to
// strip offset at, and the room they take added to the line, nil when the
// container is not found. Fragments of the old strip are shared, never
// changed: only the boxes on the path from the root to the line are copied.
func pushFlexItems(strip *Fragment, l *pageFlexLine, strad []*Fragment, at float64, maxDepth int) *Fragment {
	type step struct {
		f      *Fragment
		parent int // index into steps
		idx    int // position among the parent's children
		depth  int
	}
	steps := []step{{strip, -1, 0, 0}}
	found, budget := -1, 1<<20
	for i := 0; i < len(steps) && found < 0 && budget > 0; i++ {
		for j, c := range steps[i].f.Children {
			budget--
			if c == l.cont {
				steps = append(steps, step{c, i, j, steps[i].depth + 1})
				found = len(steps) - 1
				break
			}
			if c.Kind == FragBox && len(c.Children) > 0 && steps[i].depth < maxDepth {
				steps = append(steps, step{c, i, j, steps[i].depth + 1})
			}
		}
	}
	if found < 0 {
		if strip == l.cont {
			found = 0
		} else {
			return nil
		}
	}
	if len(strad) == 0 {
		return strip
	}
	mb := func(c *Fragment) float64 { return math.Max(0, boxMargin(c, l.cont.W, EdgeBottom)) }
	isStrad := func(c *Fragment) bool {
		for _, s := range strad {
			if s == c {
				return true
			}
		}
		return false
	}
	oldEnd, newEnd := l.bottom, l.bottom
	for _, c := range strad {
		newEnd = math.Max(newEnd, at+c.H+mb(c))
	}
	grow := newEnd - oldEnd
	copyOf := func(c *Fragment) *Fragment {
		p := new(Fragment)
		*p = *c
		c.shared = true
		p.kids, p.reachOK, p.ovfOK, p.ownKids = nil, false, false, false
		return p
	}
	// The container: straddling items start at the break; items below it that
	// sit at the end of the line move with the end; what follows the line
	// moves down by what the line grew.
	cont := copyOf(l.cont)
	cont.Children = make([]*Fragment, len(l.cont.Children))
	lineEnd := oldEnd - l.y0
	for i, c := range l.cont.Children {
		switch {
		case isStrad(c):
			n := copyOf(c)
			n.Y = at - l.y0
			c = n
		case grow > 0 && !l.hasItem(c) && c.Y >= lineEnd-fragEps && !(c.Box != nil && c.Box.OutOfFlow):
			n := copyOf(c)
			n.Y += grow
			c = n
		}
		cont.Children[i] = c
		if c != l.cont.Children[i] {
			c.parent = cont
		}
	}
	cont.H += grow
	cont.contH += grow
	child, old := cont, l.cont
	for s := found; steps[s].parent >= 0; s = steps[s].parent {
		par := steps[steps[s].parent].f
		n := copyOf(par)
		n.Children = make([]*Fragment, len(par.Children))
		copy(n.Children, par.Children)
		n.Children[steps[s].idx] = child
		child.parent = n
		if grow > 0 {
			for j, c := range par.Children {
				if j != steps[s].idx && c.Y >= old.Y+old.H-fragEps && !(c.Box != nil && c.Box.OutOfFlow) && c.Kind != FragText {
					m := copyOf(c)
					m.Y += grow
					m.parent = n
					n.Children[j] = m
				}
			}
			n.H += grow
			n.contH += grow
		}
		old, child = par, n
	}
	return child
}

func (l *pageFlexLine) hasItem(c *Fragment) bool {
	for _, it := range l.items {
		if it == c {
			return true
		}
	}
	return false
}
