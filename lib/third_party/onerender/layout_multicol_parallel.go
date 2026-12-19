package onerender

import (
	"math"
	"sort"
)

// Parallel flows (CSS Flexbox 1 section 12; CSS Fragmentation 3 sections 4
// and 5): the lines of a wrapping column flex container run side by side
// along the block axis, and each breaks on its own. A line's item that a
// column end would cut and that cannot break there starts the next column,
// and the items after it follow, so one line may end a column earlier than
// its neighbour and fill what its pieces leave.
//
// The strip of a multi-column container is cut at the same places for
// everything in it, so a flex container with several lines is laid out anew
// in the strip: each line is cut apart from the others, with the same rules
// as any block flow, and the pieces are set one column after the other along
// the strip, so that the cuts of the whole strip fall between them.

// maxParallelLines bounds the lines of a container that is cut line by line.
const maxParallelLines = 256

// parallelFlows rewrites the wrapping column flex containers that are direct
// children of a multi-column strip whose columns h tall are filled in turn.
func (c *layoutCtx) parallelFlows(root *Fragment, h float64) {
	if h < 1 || math.IsInf(h, 0) || math.IsNaN(h) {
		return
	}
	for i := 0; i < len(root.Children); i++ {
		f := root.Children[i]
		if f.Kind != FragBox || f.Box == nil || !wrapsColumnFlex(f) || f.padT != 0 || f.capT != 0 || f.Y < 0 {
			continue
		}
		nf, delta := c.cutFlexLines(root, f, h)
		if nf == nil {
			continue
		}
		kids := make([]*Fragment, len(root.Children))
		copy(kids, root.Children)
		kids[i] = nf
		if delta != 0 {
			for j := i + 1; j < len(kids); j++ {
				k := kids[j]
				if k.Kind == FragBox && k.Box != nil && (absLike(k.Box.Style) || k.Y < f.Y) {
					continue
				}
				kc := new(Fragment)
				*kc = *k
				k.shared = true
				kc.kids = nil
				kc.Y += delta
				kc.settleRel()
				kids[j] = kc
			}
			root.H += delta
			root.contH = math.Max(0, root.contH+delta)
		}
		root.Children = kids
		nf.parent = root
	}
}

// wrapsColumnFlex reports whether f is a flex container whose items run
// down the block axis in lines that wrap.
func wrapsColumnFlex(f *Fragment) bool {
	return isColumnFlex(f) && f.Box.Style.Flex.Wrap != FlexWrapNowrap
}

// cutFlexLines cuts the lines of the flex container f apart and returns a copy of it
// whose items are the pieces of every line, one column after the other, and
// how much taller the container has become. It returns nil when f has fewer
// than two lines or the lines are not told apart by where they sit.
func (c *layoutCtx) cutFlexLines(root, f *Fragment, h float64) (*Fragment, float64) {
	var items, rest []*Fragment
	for _, k := range f.Children {
		if k.Kind == FragBox && k.Box != nil && isInFlowBlock(k) && k.Box.Style.Float == FloatNone {
			items = append(items, k)
		} else {
			rest = append(rest, k)
		}
	}
	if len(items) < 2 {
		return nil, 0
	}
	// Lines are told apart by where they start across the container.
	sorted := append([]*Fragment(nil), items...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].X != sorted[j].X {
			return sorted[i].X < sorted[j].X
		}
		return sorted[i].Y < sorted[j].Y
	})
	var lines [][]*Fragment
	for _, it := range sorted {
		if n := len(lines); n > 0 && math.Abs(lines[n-1][0].X-it.X) < fragEps {
			lines[n-1] = append(lines[n-1], it)
			continue
		}
		if len(lines) >= maxParallelLines {
			return nil, 0
		}
		lines = append(lines, []*Fragment{it})
	}
	if len(lines) < 2 {
		return nil, 0
	}
	first := h - math.Mod(f.Y, h)
	if first < 1 {
		first = h
	}
	size := func(i int) float64 {
		if i == 0 {
			return first
		}
		return h
	}
	depth := c.lim.MaxBoxDepth
	type piece struct {
		kids []*Fragment
		end  float64
	}
	var flows [][]piece
	n := 0
	forced := false
	for _, ln := range lines {
		// The line is cut as the only child of a block that has the
		// container's height, so the room it leaves at its end is a place to
		// cut like any other.
		lr := new(Fragment)
		*lr = *f
		lr.kids = nil
		lr.Y, lr.X = 0, 0
		lr.Children = ln
		w := new(Fragment)
		*w = *root
		w.kids = nil
		w.H, w.contH = f.H, f.H
		w.Children = []*Fragment{lr}
		fr := CollectBreaks(w, FragmentColumns, depth)
		fr.collectFloats(w, depth)
		fr.preferPoints = true
		// Items taller than the container run on into the columns that follow.
		if r := flowReachAbs(w, depth, false); r > fr.length {
			fr.length = r
		}
		cuts, cur := fr.SliceConsumed(size, maxFragmentainers)
		kids := applyCuts(cur.root, cuts, size, depth, true)
		ps := make([]piece, len(cuts))
		for k := range cuts {
			forced = forced || cuts[k].Forced
			ps[k].end = cuts[k].End - cuts[k].Start
			for _, cf := range kids[k] {
				ps[k].kids = append(ps[k].kids, cf.Children...)
				ps[k].end = math.Max(ps[k].end, cf.H)
			}
		}
		flows = append(flows, ps)
		n = max(n, len(ps))
		if n > 4096 {
			return nil, 0
		}
	}
	// The windows follow one another along the strip: the first has what is
	// left of the column f starts in, the rest are whole columns. The last
	// holds as much as its tallest line.
	last := 0.0
	for _, ps := range flows {
		if len(ps) == n {
			last = math.Max(last, ps[n-1].end)
		}
	}
	total := last
	if n > 1 {
		total = first + float64(float64(n-2)*h) + math.Max(last, 0)
	}
	nf := new(Fragment)
	*nf = *f
	f.shared = true
	nf.kids = nil
	nf.parFlows = true
	nf.Children = nil
	for _, ps := range flows {
		for k, p := range ps {
			off := 0.0
			if k > 0 {
				off = first + float64(float64(k-1)*h)
			}
			for _, ch := range p.kids {
				cc := new(Fragment)
				*cc = *ch
				cc.kids = nil
				cc.Y += off
				cc.cutPre = true
				cc.parent = nf
				nf.Children = append(nf.Children, cc)
			}
		}
	}
	for _, r := range rest {
		r.parent = nf
		nf.Children = append(nf.Children, r)
	}
	if f.Box.Style.Height.Kind != LengthAuto && total > f.H {
		// A container with a height of its own grows around items that a break
		// pushed on.
		if forced {
			// A forced break consumes what is left of the column rather than
			// pushing content, so it adds nothing to the container.
			total = f.H
		}
	}
	delta := total - f.H
	nf.H = total
	nf.contH = math.Max(0, nf.contH+delta)
	return nf, delta
}
