package onerender

import "math"

// sizeItem is an item as the track sizing algorithm sees it in one axis: the
// tracks it spans and its outer size contributions (CSS Grid 2 section 12.5).
type sizeItem struct {
	s, e                         int
	minC, minContent, maxContent float64
	flex                         bool
	autoMin                      bool
	extra                        float64
	hasExtra                     bool
}

// Sizing modes: the grid container is sized to a definite size, or under a
// min-content or max-content constraint.
const (
	sizeDefinite = iota
	sizeMinContent
	sizeMaxContent
)

// trackSolver sizes the tracks of one axis.
type trackSolver struct {
	tracks []gTrack
	gap    float64
}

// resolveKinds classifies each track's sizing functions once the basis for
// percentages is known. A percentage with no basis behaves as auto
// (CSS Grid 2 section 7.2.1).
func (ts *trackSolver) resolveKinds(basis float64, def bool) {
	for i := range ts.tracks {
		t := &ts.tracks[i]
		t.fitPx = math.Inf(1)
		t.fr = 0
		t.minK, t.minPx = classify(t.min, basis, def)
		t.maxK, t.maxPx = classify(t.max, basis, def)
		if t.max.Kind == GridFitContent {
			t.maxK = kFit
			if v, ok := lengthPx(t.max.Len, basis, def); ok {
				t.fitPx = v
			}
		}
		if t.maxK == kFlex {
			t.fr = t.max.Fr
		}
		if t.minK == kFlex {
			t.minK = kAuto
		}
	}
}

func lengthPx(l Length, basis float64, def bool) (float64, bool) {
	if l.HasPercent() && !def {
		return 0, false
	}
	v := l.Resolve(basis)
	if math.IsNaN(v) || v < 0 {
		v = 0
	}
	return v, true
}

func classify(b GridBreadth, basis float64, def bool) (gKind, float64) {
	switch b.Kind {
	case GridLength:
		if v, ok := lengthPx(b.Len, basis, def); ok {
			return kFixed, v
		}
		return kAuto, 0
	case GridFlex:
		return kFlex, 0
	case GridMinContent:
		return kMinC, 0
	case GridMaxContent:
		return kMaxC, 0
	case GridFitContent:
		return kFit, 0
	}
	return kAuto, 0
}

func (t *gTrack) minIntrinsic() bool { return t.minK == kAuto || t.minK == kMinC || t.minK == kMaxC }
func (t *gTrack) maxIntrinsic() bool {
	return t.maxK == kAuto || t.maxK == kMinC || t.maxK == kMaxC || t.maxK == kFit
}

// gapBetween returns the gutter total inside the track range [s, e): the
// gaps between its non-collapsed tracks.
func (ts *trackSolver) gapSpan(s, e int) float64 {
	n := 0
	for i := s; i < e; i++ {
		if !ts.tracks[i].collapsed {
			n++
		}
	}
	if n <= 1 {
		return 0
	}
	return float64(n-1) * ts.gap
}

// total returns the sum of the track sizes and gutters between non-collapsed
// tracks.
func (ts *trackSolver) total() float64 {
	sum := 0.0
	n := 0
	for i := range ts.tracks {
		if ts.tracks[i].collapsed {
			continue
		}
		sum += ts.tracks[i].base
		n++
	}
	if n > 1 {
		sum += float64(float64(n-1) * ts.gap)
	}
	return sum
}

// initSizes sets base sizes and growth limits (section 12.4).
func (ts *trackSolver) initSizes() {
	for i := range ts.tracks {
		t := &ts.tracks[i]
		t.planned, t.infGrowable = 0, false
		switch t.minK {
		case kFixed:
			t.base = t.minPx
		default:
			t.base = 0
		}
		switch t.maxK {
		case kFixed:
			t.limit = t.maxPx
		default:
			t.limit = math.Inf(1)
		}
		if t.limit < t.base {
			t.limit = t.base
		}
	}
}

// solve runs the track sizing algorithm for one axis (section 12.3):
// avail is the space for the tracks when def, min and max bound the
// container's size in this axis when it is sized by its content.
func (ts *trackSolver) solve(items []sizeItem, avail float64, def bool, mode int, minSize, maxSize float64) {
	ts.initSizes()
	// Every item covers at least one track and only tracks that exist; an
	// item that does not is dropped, so no span can index outside the axis.
	kept := items[:0]
	for _, it := range items {
		if it.s >= 0 && it.e <= len(ts.tracks) && it.s < it.e {
			kept = append(kept, it)
		}
	}
	items = kept
	ts.intrinsic(items, mode)
	// Maximize tracks (section 12.6).
	space := avail
	spaceDef := def && mode == sizeDefinite
	maximize := func(space float64, definite bool) {
		switch {
		case mode == sizeMinContent:
			return
		case !definite || mode == sizeMaxContent:
			for i := range ts.tracks {
				t := &ts.tracks[i]
				if !math.IsInf(t.limit, 1) && t.limit > t.base {
					t.base = t.limit
				}
			}
		default:
			free := space - ts.total()
			if free > 0 {
				ts.waterFill(free)
			}
		}
	}
	maximize(space, spaceDef)
	// A max-height of the container does not cap the tracks: an item with
	// no minimum keeps the room its content wants and overflows the container.
	// Expand flexible tracks (section 12.7).
	ts.expandFlex(items, avail, def, mode, minSize, maxSize)
	// Growth limits are no longer needed: sizes are the base sizes.
}

// waterFill distributes free space equally to the base sizes of all tracks,
// freezing tracks at their growth limits.
func (ts *trackSolver) waterFill(free float64) {
	active := make([]int, 0, len(ts.tracks))
	for i := range ts.tracks {
		if !ts.tracks[i].collapsed {
			active = append(active, i)
		}
	}
	for iter := 0; iter < len(ts.tracks)+2 && free > 1e-9 && len(active) > 0; iter++ {
		share := free / float64(len(active))
		next := active[:0]
		used := 0.0
		for _, i := range active {
			t := &ts.tracks[i]
			room := t.limit - t.base
			if room <= share+1e-12 {
				if room > 0 {
					t.base += room
					used += room
				}
				continue
			}
			t.base += share
			used += share
			next = append(next, i)
		}
		free -= used
		active = next
	}
}

// intrinsic resolves intrinsic track sizes from the items (section 12.5).
func (ts *trackSolver) intrinsic(items []sizeItem, mode int) {
	// Items with a span of one in a track that is not flexible.
	for k := range items {
		items[k].flex = false
		for i := items[k].s; i < items[k].e; i++ {
			if ts.tracks[i].maxK == kFlex {
				items[k].flex = true
			}
		}
	}
	tr := ts.tracks
	for i := range tr {
		t := &tr[i]
		if t.maxK == kFlex || t.collapsed {
			continue
		}
		haveMax := false
		var maxMin, maxMax, maxMinC float64
		var minContribBase float64
		for k := range items {
			it := &items[k]
			if it.s != i || it.e != i+1 {
				continue
			}
			haveMax = true
			if it.minContent > maxMin {
				maxMin = it.minContent
			}
			if it.maxContent > maxMax {
				maxMax = it.maxContent
			}
			if it.minC > maxMinC {
				maxMinC = it.minC
			}
			v := it.minC
			if mode == sizeDefinite && it.autoMin {
				if t.maxK == kFixed {
					v = math.Min(v, t.maxPx+it.extra)
				}
			}
			if mode != sizeDefinite {
				lim := it.minContent
				if mode == sizeMaxContent {
					lim = it.minContent
				}
				if t.maxK == kFixed {
					lim = math.Min(lim, t.maxPx)
				} else if t.maxK == kFit {
					lim = math.Min(lim, t.fitPx)
				}
				mc := it.minC
				if it.autoMin && it.hasExtra && t.maxK == kFixed {
					// An automatic minimum is capped by a fixed maximum, the
					// item's own borders and padding stay (CSS Grid 2 section
					// 6.6).
					mc = math.Min(mc, t.maxPx+it.extra)
				}
				v = math.Max(lim, mc)
			}
			if v > minContribBase {
				minContribBase = v
			}
		}
		if !haveMax {
			continue
		}
		switch t.minK {
		case kMinC:
			t.base = maxMin
		case kMaxC:
			t.base = maxMax
		case kAuto:
			t.base = minContribBase
		}
		switch t.maxK {
		case kMinC:
			t.limit = maxMin
		case kMaxC, kAuto:
			t.limit = maxMax
		case kFit:
			t.limit = math.Min(maxMax, t.fitPx)
		}
		if t.limit < t.base {
			t.limit = t.base
		}
	}
	// Items spanning several tracks, by increasing span, that do not cross a
	// flexible track.
	maxSpan := 0
	for k := range items {
		if sp := items[k].e - items[k].s; sp > maxSpan && !items[k].flex {
			maxSpan = sp
		}
	}
	for sp := 2; sp <= maxSpan; sp++ {
		var group []*sizeItem
		for k := range items {
			if items[k].e-items[k].s == sp && !items[k].flex {
				group = append(group, &items[k])
			}
		}
		if len(group) > 0 {
			ts.spanStep(group, mode, false)
		}
	}
	// Items crossing flexible tracks, all together.
	var group []*sizeItem
	for k := range items {
		if items[k].flex {
			group = append(group, &items[k])
		}
	}
	if len(group) > 0 {
		ts.spanStep(group, mode, true)
	}
	for i := range tr {
		if math.IsInf(tr[i].limit, 1) {
			tr[i].limit = tr[i].base
		}
	}
}

// contribKind selects which of an item's contributions a step accommodates.
type contribKind uint8

const (
	cMin contribKind = iota
	cMinContent
	cMaxContent
	cLimitedMaxContent
)

func (ts *trackSolver) contribution(it *sizeItem, k contribKind, mode int) float64 {
	switch k {
	case cMin:
		if mode != sizeDefinite {
			if it.autoMin && ts.spansFlexSeveral(it) {
				// No automatic minimum: the item asks for nothing here.
				return 0
			}
			return math.Max(ts.limited(it, it.minContent), it.minC)
		}
		return ts.autoMinCapped(it)
	case cMinContent:
		return it.minContent
	case cMaxContent:
		return it.maxContent
	}
	return math.Max(ts.limited(it, it.maxContent), it.minC)
}

// autoMinCapped is the minimum contribution of an item. The content size
// suggestion of an automatic minimum size is capped by the fixed maximum of
// the tracks the item spans when they are all fixed (fit-content() is not); a specified size suggestion is not (CSS Grid 2
// section 6.6), so only items of auto size are marked.
func (ts *trackSolver) autoMinCapped(it *sizeItem) float64 {
	if !it.autoMin {
		return it.minC
	}
	if ts.spansFlexSeveral(it) {
		// An item that spans several tracks, one of them flexible, has an
		// automatic minimum size of zero (CSS Grid 2 section 6.6).
		return 0
	}
	sum := 0.0
	for i := it.s; i < it.e; i++ {
		t := &ts.tracks[i]
		if t.maxK != kFixed {
			return it.minC
		}
		sum += t.maxPx
	}
	return math.Min(it.minC, sum+ts.gapSpan(it.s, it.e)+it.extra)
}

// limited caps a contribution by the fixed maximums of the tracks the item
// spans, when all of them are fixed.
func (ts *trackSolver) limited(it *sizeItem, v float64) float64 {
	sum := 0.0
	for i := it.s; i < it.e; i++ {
		t := &ts.tracks[i]
		switch t.maxK {
		case kFixed:
			sum += t.maxPx
		case kFit:
			sum += t.fitPx
		default:
			return v
		}
	}
	sum += ts.gapSpan(it.s, it.e)
	return math.Min(v, sum)
}

// spanStep accommodates the items of one group (section 12.5, increase sizes
// to accommodate spanning items).
func (ts *trackSolver) spanStep(group []*sizeItem, mode int, flexOnly bool) {
	tr := ts.tracks
	// Intrinsic minimums.
	ts.distribute(group, func(t *gTrack) bool { return t.minIntrinsic() }, cMin, false, mode, flexOnly)
	// Content-based minimums.
	ts.distribute(group, func(t *gTrack) bool { return t.minK == kMinC || t.minK == kMaxC }, cMinContent, false, mode, flexOnly)
	// Max-content minimums.
	if mode == sizeMaxContent {
		ts.distribute(group, func(t *gTrack) bool { return t.minK == kAuto || t.minK == kMaxC }, cLimitedMaxContent, false, mode, flexOnly)
	}
	ts.distribute(group, func(t *gTrack) bool { return t.minK == kMaxC }, cMaxContent, false, mode, flexOnly)
	for i := range tr {
		if tr[i].limit < tr[i].base {
			tr[i].limit = tr[i].base
		}
	}
	if flexOnly {
		return
	}
	// Intrinsic maximums.
	ts.distribute(group, func(t *gTrack) bool { return t.maxIntrinsic() }, cMinContent, true, mode, false)
	for i := range tr {
		tr[i].infGrowable = tr[i].infGrowable || false
	}
	// Max-content maximums.
	ts.distribute(group, func(t *gTrack) bool { return t.maxK == kMaxC || t.maxK == kAuto || t.maxK == kFit }, cMaxContent, true, mode, false)
}

// distribute spreads the extra space the items need over the affected
// tracks (section 12.5.1).
func (ts *trackSolver) distribute(group []*sizeItem, affected func(*gTrack) bool, kind contribKind, limits bool, mode int, flexOnly bool) {
	tr := ts.tracks
	for i := range tr {
		tr[i].planned = 0
	}
	touched := false
	size := func(t *gTrack) float64 {
		if limits {
			if math.IsInf(t.limit, 1) {
				return t.base
			}
			return t.limit
		}
		return t.base
	}
	for _, it := range group {
		contrib := ts.contribution(it, kind, mode)
		var aff []int
		sum := 0.0
		for i := it.s; i < it.e; i++ {
			t := &tr[i]
			if t.collapsed {
				continue
			}
			sum += size(t)
			isAff := affected(t)
			if flexOnly {
				isAff = isAff && t.maxK == kFlex
			}
			if isAff {
				aff = append(aff, i)
			}
		}
		if len(aff) == 0 {
			continue
		}
		space := contrib - sum - ts.gapSpan(it.s, it.e)
		if space <= 0 {
			continue
		}
		inc := make(map[int]float64, len(aff))
		if flexOnly {
			fsum := 0.0
			for _, i := range aff {
				fsum += tr[i].fr
			}
			for _, i := range aff {
				if fsum >= 1 {
					inc[i] = space * tr[i].fr / fsum
				} else {
					inc[i] = float64(space*tr[i].fr) + space*(1-fsum)/float64(len(aff))
				}
			}
		} else {
			limit := func(i int) float64 {
				t := &tr[i]
				if !limits {
					l := t.limit
					if t.maxK == kFit {
						l = math.Min(l, t.fitPx)
					}
					return l - t.base
				}
				if !math.IsInf(t.limit, 1) && !t.infGrowable {
					return 0
				}
				if t.maxK == kFit {
					return math.Max(0, t.fitPx-size(t))
				}
				return math.Inf(1)
			}
			rem := ts.fill(aff, space, inc, limit)
			if rem > 1e-9 {
				// Beyond limits.
				var pick []int
				for _, i := range aff {
					t := &tr[i]
					switch {
					case !limits && (kind == cMin || kind == cMinContent) && t.maxIntrinsic():
						pick = append(pick, i)
					case !limits && (kind == cMaxContent || kind == cLimitedMaxContent) && (t.maxK == kMaxC || t.maxK == kAuto || t.maxK == kFit):
						pick = append(pick, i)
					case limits && t.maxIntrinsic() && t.maxK != kFit:
						pick = append(pick, i)
					}
				}
				if len(pick) == 0 && !limits {
					pick = aff
				}
				if len(pick) > 0 {
					share := rem / float64(len(pick))
					for _, i := range pick {
						inc[i] += share
					}
				}
			}
		}
		for i, v := range inc {
			if v > tr[i].planned {
				tr[i].planned = v
			}
			touched = true
		}
	}
	if !touched {
		return
	}
	for i := range tr {
		t := &tr[i]
		if t.planned <= 0 {
			continue
		}
		if limits {
			if math.IsInf(t.limit, 1) {
				t.limit = t.base + t.planned
				t.infGrowable = true
			} else {
				t.limit += t.planned
			}
		} else {
			t.base += t.planned
		}
		t.planned = 0
	}
}

// fill distributes space equally over the tracks up to their remaining room,
// adding to inc, and returns what is left.
func (ts *trackSolver) fill(idx []int, space float64, inc map[int]float64, room func(int) float64) float64 {
	active := append([]int(nil), idx...)
	rem := space
	for iter := 0; iter < len(idx)+2 && rem > 1e-9 && len(active) > 0; iter++ {
		share := rem / float64(len(active))
		next := active[:0]
		used := 0.0
		for _, i := range active {
			r := room(i) - inc[i]
			if r <= share+1e-12 {
				if r > 0 {
					inc[i] += r
					used += r
				}
				continue
			}
			inc[i] += share
			used += share
			next = append(next, i)
		}
		rem -= used
		active = next
	}
	return rem
}

// findFr finds the size of an fr for the tracks [s, e) filling space
// (section 12.7.1).
func (ts *trackSolver) findFr(s, e int, space float64) float64 {
	tr := ts.tracks
	n := 0
	for i := s; i < e; i++ {
		if !tr[i].collapsed {
			n++
		}
	}
	left := space
	if n > 1 {
		left -= float64(float64(n-1) * ts.gap)
	}
	flexSum := 0.0
	inflex := make([]bool, e-s)
	for i := s; i < e; i++ {
		if tr[i].collapsed {
			continue
		}
		if tr[i].maxK == kFlex {
			flexSum += tr[i].fr
		} else {
			left -= tr[i].base
		}
	}
	for iter := 0; iter <= e-s; iter++ {
		sum := flexSum
		if sum < 1 {
			sum = 1
		}
		hyp := left / sum
		if left <= 0 {
			hyp = 0
		}
		changed := false
		for i := s; i < e; i++ {
			t := &tr[i]
			if t.collapsed || t.maxK != kFlex || inflex[i-s] {
				continue
			}
			if t.base > hyp*t.fr {
				inflex[i-s] = true
				left -= t.base
				flexSum -= t.fr
				changed = true
			}
		}
		if !changed {
			return hyp
		}
	}
	return 0
}

// expandFlex sizes flexible tracks (section 12.7).
func (ts *trackSolver) expandFlex(items []sizeItem, avail float64, def bool, mode int, minSize, maxSize float64) {
	tr := ts.tracks
	hasFlex := false
	for i := range tr {
		if tr[i].maxK == kFlex && !tr[i].collapsed {
			hasFlex = true
		}
	}
	if !hasFlex {
		return
	}
	apply := func(fr float64) {
		for i := range tr {
			t := &tr[i]
			if t.maxK == kFlex && !t.collapsed {
				if v := fr * t.fr; v > t.base {
					t.base = v
				}
			}
		}
	}
	base := make([]float64, len(tr))
	for i := range tr {
		base[i] = tr[i].base
	}
	if mode == sizeMinContent {
		return
	}
	if def && mode == sizeDefinite {
		apply(ts.findFr(0, len(tr), avail))
		return
	}
	// Indefinite space.
	fr := 0.0
	for i := range tr {
		t := &tr[i]
		if t.maxK != kFlex || t.collapsed {
			continue
		}
		v := t.base
		if t.fr > 1 {
			v = t.base / t.fr
		}
		if v > fr {
			fr = v
		}
	}
	for k := range items {
		it := &items[k]
		if !it.flex {
			continue
		}
		if v := ts.findFr(it.s, it.e, it.maxContent); v > fr {
			fr = v
		}
	}
	apply(fr)
	if mode == sizeDefinite {
		total := ts.total()
		if total < minSize || total > maxSize {
			target := minSize
			if total > maxSize {
				target = maxSize
			}
			for i := range tr {
				tr[i].base = base[i]
			}
			apply(ts.findFr(0, len(tr), target))
		}
	}
}

// stretchAuto grows tracks with an auto maximum into the free space
// (section 12.8).
func (ts *trackSolver) stretchAuto(avail float64) {
	tr := ts.tracks
	free := avail - ts.total()
	if free <= 1e-9 {
		return
	}
	var idx []int
	for i := range tr {
		if tr[i].maxK == kAuto && !tr[i].collapsed {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return
	}
	share := free / float64(len(idx))
	for _, i := range idx {
		tr[i].base += share
	}
}

// spansFlexSeveral reports whether an item spans more than one track and one
// of them is flexible.
func (ts *trackSolver) spansFlexSeveral(it *sizeItem) bool {
	if it.e-it.s < 2 {
		return false
	}
	for i := it.s; i < it.e; i++ {
		if ts.tracks[i].maxK == kFlex {
			return true
		}
	}
	return false
}
