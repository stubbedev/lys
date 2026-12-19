package onerender

import (
	"math"
	"sort"
)

// Axis indices of a grid: columns run along the inline axis, rows along the
// block axis.
const (
	gCol = 0
	gRow = 1
)

// gTrack is one grid track while it is sized.
type gTrack struct {
	min, max GridBreadth
	// kinds and fixed values after resolving percentages against the
	// container size of the pass.
	minK, maxK   gKind
	minPx, maxPx float64
	fitPx        float64 // fit-content argument, +Inf when none or unresolved
	fr           float64
	base, limit  float64
	infGrowable  bool
	planned      float64
	collapsed    bool
	// ghost marks a track an auto-fit repetition leaves empty in a grid
	// lanes container: it is sized like the others, then collapses.
	ghost     bool
	size, pos float64 // final size, and offset from the content edge
}

// gKind classifies a sizing function once percentages are resolved.
type gKind uint8

const (
	kFixed gKind = iota
	kAuto
	kMinC
	kMaxC
	kFit
	kFlex
)

// gridAxis is the track structure of one axis.
type gridAxis struct {
	explicit int // tracks of the explicit grid
	offset   int // implicit tracks before the explicit grid
	tplLen   int // tracks the template itself defines
	tpl      []GridTrackSize
	auto     []GridTrackSize
	names    map[string][]int // line numbers (1-based, explicit grid) by name
	tracks   []gTrack
	gapL     Length
	gap      float64
	// auto-fit collapse: the tracks produced by the auto repeat.
	autoFit            bool
	autoStart, autoLen int
	// endLine is where the last explicit line of an imposed axis lies when the
	// subgrid's edge extras push it before the start of the last track; the
	// track itself is then zero sized (CSS Grid 2 section 9).
	endLine    float64
	hasEndLine bool
	// forceReps, when positive, is the number of repetitions of the auto
	// repeat, instead of what fits (grid lanes with intrinsic tracks).
	forceReps int
}

// gItem is a grid item.
type gItem struct {
	box *Box
	st  *Style
	// pos is the first track index in each axis once placed; span the number
	// of tracks. def marks a definite position in that axis (before
	// placement completes).
	pos  [2]int
	span [2]int
	def  [2]bool
	// contributions per axis: minimum, min-content and max-content, outer.
	minC, minContent, maxContent [2]float64
	// autoMin marks an axis in which the item's minimum size is the automatic
	// one, which a fixed maximum track size caps.
	autoMin [2]bool
	// extra is what the item adds to a size of its content in an axis: its
	// borders, padding and margins.
	extra [2]float64
	order int
	idx   int
	// sub is the item's own run when it is a subgrid in an axis.
	sub *gridRun
	// subAx marks the axes in which the item is a subgrid, and late that its
	// run waits for the column sizes before it can be set up.
	subAx [2]bool
	late  bool
	// orth marks a subgrid whose writing mode runs along the other physical
	// axes than its parent's: its columns then share the parent's rows and
	// its rows the parent's columns (CSS Grid 2 section 9; Writing Modes 4
	// section 7.3). subAx stays indexed by the parent's axes.
	orth bool
	// results
	frag *Fragment
	shim float64 // baseline shim (start side, or end side for last baseline)
	// shimEnd is set for a box of the other writing mode in a vertical grid
	// that shares a first baseline: it hangs on the baseline by its end margin
	// edge and its start margin does not count.
	shimEnd bool
	// cdir is 1 or 2 when the item of the other writing mode is aligned by a
	// baseline along the rows' perpendicular axis (justify-self: baseline) with
	// blocks stacking rightward or leftward, and cshim how far that moves it
	// from the side the blocks start at.
	cdir  int
	cshim float64
	// cjoin marks an item of the container's own writing mode that took the
	// end of its margin box as the baseline of an island group (cdir is 1).
	cjoin bool
	// jbase is the baseline offset of an island item from the side its blocks
	// start at, kept to settle a group once the widths of its members are known.
	jbase float64
	// cbase is 1 or 2 when the item's own align-content is a first or last
	// baseline: it then joins the baseline group of its row, and cpad is the
	// padding added on the block-start (first) or block-end (last) side of its
	// content so that the baselines line up while the box stays where its
	// align-self puts it.
	cbase int
	cpad  float64
}

// availInfo describes the space an axis has when auto repeats are counted.
type availInfo struct {
	def      bool
	size     float64
	hasMax   bool
	max      float64
	hasMin   bool
	min      float64
	pctBasis float64
}

// gridGapPx resolves a gap against the axis size when it is definite.
func gridGapPx(l Length, basis float64, def bool) float64 {
	if l.Kind == LengthAuto || l.Kind == LengthNone {
		return 0
	}
	if l.HasPercent() && !def {
		// A percentage of an indefinite size counts as zero; a px part stays.
		basis = 0
	}
	v := l.Resolve(basis)
	if v < 0 || math.IsNaN(v) {
		return 0
	}
	return v
}

// breadthPx resolves a fixed breadth.
func breadthPx(b GridBreadth, basis float64, def bool) (float64, bool) {
	if b.Kind != GridLength {
		return 0, false
	}
	l := b.Len
	if l.HasPercent() && !def {
		return 0, false
	}
	v := l.Resolve(basis)
	if v < 0 || math.IsNaN(v) {
		v = 0
	}
	return v, true
}

// repeatTrackPx is the size a track counts for when auto repeats are fitted
// (CSS Grid 2 section 7.2.3.2): its maximum when that is a length, else its
// minimum.
func repeatTrackPx(t GridTrackSize, basis float64, def bool) float64 {
	mx, okx := breadthPx(t.Max, basis, def)
	mn, okn := breadthPx(t.Min, basis, def)
	switch {
	case okx && okn:
		return math.Max(mx, mn)
	case okx:
		return mx
	case okn:
		return mn
	}
	return 0
}

// expandTemplate turns a track list into the tracks of the explicit grid and
// the names of their lines, repeating auto-fill and auto-fit by the number
// of repetitions that fit the available space.
func (ax *gridAxis) expandTemplate(tpl *GridTemplate, areaCount int, av availInfo) {
	ax.names = map[string][]int{}
	ax.tpl = nil
	ax.autoFit = false
	addName := func(line int, names []string) {
		for _, n := range names {
			l := ax.names[n]
			if len(l) == 0 || l[len(l)-1] != line {
				ax.names[n] = append(l, line)
			}
		}
	}
	if tpl.Subgrid {
		// A subgrid without a parent track list behaves as none; the
		// imposed case goes through expandSub.
		return
	}
	// Repetitions of the auto repeat.
	reps := 1
	for _, p := range tpl.Parts {
		if p.Repeat != GridRepeatAutoFill && p.Repeat != GridRepeatAutoFit {
			continue
		}
		gap := gridGapPx(ax.gapL, av.pctBasis, av.def)
		fixedSum, fixedN := 0.0, 0
		for _, q := range tpl.Parts {
			if q.Repeat == GridRepeatAutoFill || q.Repeat == GridRepeatAutoFit {
				continue
			}
			n := 1
			if q.Repeat == GridRepeatCount {
				n = q.Count
			}
			for _, t := range q.Tracks {
				fixedSum += float64(float64(n) * repeatTrackPx(t, av.pctBasis, av.def))
				fixedN += n
			}
		}
		unit, k := 0.0, len(p.Tracks)
		for _, t := range p.Tracks {
			// Each repeated track counts for at least 1px (CSS Grid 2
			// section 7.2.3.2), so zero-sized tracks do not repeat forever.
			unit += math.Max(1, repeatTrackPx(t, av.pctBasis, av.def))
		}
		per := unit + float64(float64(k)*gap)
		space := math.Inf(1)
		useMin := false
		switch {
		case av.def:
			space = av.size
		case av.hasMax:
			space = av.max
		case av.hasMin:
			space, useMin = av.min, true
		}
		if math.IsInf(space, 1) {
			reps = 1
			break
		}
		// fixedSum + reps*unit + (fixedN + reps*k - 1)*gap <= space
		avail := space + gap - fixedSum - float64(float64(fixedN)*gap)
		if per <= 1e-9 {
			reps = maxGridTracks
			break
		}
		if useMin {
			reps = int(math.Ceil(avail/per - 1e-9))
		} else {
			reps = int(math.Floor(avail/per + 1e-9))
		}
		if reps < 1 {
			reps = 1
		}
		break
	}
	if ax.forceReps > 0 {
		reps = ax.forceReps
	}
	if reps*1 > maxGridTracks {
		reps = maxGridTracks
	}
	line := 1
	for _, p := range tpl.Parts {
		switch p.Repeat {
		case GridRepeatNone, GridRepeatCount:
			n := 1
			if p.Repeat == GridRepeatCount {
				n = p.Count
			}
			if len(p.Tracks) == 0 {
				for _, nm := range p.Names {
					addName(line, nm)
				}
				continue
			}
			for r := 0; r < n; r++ {
				for j, t := range p.Tracks {
					addName(line, p.Names[j])
					ax.tpl = append(ax.tpl, t)
					line++
					if len(ax.tpl) >= maxGridTracks {
						goto done
					}
				}
				addName(line, p.Names[len(p.Tracks)])
			}
		default:
			ax.autoStart = len(ax.tpl)
			ax.autoFit = p.Repeat == GridRepeatAutoFit
			for r := 0; r < reps; r++ {
				for j, t := range p.Tracks {
					addName(line, p.Names[j])
					ax.tpl = append(ax.tpl, t)
					line++
					if len(ax.tpl) >= maxGridTracks {
						goto done
					}
				}
				addName(line, p.Names[len(p.Tracks)])
			}
			ax.autoLen = len(ax.tpl) - ax.autoStart
		}
	}
done:
	ax.tplLen = len(ax.tpl)
	ax.explicit = ax.tplLen
	if areaCount > ax.explicit {
		ax.explicit = areaCount
	}
}

// lineNamed returns the n-th line with a name, counting from the start for
// positive n and from the end for negative n; lines outside the explicit
// grid count as having every name (CSS Grid 2 section 8.3).
func (ax *gridAxis) lineNamed(name string, n int) int {
	list := ax.names[name]
	if n > 0 {
		if n <= len(list) {
			return list[n-1]
		}
		return ax.explicit + 1 + (n - len(list))
	}
	m := -n
	if m <= len(list) {
		return list[len(list)-m]
	}
	return 1 - (m - len(list))
}

// spanNamed finds the line a span with a name ends at, counting n named lines
// from line from in direction dir.
func (ax *gridAxis) spanNamed(name string, n, from, dir int) int {
	list := ax.names[name]
	k := 0
	if dir > 0 {
		for _, l := range list {
			if l > from {
				k++
				if k == n {
					return l
				}
			}
		}
		return maxInt(from, ax.explicit+1) + (n - k)
	}
	for i := len(list) - 1; i >= 0; i-- {
		if list[i] < from {
			k++
			if k == n {
				return list[i]
			}
		}
	}
	if from > 1 {
		from = 1
	}
	return from - (n - k)
}

// resolvePlacement turns the start and end line values of an axis into a
// start line (numbered from the explicit grid, 1-based, possibly below 1), a
// span and whether the position is definite (CSS Grid 2 sections 8.3 to
// 8.5).
func (ax *gridAxis) resolvePlacement(s, e GridLine) (line, span int, def bool) {
	type edge struct {
		kind int // 0 auto, 1 line, 2 span
		v    int
		name string
	}
	conv := func(l GridLine, isEnd bool) edge {
		switch l.Kind {
		case GridLineNumber:
			if l.Name == "" {
				if l.Num > 0 {
					return edge{kind: 1, v: l.Num}
				}
				return edge{kind: 1, v: ax.explicit + 2 + l.Num}
			}
			return edge{kind: 1, v: ax.lineNamed(l.Name, l.Num)}
		case GridLineName:
			suffix := "-start"
			if isEnd {
				suffix = "-end"
			}
			if list := ax.names[l.Name+suffix]; len(list) > 0 {
				return edge{kind: 1, v: list[0]}
			}
			return edge{kind: 1, v: ax.lineNamed(l.Name, 1)}
		case GridLineSpan:
			return edge{kind: 2, v: l.Num, name: l.Name}
		}
		return edge{}
	}
	a, b := conv(s, false), conv(e, true)
	clamp := func(v int) int {
		if v > maxGridTracks {
			return maxGridTracks
		}
		if v < -maxGridTracks {
			return -maxGridTracks
		}
		return v
	}
	switch {
	case a.kind == 1 && b.kind == 1:
		x, y := clamp(a.v), clamp(b.v)
		if y < x {
			x, y = y, x
		}
		if y == x {
			y = x + 1
		}
		return x, y - x, true
	case a.kind == 1 && b.kind == 2:
		x := clamp(a.v)
		if b.name != "" {
			y := ax.spanNamed(b.name, b.v, x, 1)
			return x, maxInt(1, clamp(y)-x), true
		}
		return x, b.v, true
	case a.kind == 1:
		return clamp(a.v), 1, true
	case a.kind == 2 && b.kind == 1:
		y := clamp(b.v)
		if a.name != "" {
			x := ax.spanNamed(a.name, a.v, y, -1)
			return clamp(x), maxInt(1, y-clamp(x)), true
		}
		return y - a.v, a.v, true
	case a.kind == 2:
		return 0, a.v, false
	case b.kind == 1:
		y := clamp(b.v)
		return y - 1, 1, true
	case b.kind == 2:
		return 0, b.v, false
	}
	return 0, 1, false
}

// gOcc records which cells of the grid items occupy, by major-axis row.
type gOcc struct {
	rows [][]uint64
}

func (o *gOcc) taken(g, f, gs, fs int) bool {
	for r := g; r < g+gs && r < len(o.rows); r++ {
		row := o.rows[r]
		for c := f; c < f+fs; c++ {
			w := c >> 6
			if w >= len(row) {
				break
			}
			if row[w]&(1<<(uint(c)&63)) != 0 {
				return true
			}
		}
	}
	return false
}

func (o *gOcc) set(g, f, gs, fs int) {
	for r := g; r < g+gs; r++ {
		for len(o.rows) <= r {
			o.rows = append(o.rows, nil)
		}
		for c := f; c < f+fs; c++ {
			w := c >> 6
			for len(o.rows[r]) <= w {
				o.rows[r] = append(o.rows[r], 0)
			}
			o.rows[r][w] |= 1 << (uint(c) & 63)
		}
	}
}

// placeItems runs the auto-placement algorithm (CSS Grid 2 section 8.5) over
// items in order-modified document order, fixing pos and span of each and
// the track counts of both axes.
func (g *gridRun) placeItems(items []*gItem) {
	st := g.st
	fa := gCol
	if st.Grid.FlowColumn {
		fa = gRow
	}
	ga := 1 - fa
	dense := st.Grid.Dense
	// Resolve what the style says.
	for _, it := range items {
		gs := &it.st.Grid
		var l, sp int
		var d bool
		l, sp, d = g.ax[gCol].resolvePlacement(gs.ColStart, gs.ColEnd)
		it.pos[gCol], it.span[gCol], it.def[gCol] = l, sp, d
		l, sp, d = g.ax[gRow].resolvePlacement(gs.RowStart, gs.RowEnd)
		it.pos[gRow], it.span[gRow], it.def[gRow] = l, sp, d
	}
	// A subgrid has no implicit tracks of its own beyond the ones it shares:
	// an item placed on a line outside it takes the nearest track, before
	// auto-placement counts it as in a different row or column.
	for a := 0; a < 2; a++ {
		n := g.ax[a].explicit
		if !g.imposed(a) || n < 1 {
			continue
		}
		for _, it := range items {
			if !it.def[a] {
				continue
			}
			// Both lines are clamped; an item left without a track takes the
			// nearest one.
			start := min(max(it.pos[a], 1), n+1)
			end := min(max(it.pos[a]+it.span[a], 1), n+1)
			if end <= start {
				start = min(start, n)
				end = start + 1
			}
			it.pos[a], it.span[a] = start, end-start
		}
	}
	// Lines below the explicit grid make implicit tracks before it.
	for a := 0; a < 2; a++ {
		minLine := 1
		for _, it := range items {
			// A subgrid has no tracks before its first line: an item placed
			// there takes the first track.
			if it.def[a] && it.pos[a] < minLine && !g.imposed(a) {
				minLine = it.pos[a]
			}
		}
		if minLine < 1-maxGridTracks {
			minLine = 1 - maxGridTracks
		}
		g.ax[a].offset = 1 - minLine
		for _, it := range items {
			if it.def[a] {
				it.pos[a] = it.pos[a] - minLine
				if it.pos[a] < 0 {
					it.pos[a] = 0
				}
			}
		}
	}
	// The extent of the implicit grid along the fill axis.
	fExt := g.ax[fa].offset + g.ax[fa].explicit
	for _, it := range items {
		if it.def[fa] {
			if e := it.pos[fa] + it.span[fa]; e > fExt {
				fExt = e
			}
		} else if it.span[fa] > fExt {
			fExt = it.span[fa]
		}
	}
	if fExt > maxGridTracks {
		fExt = maxGridTracks
	}
	var occ gOcc
	steps := 0
	const maxSteps = 40_000_000
	place := func(it *gItem) {
		occ.set(it.pos[ga], it.pos[fa], it.span[ga], it.span[fa])
	}
	// Step 1: both axes definite.
	for _, it := range items {
		if it.def[fa] && it.def[ga] {
			place(it)
		}
	}
	// Step 2: definite along the grow axis only.
	rowCur := map[int]int{}
	for _, it := range items {
		if it.def[ga] && !it.def[fa] {
			f := 0
			if !dense {
				f = rowCur[it.pos[ga]]
			}
			for steps < maxSteps && occ.taken(it.pos[ga], f, it.span[ga], it.span[fa]) {
				f++
				steps++
			}
			it.pos[fa], it.def[fa] = f, true
			if f+it.span[fa] > fExt && f+it.span[fa] <= maxGridTracks {
				fExt = f + it.span[fa]
			}
			rowCur[it.pos[ga]] = f + it.span[fa]
			place(it)
		}
	}
	// Step 4: the rest, with the auto-placement cursor.
	cf, cg := 0, 0
	for _, it := range items {
		if it.def[ga] {
			continue
		}
		if it.def[fa] {
			if dense {
				cg = 0
			} else {
				if it.pos[fa] < cf {
					cg++
				}
				cf = it.pos[fa]
			}
			for steps < maxSteps && cg < maxGridTracks && occ.taken(cg, it.pos[fa], it.span[ga], it.span[fa]) {
				cg++
				steps++
			}
			it.pos[ga] = cg
			if dense {
				cf = it.pos[fa]
			}
			it.def[ga] = true
			place(it)
			continue
		}
		if dense {
			cf, cg = 0, 0
		}
		for steps < maxSteps && cg < maxGridTracks {
			for cf+it.span[fa] <= fExt && occ.taken(cg, cf, it.span[ga], it.span[fa]) {
				cf++
				steps++
			}
			if cf+it.span[fa] <= fExt || it.span[fa] > fExt && cf == 0 {
				break
			}
			cg++
			cf = 0
			steps++
		}
		if cg >= maxGridTracks || steps >= maxSteps {
			cg = maxGridTracks - 1
		}
		it.pos[fa], it.pos[ga] = cf, cg
		it.def[fa], it.def[ga] = true, true
		place(it)
	}
	// Track counts.
	for a := 0; a < 2; a++ {
		n := g.ax[a].offset + g.ax[a].explicit
		for _, it := range items {
			// A subgrid never grows beyond the tracks it spans.
			if e := it.pos[a] + it.span[a]; e > n && !g.imposed(a) {
				n = e
			}
		}
		if n > maxGridTracks {
			n = maxGridTracks
		}
		g.ax[a].tracks = make([]gTrack, n)
	}
	for _, it := range items {
		for a := 0; a < 2; a++ {
			if it.pos[a] >= len(g.ax[a].tracks) {
				it.pos[a] = len(g.ax[a].tracks) - 1
			}
			if it.pos[a]+it.span[a] > len(g.ax[a].tracks) {
				it.span[a] = len(g.ax[a].tracks) - it.pos[a]
			}
		}
	}
}

// buildTracks fills the track definitions of both axes once the number of
// tracks is known, and collapses empty tracks of an auto-fit repeat.
func (g *gridRun) buildTracks(items []*gItem) {
	for a := 0; a < 2; a++ {
		ax := &g.ax[a]
		auto := ax.auto
		if len(auto) == 0 {
			auto = []GridTrackSize{{}}
		}
		for i := range ax.tracks {
			idx := i - ax.offset
			var ts GridTrackSize
			switch {
			case idx >= 0 && idx < ax.tplLen:
				ts = ax.tpl[idx]
			case idx >= ax.tplLen:
				ts = auto[(idx-ax.tplLen)%len(auto)]
			default:
				ts = auto[((len(auto)-(-idx)%len(auto))%len(auto)+len(auto))%len(auto)]
			}
			ax.tracks[i] = gTrack{min: ts.Min, max: ts.Max}
		}
		if ax.autoFit && ax.autoLen > 0 {
			used := make([]bool, len(ax.tracks))
			for _, it := range items {
				for t := it.pos[a]; t < it.pos[a]+it.span[a] && t < len(used); t++ {
					used[t] = true
				}
			}
			for i := 0; i < ax.autoLen; i++ {
				t := ax.offset + ax.autoStart + i
				if t < len(ax.tracks) && !used[t] {
					ax.tracks[t].collapsed = true
					ax.tracks[t].min = GridBreadth{Kind: GridLength, Len: PxLength(0)}
					ax.tracks[t].max = ax.tracks[t].min
				}
			}
		}
	}
}

// sortItemsByOrder sorts items by the order property, keeping document order
// among equal values.
func sortItemsByOrder(items []*gItem) {
	needs := false
	for _, it := range items {
		if it.order != 0 {
			needs = true
			break
		}
	}
	if !needs {
		return
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].order < items[j].order })
}
