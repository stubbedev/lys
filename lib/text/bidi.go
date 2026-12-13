// Bidirectional resolution (UAX #9) for every text path in the family
// (stubbedev/lys-ui#68): mixed Hebrew/Arabic + Latin lines resolve into
// directional runs that the shaper lays out visually correct, and the
// editable widgets of lys-ui map caret motion through. This package is
// the single source of truth: render shapes the runs it returns here,
// and those widgets route their Direction through it, so no consumer
// forks reorder logic.
//
// Positions stay rune indexes. BidiRuns returns the runs in visual
// left-to-right order while the spans it carries stay logical, and
// VisualStep walks the runs' caret boundaries in the order arrow keys
// step through. The resolver runs the full algorithm (explicit
// formatting characters and bracket pairs included), and the reorder
// here is exact for natural text — parity runs are then level runs —
// and approximate where explicit embeddings nest same-parity levels,
// which no label-level consumer relies on.
//
// Resolution is cached by (text, direction) in the same spirit as the
// render shaping caches: entries are immutable and never invalidated,
// only evicted, so a label re-resolving per frame would be the only
// cost UAX #9 could add to the paint path.
package text

import (
	"container/list"
	"slices"
	"sync"
	"unicode/utf8"

	"golang.org/x/text/unicode/bidi"

	tsbidi "github.com/stubbedev/lys/lib/third_party/typesetting/bidi"
)

// Direction names the base paragraph direction text resolves and lays
// out with.
type Direction uint8

const (
	// DirectionAuto resolves the base from the paragraph's first strong
	// character (UAX #9 rules P2-P3). It is the zero value, so existing
	// LTR content is unchanged by default.
	DirectionAuto Direction = iota
	// DirectionLTR forces a left-to-right base.
	DirectionLTR
	// DirectionRTL forces a right-to-left base.
	DirectionRTL
)

// tsDirection maps d onto the resolver's paragraph default.
func (d Direction) tsDirection() tsbidi.Direction {
	//exhaustive:enforce
	switch d {
	case DirectionRTL:
		return tsbidi.RightToLeft
	case DirectionLTR:
		return tsbidi.LeftToRight
	case DirectionAuto:
	}
	return tsbidi.Neutral
}

// Run is one directional run of a resolved paragraph: the [Start, End)
// rune span, the embedding level UAX #9 resolved it to, and whether it
// lays out right to left (odd level). Runs come back in visual
// left-to-right order; the spans they carry stay logical.
type Run struct {
	Start, End int
	Level      int
	RTL        bool
}

// resolution is one cached UAX #9 result: the visual-order runs and the
// base direction the paragraph resolved to.
type resolution struct {
	runs []Run
	rtl  bool
}

// RTL reports whether s lays out right to left under d: DirectionRTL
// always, DirectionLTR never, DirectionAuto from the paragraph's first
// strong character. Neutrals-only text (digits, punctuation) resolves
// left to right, so a direction never flips content without a strong
// character asking for it. Start and end alignment mirror off this.
func RTL(s string, d Direction) bool {
	if plainLTR(s, d) {
		return false
	}
	return resolve(s, d).rtl
}

// BidiRuns returns the directional runs of s under base direction d, in
// visual left-to-right order — the order the shaper lays pieces out
// in. Cached by (s, d): the second resolution of the same paragraph is
// a lookup, shared with every reader of the text.
func BidiRuns(s string, d Direction) []Run {
	if plainLTR(s, d) {
		return []Run{{End: utf8.RuneCountInString(s)}}
	}
	return resolve(s, d).runs
}

// plainLTR reports whether s under d resolves to one left-to-right run
// at level 0 without running UAX #9: s is not empty, d is not
// DirectionRTL, and s holds no character that could open a right-to-left
// level (R, AL, AN), no explicit formatting character and no paragraph
// separator, after which the resolver starts a new paragraph. Every
// other class resolves to the level-0 paragraph embedding: European
// numbers and terminators to L by W7, neutrals between L and the L sos
// and eos by N1, marks and boundary neutrals to their neighbours. The
// scan allocates nothing.
func plainLTR(s string, d Direction) bool {
	if s == "" || d == DirectionRTL {
		return false
	}
	for i := 0; i < len(s); {
		p, n := bidi.LookupString(s[i:])
		switch p.Class() {
		case bidi.R, bidi.AL, bidi.AN, bidi.B,
			bidi.LRO, bidi.RLO, bidi.LRE, bidi.RLE, bidi.PDF,
			bidi.LRI, bidi.RLI, bidi.FSI, bidi.PDI:
			return false
		}
		i += n
	}
	return true
}

// resolve computes or serves the resolution of s under d.
func resolve(s string, d Direction) resolution {
	key := bidiKey{s: s, d: d}
	if r, ok := bidiCache.get(key); ok {
		return r
	}
	r := resolveUncached(s, d)
	bidiCache.put(key, r, bidiCost(r, len(s)))
	return r
}

// resolveUncached runs UAX #9 over s, one paragraph at a time: rule
// P1 splits s after each paragraph separator (CR LF counting as one),
// and each paragraph resolves on its own, its separator taking the
// paragraph embedding level by rule L1. The resolver returns runs of
// constant level in logical order; L2 reorders them into visual order
// by reversing, from the highest level down to the lowest odd one,
// each contiguous span at that level or higher. Runs are single-level,
// so reversing their order is the character-level reversal's
// run-atomic equivalent — each RTL run's glyphs come back visually
// ordered from the shaper, once. Paragraphs follow one another in
// logical order, each reordered within itself.
func resolveUncached(s string, d Direction) resolution {
	r := resolution{rtl: firstStrongRTL(s, d)}
	var p tsbidi.Paragraph
	base := 0
	for s != "" {
		para := nextParagraph(s)
		first := len(r.runs)
		r.runs = appendParagraph(r.runs, &p, s[:para.contentEnd], base, d)
		base += para.contentRunes
		if sep := para.sepRunes; sep > 0 {
			r.runs = appendSeparator(r.runs, first, base, sep, firstStrongRTL(s[:para.contentEnd], d))
			base += sep
		}
		reorder(r.runs[first:])
		s = s[para.end:]
	}
	return r
}

// paragraph locates the first paragraph of a text: its content ends at
// byte contentEnd, its separator at end, and the two hold contentRunes
// and sepRunes runes.
type paragraph struct {
	contentEnd, end        int
	contentRunes, sepRunes int
}

// nextParagraph finds the first paragraph of s by rule P1: everything
// up to and including the first paragraph separator, CR LF being one.
func nextParagraph(s string) paragraph {
	runes := 0
	for i := 0; i < len(s); {
		p, n := bidi.LookupString(s[i:])
		if p.Class() != bidi.B {
			i += n
			runes++
			continue
		}
		if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
			return paragraph{contentEnd: i, end: i + 2, contentRunes: runes, sepRunes: 2}
		}
		return paragraph{contentEnd: i, end: i + n, contentRunes: runes, sepRunes: 1}
	}
	return paragraph{contentEnd: len(s), end: len(s), contentRunes: runes}
}

// appendParagraph resolves content, one paragraph without its
// separator, and appends its runs in logical order, offset by base
// runes.
func appendParagraph(dst []Run, p *tsbidi.Paragraph, content string, base int, d Direction) []Run {
	if content == "" {
		return dst
	}
	runs := p.SegmentString(content, d.tsDirection())
	dst = slices.Grow(dst, runs.NumRuns())
	for i := range runs.NumRuns() {
		run := runs.Run(i)
		dst = append(dst, Run{
			Start: base + run.Start,
			End:   base + run.End,
			Level: int(run.Level),
			RTL:   run.Level%2 != 0,
		})
	}
	return dst
}

// appendSeparator appends the sep-rune paragraph separator starting at
// rune at to dst, whose runs from first on are its paragraph's, in
// logical order. The separator takes the paragraph embedding level,
// rtl's, and extends the paragraph's last run when that run already
// sits there.
func appendSeparator(dst []Run, first, at, sep int, rtl bool) []Run {
	lvl := 0
	if rtl {
		lvl = 1
	}
	if last := len(dst) - 1; last >= first && dst[last].Level == lvl {
		dst[last].End += sep
		return dst
	}
	return append(dst, Run{Start: at, End: at + sep, Level: lvl, RTL: rtl})
}

// reorder is rule L2 at run granularity, in place.
func reorder(runs []Run) {
	maxLvl := 0
	for _, r := range runs {
		maxLvl = max(maxLvl, r.Level)
	}
	for lvl := maxLvl; lvl >= 1; lvl-- {
		for i := 0; i < len(runs); {
			if runs[i].Level < lvl {
				i++
				continue
			}
			j := i + 1
			for j < len(runs) && runs[j].Level >= lvl {
				j++
			}
			slices.Reverse(runs[i:j])
			i = j
		}
	}
}

// firstStrongRTL reports the base direction d resolves to: forced
// directions answer directly, auto scans for the first strong class
// (x/text's UCD tables) outside isolates, which close at their PDI or
// the paragraph's end (rule P2), defaulting left to right like rule P3.
func firstStrongRTL(s string, d Direction) bool {
	//exhaustive:enforce
	switch d {
	case DirectionRTL:
		return true
	case DirectionLTR:
		return false
	case DirectionAuto:
	}
	isolates := 0
	for _, r := range s {
		p, _ := bidi.LookupRune(r)
		switch p.Class() {
		case bidi.LRI, bidi.RLI, bidi.FSI:
			isolates++
		case bidi.PDI:
			isolates = max(isolates-1, 0)
		case bidi.B:
			isolates = 0
		case bidi.R, bidi.AL:
			if isolates == 0 {
				return true
			}
		case bidi.L:
			if isolates == 0 {
				return false
			}
		}
	}
	return false
}

// bidiKey identifies one resolved paragraph.
type bidiKey struct {
	s string
	d Direction
}

// Cache budgets. A resolution costs one small struct per directional
// run over the paragraph's runes; a megabyte bounds the worst
// text-heavy window with room to spare.
const (
	bidiCacheBudget = 1 << 20
	bidiCostBase    = 64
	bidiCostPerRune = 4
)

// bidiCache is the process-wide resolution cache, hit on the loop
// goroutine and mutex-guarded regardless, like the render caches.
var bidiCache = bidiLRU{budget: bidiCacheBudget}

func bidiCost(r resolution, runes int) int {
	return bidiCostBase + bidiCostPerRune*runes + 24*len(r.runs)
}

// bidiLRU is a mutex-guarded LRU over resolutions with a byte budget,
// the internal/text counterpart of the render shaping cache: entries
// move to the front on hit, eviction walks the back, and the freshly
// inserted entry always survives.
type bidiLRU struct {
	mu      sync.Mutex
	entries map[bidiKey]*list.Element
	order   *list.List
	live    int
	budget  int
}

type bidiEntry struct {
	key  bidiKey
	val  resolution
	cost int
}

// get returns the cached resolution, marking it most recently used.
func (c *bidiLRU) get(key bidiKey) (resolution, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.entries[key]; ok {
		c.order.MoveToFront(el)
		if e, ok := el.Value.(*bidiEntry); ok {
			return e.val, true
		}
	}
	return resolution{}, false
}

// put inserts or refreshes an entry and evicts least-recently-used
// entries while the total cost exceeds the budget. The new entry
// always survives, like every cache in the toolkit.
func (c *bidiLRU) put(key bidiKey, val resolution, cost int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.order == nil {
		c.order = list.New()
		c.entries = map[bidiKey]*list.Element{}
	}
	if el, ok := c.entries[key]; ok {
		c.order.MoveToFront(el)
		if e, ok := el.Value.(*bidiEntry); ok {
			c.live += cost - e.cost
			e.val, e.cost = val, cost
		}
		return
	}
	c.entries[key] = c.order.PushFront(&bidiEntry{key: key, val: val, cost: cost})
	c.live += cost
	for c.live > c.budget && c.order.Len() > 1 {
		back := c.order.Back()
		if e, ok := back.Value.(*bidiEntry); ok {
			c.order.Remove(back)
			delete(c.entries, e.key)
			c.live -= e.cost
		}
	}
}

// VisualStep returns the boundary one visual step from at along rs:
// visual left for negative delta, visual right for positive, through
// the caret boundaries in the order runs, rs's BidiRuns, lay them out.
// at snaps to its cluster first, so a caret parked mid-cluster joins
// the sequence; at a visual end there is no further boundary that way,
// and it returns the snapped boundary with ok false. It segments only
// the clusters it steps across, never the whole of rs.
func VisualStep(rs []rune, runs []Run, at, delta int) (b int, ok bool) {
	w := visualWalk{clusters{rs: rs}, runs}
	return w.step(at, delta)
}

// VisualWordStep returns the boundary one visual word away from at
// along rs: over the shared word segmentation (words.go) walked in the
// visual order runs, rs's BidiRuns, lay the boundaries out, so
// ctrl+arrows land on the word edge the eye sees — word ends moving
// visually right, word starts moving visually left, gaps skipped
// whole, exactly the edges WordEnd and WordStart land on in logical
// order. The ends come back as the snapped boundary.
func VisualWordStep(rs []rune, runs []Run, at, delta int) int {
	w := visualWalk{clusters{rs: rs}, runs}
	return w.wordStep(at, delta)
}

// visualWalk steps through the caret boundaries of rs in visual order:
// run by run in the visual order of runs, each run's cluster
// boundaries ascending when it lays out left to right and descending
// when right to left, a boundary two runs share belonging to the
// visually first. A position is a run index and a boundary.
type visualWalk struct {
	clusters
	runs []Run
}

// step is VisualStep over the walk.
func (w *visualWalk) step(at, delta int) (int, bool) {
	v, b, ok := w.place(at)
	if !ok {
		return b, false
	}
	if _, c, ok := w.move(v, b, sign(delta)); ok {
		return c, true
	}
	return b, false
}

// wordStep is VisualWordStep over the walk.
func (w *visualWalk) wordStep(at, delta int) int {
	v, b, ok := w.place(at)
	if !ok {
		return b
	}
	step := sign(delta)
	for u, c := v, b; ; {
		u, c, ok = w.move(u, c, step)
		if !ok {
			return b
		}
		if step > 0 && w.endsWord(c) || step < 0 && w.startsWord(c) {
			return c
		}
	}
}

// sign is delta's direction, -1 or 1, a zero delta stepping right.
func sign(delta int) int {
	if delta < 0 {
		return -1
	}
	return 1
}

// endsWord reports whether a word ends at boundary b: the cluster
// before it is a word cluster and the one at it is not, or b is the end.
func (w *visualWalk) endsWord(b int) bool {
	return b > 0 && IsWordRune(w.rs[w.prev(b)]) && (b == len(w.rs) || !IsWordRune(w.rs[b]))
}

// startsWord reports whether a word starts at boundary b, endsWord's
// mirror.
func (w *visualWalk) startsWord(b int) bool {
	return b < len(w.rs) && IsWordRune(w.rs[b]) && (b == 0 || !IsWordRune(w.rs[w.prev(b)]))
}

// place snaps at to its cluster and finds the run it belongs to; the
// one boundary of an empty rs, or one no run holds, has no place to
// step from.
func (w *visualWalk) place(at int) (v, b int, ok bool) {
	b = w.snap(at)
	v = w.owner(b)
	return v, b, v >= 0
}

// move returns the position one step from boundary b of run v in the
// visual direction step, skipping boundaries a visually earlier run
// holds; ok is false past either end.
func (w *visualWalk) move(v, b, step int) (int, int, bool) {
	for {
		c, ok := w.within(v, b, step)
		if !ok {
			if v = w.nextRun(v, step); v < 0 {
				return 0, 0, false
			}
			c = w.entry(v, step)
		}
		if w.owner(c) == v {
			return v, c, true
		}
		b = c
	}
}

// nextRun returns the next non-empty run from v in the direction step,
// -1 past the end.
func (w *visualWalk) nextRun(v, step int) int {
	for v += step; v >= 0 && v < len(w.runs); v += step {
		if w.runs[v].End > w.runs[v].Start {
			return v
		}
	}
	return -1
}

// bounds returns the first and last boundary of run v: the start of the
// cluster its first rune sits in and the end of the one its last rune
// sits in, so a run edge inside a cluster still yields whole clusters.
func (w *visualWalk) bounds(v int) (lo, hi int) {
	r := w.runs[v]
	return w.snap(r.Start), w.next(r.End - 1)
}

// entry returns the boundary run v is entered at moving in the visual
// direction step: its visually leftmost boundary moving right, its
// rightmost moving left.
func (w *visualWalk) entry(v, step int) int {
	lo, hi := w.bounds(v)
	if step > 0 != w.runs[v].RTL {
		return lo
	}
	return hi
}

// within returns the boundary of run v one visual step from b in the
// direction step, false when b is the run's last that way.
func (w *visualWalk) within(v, b, step int) (int, bool) {
	lo, hi := w.bounds(v)
	if step > 0 != w.runs[v].RTL {
		return w.next(b), b < hi
	}
	return w.prev(b), b > lo
}

// owner returns the visually first run whose boundaries hold boundary
// b, -1 when none does. Boundary b belongs to run r when it lies in
// [r.Start, r.End], or when it starts the cluster r.Start sits inside,
// or ends the one r.End-1 sits inside; the neighbouring clusters of b
// are segmented only when a run edge asks.
func (w *visualWalk) owner(b int) int {
	after, before := -1, -1
	for v, r := range w.runs {
		switch {
		case r.End <= r.Start:
		case b >= r.Start && b <= r.End:
			return v
		case b < r.Start:
			if after < 0 {
				after = w.next(b)
			}
			if after > r.Start {
				return v
			}
		default:
			if before < 0 {
				before = w.prev(b)
			}
			if before < r.End {
				return v
			}
		}
	}
	return -1
}
