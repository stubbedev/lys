package onerender

import "math"

// Per-item fragmentation of flex lines.
//
// The strip fragmenter cuts a whole strip at one offset per fragmentainer.
// The items of a row flex line sit side by side, though, and each breaks at
// its own opportunities (CSS Flexbox 1 section 12: "each flex item is
// fragmented independently"). Before a fragmentainer is cut, the line that
// its end falls through is made to agree: every item that continues past the
// end has the content after its own best break moved down to the end of the
// fragmentainer, which grows the item, the line and what is around them. The
// strip then has the same cut in every item.

// flexLineHit is a flex line that a fragmentainer's end falls inside.
type flexLineHit struct {
	// path holds the child indexes from the strip root to the flex
	// container.
	path []int
	// first and last bound the items of the line among the container's
	// children, in child order: the indexes of the line's items.
	items []int
}

// findFlexLine looks for a row flex line of several items whose items run
// through strip offset limit, outermost first. It looks no deeper than
// maxDepth and reports false when none is found.
func findFlexLine(root *Fragment, limit float64, maxDepth int) (flexLineHit, bool) {
	type frame struct {
		f    *Fragment
		top  float64
		path []int
	}
	stack := []frame{{root, 0, nil}}
	visited := 0
	for len(stack) > 0 && visited < 1<<16 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		visited++
		f := cur.f
		if len(cur.path) >= maxDepth {
			continue
		}
		if fx := flexRowOf(f); fx != nil && len(f.Children) > 1 {
			var blocks []*Fragment
			idx := map[*Fragment]int{}
			for i, c := range f.Children {
				if isInFlowBlock(c) {
					blocks = append(blocks, c)
					idx[c] = i
				}
			}
			for _, u := range blockUnits(blocks, FragmentPages, true, fx, false, false) {
				if len(u.frags) < 2 {
					continue
				}
				lo, hi := math.Inf(1), math.Inf(-1)
				avoid := false
				for _, c := range u.frags {
					lo = math.Min(lo, cur.top+c.Y)
					hi = math.Max(hi, cur.top+c.Y+c.H)
					avoid = avoid || isAvoidInside(c, FragmentColumns)
				}
				if avoid || lo >= limit-fragEps || hi <= limit+fragEps {
					continue
				}
				h := flexLineHit{path: cur.path}
				for _, c := range u.frags {
					h.items = append(h.items, idx[c])
				}
				return h, true
			}
		}
		for i := len(f.Children) - 1; i >= 0; i-- {
			c := f.Children[i]
			if c.Kind != FragBox || c.Box == nil || c.Box.OutOfFlow || isMonolithicIn(c, FragmentColumns) {
				continue
			}
			ct := cur.top + c.Y
			if ct >= limit-fragEps || ct+c.H <= limit+fragEps {
				continue
			}
			p := make([]int, len(cur.path)+1)
			copy(p, cur.path)
			p[len(cur.path)] = i
			stack = append(stack, frame{c, ct, p})
		}
	}
	return flexLineHit{}, false
}

// pushDown returns a copy of f, whose top is at strip offset top, with the
// content from strip offset y on moved down by d: the boxes that start below
// y move, those that hold y grow and open a gap there, and what ends above
// it stays. Absolutely positioned boxes keep their offsets.
func pushDown(f *Fragment, top, y, d float64, maxDepth int) *Fragment {
	g := new(Fragment)
	*g = *f
	f.shared = true
	g.H += d
	g.contH += d
	if len(f.Children) == 0 {
		return g
	}
	kids := make([]*Fragment, len(f.Children))
	copy(kids, f.Children)
	for i, c := range kids {
		if c.Kind == FragBox && c.Box != nil && absLike(c.Box.Style) {
			continue
		}
		ct := top + c.Y
		switch {
		case ct >= y-fragEps:
			cc := new(Fragment)
			*cc = *c
			c.shared = true
			cc.Y += d
			kids[i] = cc
		case maxDepth > 0 && c.Kind == FragBox && c.Box != nil && !c.Box.OutOfFlow && ct+c.H > y+fragEps && !isMonolithicIn(c, FragmentColumns):
			kids[i] = pushDown(c, ct, y, d, maxDepth-1)
			kids[i].parent = nil
		}
	}
	g.Children = kids
	for _, k := range kids {
		k.parent = g
	}
	return g
}

// alignFlexLine moves the content of the items of the line h at the end of a
// fragmentainer, which is at strip offset limit and holds the content from
// offset start, so that every item breaks there. It returns the new strip
// root and whether anything moved.
func alignFlexLine(root *Fragment, h flexLineHit, start, limit float64, maxDepth int) (*Fragment, bool) {
	// Walk down to the container.
	chain := make([]*Fragment, 0, len(h.path)+1)
	tops := make([]float64, 0, len(h.path)+1)
	f, top := root, 0.0
	chain, tops = append(chain, f), append(tops, top)
	for _, i := range h.path {
		f = f.Children[i]
		top += f.Y
		chain, tops = append(chain, f), append(tops, top)
	}
	oldBottom := math.Inf(-1)
	for _, i := range h.items {
		c := f.Children[i]
		oldBottom = math.Max(oldBottom, top+c.Y+c.H+math.Max(0, boxMargin(c, f.W, EdgeBottom)))
	}
	type move struct{ at, d float64 }
	moves := make(map[int]move)
	pushLine := false
	for _, i := range h.items {
		c := f.Children[i]
		ct := top + c.Y
		if ct+c.H <= limit+fragEps {
			continue // ends before the end of the fragmentainer
		}
		if ct >= limit-fragEps {
			continue
		}
		fr := collectBreaks(c, FragmentColumns, maxDepth, nil, WritingModeHorizontalTb, nil)
		s := math.Max(start-ct, 0)
		if fr.length <= limit-ct+fragEps {
			continue
		}
		cut, next, done, _ := fr.nextRaw(s, limit-ct-s, false, -1)
		if done || cut.Forced || cut.Overflow {
			if cut.Forced || cut.Overflow {
				// The item has no break to use here. When it starts in this
				// fragmentainer, below content of its own container, the whole
				// line starts the next fragmentainer instead; otherwise the
				// line is left to the strip's own breaks.
				if !cut.Forced && ct > start+fragEps && heldByMonolith(c, ct, limit) && lineHasPredecessor(f, h.items, top) {
					pushLine = true
					break
				}
				return nil, false
			}
			continue
		}
		if d := limit - ct - next; d > fragEps {
			moves[i] = move{ct + next, d}
		}
	}
	if pushLine {
		return pushFlexLine(chain, tops, h, limit)
	}
	if len(moves) == 0 {
		return nil, false
	}
	items := make(map[int]bool, len(h.items))
	for _, i := range h.items {
		items[i] = true
	}
	// The items with their content moved, and how far the line grows.
	repl := make(map[int]*Fragment, len(h.items))
	newBottom := oldBottom
	for _, i := range h.items {
		c := f.Children[i]
		if m, ok := moves[i]; ok {
			c = pushDown(c, top+c.Y, m.at, m.d, maxDepth)
			repl[i] = c
		}
		newBottom = math.Max(newBottom, top+c.Y+c.H+math.Max(0, boxMargin(c, f.W, EdgeBottom)))
	}
	g := newBottom - oldBottom
	// Items that filled the line stretch with it.
	for _, i := range h.items {
		if _, ok := moves[i]; ok {
			c := repl[i]
			if e := top + c.Y + c.H; g > fragEps && e+math.Max(0, boxMargin(c, f.W, EdgeBottom)) < newBottom-fragEps && c.Box.Style.Height.Kind == LengthAuto && c.Box.Style.Margin[EdgeTop].Kind != LengthAuto {
				cc := new(Fragment)
				*cc = *c
				cc.H += newBottom - (e + math.Max(0, boxMargin(c, f.W, EdgeBottom)))
				cc.contH = cc.H
				repl[i] = cc
			}
			continue
		}
		c := f.Children[i]
		if math.Abs(top+c.Y+c.H+math.Max(0, boxMargin(c, f.W, EdgeBottom))-oldBottom) < fragEps && c.Box.Style.Height.Kind == LengthAuto && g > fragEps {
			cc := new(Fragment)
			*cc = *c
			c.shared = true
			cc.H += g
			cc.contH += g
			repl[i] = cc
		}
	}
	// Rebuild from the container up: each box grows by g and what follows the
	// line moves down by g, up to the first box with a block size of its own.
	var below *Fragment
	grow := g
	for lvl := len(chain) - 1; lvl >= 0; lvl-- {
		old := chain[lvl]
		nc := new(Fragment)
		*nc = *old
		old.shared = true
		kids := make([]*Fragment, len(old.Children))
		copy(kids, old.Children)
		if lvl == len(chain)-1 {
			for i, r := range repl {
				kids[i] = r
			}
		} else {
			kids[h.path[lvl]] = below
		}
		stop := lvl > 0 && old.Box != nil && setBlockSize(old)
		if grow > 0 && !stop {
			nc.H += grow
			nc.contH += grow
			for j, c := range kids {
				if lvl == len(chain)-1 && items[j] {
					continue
				}
				if lvl < len(chain)-1 && j <= h.path[lvl] {
					continue
				}
				if c.Kind == FragBox && c.Box != nil && absLike(c.Box.Style) {
					continue
				}
				if tops[lvl]+c.Y >= oldBottom-fragEps {
					cc := new(Fragment)
					*cc = *c
					c.shared = true
					cc.Y += grow
					kids[j] = cc
				}
			}
		} else if stop {
			grow = 0
		}
		nc.Children = kids
		for _, k := range kids {
			k.parent = nc
		}
		below = nc
	}
	return below, true
}

// lineHasPredecessor reports whether the container f has an in-flow child
// above the line made of items, which is where a break before the line can
// fall (CSS Fragmentation 3 section 4.1: class A break between lines).
func lineHasPredecessor(f *Fragment, items []int, top float64) bool {
	in := make(map[int]bool, len(items))
	lineTop := math.Inf(1)
	for _, i := range items {
		in[i] = true
		lineTop = math.Min(lineTop, f.Children[i].Y)
	}
	for i, c := range f.Children {
		if !in[i] && isInFlowBlock(c) && c.Y+c.H <= lineTop+fragEps {
			return true
		}
	}
	return false
}

// pushFlexLine moves the line h down so that it starts at strip offset limit,
// the start of the next fragmentainer, as a break before the line does: the
// container grows by the distance and what follows it moves down with it.
func pushFlexLine(chain []*Fragment, tops []float64, h flexLineHit, limit float64) (*Fragment, bool) {
	f := chain[len(chain)-1]
	top := tops[len(tops)-1]
	lineTop := math.Inf(1)
	for _, i := range h.items {
		lineTop = math.Min(lineTop, top+f.Children[i].Y)
	}
	d := limit - lineTop
	if d <= fragEps {
		return nil, false
	}
	items := make(map[int]bool, len(h.items))
	for _, i := range h.items {
		items[i] = true
	}
	oldBottom := math.Inf(-1)
	for _, i := range h.items {
		c := f.Children[i]
		oldBottom = math.Max(oldBottom, top+c.Y+c.H+math.Max(0, boxMargin(c, f.W, EdgeBottom)))
	}
	var below *Fragment
	grow := d
	for lvl := len(chain) - 1; lvl >= 0; lvl-- {
		old := chain[lvl]
		nc := new(Fragment)
		*nc = *old
		old.shared = true
		kids := make([]*Fragment, len(old.Children))
		copy(kids, old.Children)
		if lvl < len(chain)-1 {
			kids[h.path[lvl]] = below
		}
		stop := lvl > 0 && old.Box != nil && setBlockSize(old)
		if grow > 0 && !stop {
			nc.H += grow
			nc.contH += grow
		} else if stop {
			grow = 0
		}
		for j, c := range kids {
			move := false
			if lvl == len(chain)-1 {
				move = items[j] || (c.Kind == FragBox && c.Box != nil && isInFlowBlock(c) && tops[lvl]+c.Y >= oldBottom-fragEps)
			} else {
				move = j > h.path[lvl] && tops[lvl]+c.Y >= oldBottom-fragEps
			}
			if !move || (c.Kind == FragBox && c.Box != nil && absLike(c.Box.Style)) {
				continue
			}
			by := grow
			if lvl == len(chain)-1 && items[j] {
				by = d
			}
			if by == 0 {
				continue
			}
			cc := new(Fragment)
			*cc = *c
			c.shared = true
			cc.Y += by
			kids[j] = cc
		}
		nc.Children = kids
		for _, k := range kids {
			k.parent = nc
		}
		below = nc
	}
	return below, true
}

// heldByMonolith reports whether the item c, at strip offset ct, has a child
// that no break can split and that runs across the strip offset limit: the
// item cannot end its fragment before that child, so it has to start later.
func heldByMonolith(c *Fragment, ct, limit float64) bool {
	for _, k := range c.Children {
		if k.Kind != FragBox || k.Box == nil || k.Box.OutOfFlow {
			continue
		}
		if ct+k.Y < limit-fragEps && ct+k.Y+k.H > limit+fragEps && isMonolithicIn(k, FragmentColumns) {
			return true
		}
	}
	return false
}
