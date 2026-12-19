package onerender

import (
	"math"
	"math/bits"
)

// Fragment storage.
//
// A layout makes a few fragments along the path of what changed and reuses
// the rest from the caches of the boxes. The fragments the new layout
// replaced are garbage, but no single owner knows it: a parent's Children
// list, the layout caches of a box (the last two layouts) and the table
// memos can all point at the same fragment. So the page keeps every fragment
// it made in slabs and finds the garbage by reachability: after a layout
// that made fragments, everything reachable from the root fragment and from
// the caches the boxes keep is marked, and the rest goes back to a free list
// together with its child list, glyph runs and scroll data. The next layout
// takes its fragments from there, so a steady stream of small edits makes no
// new memory.
//
// A fragment is therefore valid until the next layout that changes the page.
// Pagination hands fragments to a document that outlives the page's own
// layouts, so a page that was paginated stops reusing fragments.

const fragSlab = 256

// maxKidsOut is how many bytes of child lists a layout may take from the pool
// before the garbage is swept, so that lists of a very long page do not pile
// up between sweeps.
const maxKidsOut = 8 << 20

// fragPool owns the fragments, child lists, glyph runs and scroll data of
// one page.
type fragPool struct {
	slabs [][]Fragment
	free  []*Fragment
	// epoch is the mark of the sweep under way; made counts the fragments
	// handed out since the last sweep.
	epoch uint32
	// made counts the fragments handed out, passStart is its value when the
	// layout under way began, and total is the number the slabs hold.
	made, passStart, total int
	kidsOut                int
	stack                  []*Fragment
	boxes                  []*Box
	// kids holds spare child lists by capacity class (a power of two).
	kids   [32][][]*Fragment
	runs   []*GlyphRun
	bfcs   []*bfcState
	poss   [][]pos2
	lines  []*lineScratch
	tables []*tableScratch
	pieces []*piece
	pused  int
	plists [][]*piece
	lused  int
	ints   [][]int
	strs   map[string]string
	sbuf   []byte
	scrs   []*scrollData
	// off stops reuse for good: fragments come from the heap and nothing is
	// swept.
	off bool
	// poison makes tests see a freed fragment used: its kind becomes
	// fragFreed.
	poison bool
}

// fragPoison makes every pool poison the fragments it frees; tests set it.
var fragPoison bool

// fragSweepAlways makes every layout sweep, so tests catch a use after free
// at once.
var fragSweepAlways bool

// fragFreed is the kind a freed fragment shows when poisoning is on.
const fragFreed FragmentKind = 255

func kidsClass(n int) int { return bits.Len(uint(n - 1)) }

// newFrag returns a zeroed fragment.
func (pl *fragPool) newFrag() *Fragment {
	if pl.off {
		return &Fragment{}
	}
	if len(pl.free) == 0 {
		pl.grow()
	}
	f := pl.free[len(pl.free)-1]
	pl.free = pl.free[:len(pl.free)-1]
	*f = Fragment{pooled: true, mk: f.mk, Runs: f.spareRuns[:0]}
	pl.made++
	return f
}

// grow adds a slab of free fragments.
func (pl *fragPool) grow() {
	slab := make([]Fragment, fragSlab)
	pl.slabs = append(pl.slabs, slab)
	pl.total += fragSlab
	for i := len(slab) - 1; i >= 0; i-- {
		slab[i].pooled = true
		pl.free = append(pl.free, &slab[i])
	}
}

// getKids returns an empty child list with room for n fragments.
func (pl *fragPool) getKids(n int) []*Fragment {
	if n < 4 {
		n = 4
	}
	if pl.off {
		return make([]*Fragment, 0, n)
	}
	c := kidsClass(n)
	pl.kidsOut += 8 << c
	if l := pl.kids[c]; len(l) > 0 {
		k := l[len(l)-1]
		pl.kids[c] = l[:len(l)-1]
		return k[:0]
	}
	return make([]*Fragment, 0, 1<<c)
}

// putKids hands a child list nobody points at any more back.
func (pl *fragPool) putKids(k []*Fragment) {
	if pl.off || cap(k) < 4 {
		return
	}
	// The class is the largest power of two the capacity holds.
	c := bits.Len(uint(cap(k))) - 1
	if len(pl.kids[c]) >= 4096 {
		return
	}
	clear(k[:cap(k)])
	pl.kids[c] = append(pl.kids[c], k[:0])
}

// newRun returns an empty glyph run whose slices keep what they held.
func (pl *fragPool) newRun() *GlyphRun {
	if n := len(pl.runs); n > 0 && !pl.off {
		r := pl.runs[n-1]
		pl.runs = pl.runs[:n-1]
		*r = GlyphRun{Glyphs: r.Glyphs[:0], Advances: r.Advances[:0], Clusters: r.Clusters[:0]}
		return r
	}
	return &GlyphRun{}
}

// newScroll returns a zeroed scroll record.
func (pl *fragPool) newScroll() *scrollData {
	if n := len(pl.scrs); n > 0 && !pl.off {
		s := pl.scrs[n-1]
		pl.scrs = pl.scrs[:n-1]
		*s = scrollData{}
		return s
	}
	return &scrollData{}
}

// markFrag marks f and everything below it.
func (pl *fragPool) markFrag(f *Fragment) {
	if f == nil || f.mk == pl.epoch {
		return
	}
	f.mk = pl.epoch
	st := append(pl.stack[:0], f)
	for len(st) > 0 {
		f := st[len(st)-1]
		st = st[:len(st)-1]
		for _, c := range f.Children {
			if c != nil && c.mk != pl.epoch {
				c.mk = pl.epoch
				st = append(st, c)
			}
		}
	}
	pl.stack = st[:0]
}

// markBoxes marks the fragments the boxes below root keep: their layout
// caches, the memo of a table cell and the model of a table.
func (pl *fragPool) markBoxes(root *Box) {
	if root == nil {
		return
	}
	st := append(pl.boxes[:0], root)
	for len(st) > 0 {
		b := st[len(st)-1]
		st = st[:len(st)-1]
		if b.pmk == pl.epoch {
			continue
		}
		b.pmk = pl.epoch
		if b.cache != nil {
			pl.markFrag(b.cache.frag)
		}
		if b.cache2 != nil {
			pl.markFrag(b.cache2.frag)
		}
		if b.tmemo != nil {
			pl.markFrag(b.tmemo.frag)
		}
		if m := b.tmodel; m != nil {
			for i := range m.cells {
				pl.markFrag(m.cells[i].frag)
			}
			for i := range m.rows {
				pl.markFrag(m.rows[i].frag)
				pl.markFrag(m.rows[i].memo.f)
			}
		}
		st = append(st, b.Children...)
		if b.marker != nil {
			st = append(st, b.marker)
		}
	}
	pl.boxes = st[:0]
}

// sweepFrags frees every fragment the page can no longer reach. It runs
// after a layout that made fragments.
func (p *Page) sweepFrags() {
	pl := &p.fpool
	if pl.off {
		return
	}
	// Finding the garbage walks every fragment, so it waits until the free
	// list could not feed two more layouts like this one; the free list is
	// then topped up so that the next wait is long however large the page.
	if m := pl.made - pl.passStart; pl.made == pl.passStart || len(pl.free) >= 2*m+64 && pl.kidsOut < maxKidsOut && !fragSweepAlways {
		return
	}
	pl.epoch++
	if pl.epoch == 0 {
		// the mark wrapped: forget every old mark
		for _, s := range pl.slabs {
			for i := range s {
				s[i].mk = 0
			}
		}
		pl.epoch = 1
	}
	pl.markFrag(p.root)
	pl.markBoxes(p.rootBox)
	for _, b := range p.boxOf {
		if b != nil && b.pmk != pl.epoch {
			pl.markBoxes(b)
		}
	}
	if e := p.anim; e != nil {
		for _, an := range e.list {
			if an.comp != nil {
				pl.markFrag(an.comp.rec.f)
			}
		}
	}
	pl.free = pl.free[:0]
	for _, s := range pl.slabs {
		for i := len(s) - 1; i >= 0; i-- {
			f := &s[i]
			if f.mk == pl.epoch {
				continue
			}
			pl.release(f)
			pl.free = append(pl.free, f)
		}
	}
	pl.kidsOut = 0
	for live := pl.total - len(pl.free); len(pl.free) < live/2+fragSlab; {
		pl.grow()
	}
}

// release takes a dead fragment's storage back.
func (pl *fragPool) release(f *Fragment) {
	if f.shared {
		// copies made by fragmentation share the lists; the garbage collector
		// keeps them for the copies
		mk := f.mk
		*f = Fragment{pooled: true, mk: mk}
		return
	}
	if f.ownKids {
		pl.putKids(f.Children)
	}
	spare := f.Runs[:0]
	if len(f.Runs) > 0 {
		for _, r := range f.Runs {
			if len(pl.runs) < 8192 {
				pl.runs = append(pl.runs, r)
			}
		}
		clear(f.Runs)
	}
	if spare == nil {
		spare = f.spareRuns
	}
	if f.scr != nil && len(pl.scrs) < 1024 {
		pl.scrs = append(pl.scrs, f.scr)
	}
	mk := f.mk
	*f = Fragment{pooled: true, mk: mk, spareRuns: spare}
	if pl.poison || fragPoison {
		f.Kind = fragFreed
		f.X, f.Y, f.W, f.H = math.NaN(), math.NaN(), math.NaN(), math.NaN()
	}
}

// reserveKids makes room for extra more children in f's child list, which
// the pool then owns.
func (pl *fragPool) reserveKids(f *Fragment, extra int) {
	n := len(f.Children)
	if f.ownKids && cap(f.Children)-n >= extra {
		return
	}
	if f.Children == nil && extra == 0 {
		return
	}
	k := pl.getKids(n + extra)
	k = append(k, f.Children...)
	if f.ownKids {
		pl.putKids(f.Children)
	}
	f.Children, f.ownKids = k, true
}

// addKid appends a child to f.
func (pl *fragPool) addKid(f, k *Fragment) {
	if !f.ownKids || len(f.Children) == cap(f.Children) {
		pl.reserveKids(f, max(len(f.Children), 4))
	}
	f.Children = append(f.Children, k)
}

// addKids appends children to f.
func (pl *fragPool) addKids(f *Fragment, ks []*Fragment) {
	if len(ks) == 0 {
		return
	}
	pl.reserveKids(f, len(ks))
	f.Children = append(f.Children, ks...)
}

// addKidFirst puts k before f's other children.
func (pl *fragPool) addKidFirst(f, k *Fragment) {
	pl.addKid(f, k)
	copy(f.Children[1:], f.Children)
	f.Children[0] = k
}

// queuedFloat is a float that waits for the top edge of its container to be
// settled; holder is the fragment of the block that collects it.
type queuedFloat struct {
	box    *Box
	in     floatIn
	holder *Fragment
	// y is where the float goes when nothing moves it, set once the block it
	// was queued in has collapsed through; stamped tells whether it is set.
	y       float64
	stamped bool
	// closed marks a float whose holder has finished its own layout.
	closed bool
}

// placeFloat lays a float out at y and adds it to the holder's children.
func (c *layoutCtx) placeFloat(holder *Fragment, fb *Box, in floatIn, y float64) {
	in.y = y
	c.p.fpool.addKid(holder, c.layoutFloat(fb, in))
}

// getBFC returns an empty float context; putBFC takes it back once the
// block that opened it is done.
func (pl *fragPool) getBFC() *bfcState {
	if n := len(pl.bfcs); n > 0 {
		b := pl.bfcs[n-1]
		pl.bfcs = pl.bfcs[:n-1]
		*b = bfcState{floats: b.floats[:0]}
		return b
	}
	return &bfcState{}
}

func (pl *fragPool) putBFC(b *bfcState) {
	if len(pl.bfcs) < 256 {
		pl.bfcs = append(pl.bfcs, b)
	}
}

type pos2 struct{ x, y float64 }

func (pl *fragPool) getPos() []pos2 {
	if n := len(pl.poss); n > 0 {
		s := pl.poss[n-1]
		pl.poss = pl.poss[:n-1]
		return s[:0]
	}
	return make([]pos2, 0, 16)
}

func (pl *fragPool) putPos(s []pos2) {
	if len(pl.poss) < 64 {
		pl.poss = append(pl.poss, s[:0])
	}
}

func (pl *fragPool) getInts() []int {
	if n := len(pl.ints); n > 0 {
		s := pl.ints[n-1]
		pl.ints = pl.ints[:n-1]
		return s[:0]
	}
	return make([]int, 0, 16)
}

func (pl *fragPool) putInts(s []int) {
	if len(pl.ints) < 64 {
		pl.ints = append(pl.ints, s[:0])
	}
}

// putRun hands back a run nothing points at.
func (pl *fragPool) putRun(r *GlyphRun) {
	if !pl.off && len(pl.runs) < 8192 {
		pl.runs = append(pl.runs, r)
	}
}

// str returns the text of b as a string, the same string for the same text
// so that a page that sets one label again and again does not allocate.
func (pl *fragPool) str(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if len(b) > 512 || pl.off {
		return string(b)
	}
	if s, ok := pl.strs[string(b)]; ok {
		return s
	}
	if pl.strs == nil || len(pl.strs) >= 4096 {
		pl.strs = make(map[string]string)
	}
	s := string(b)
	pl.strs[s] = s
	return s
}

// cat is str of two texts one after the other.
func (pl *fragPool) cat(a, b any) string {
	buf := pl.sbuf[:0]
	for _, v := range [2]any{a, b} {
		switch x := v.(type) {
		case string:
			buf = append(buf, x...)
		case []byte:
			buf = append(buf, x...)
		}
	}
	pl.sbuf = buf
	return pl.str(buf)
}

// appendKid appends k to a pool list, growing it from the pool.
func (pl *fragPool) appendKid(s []*Fragment, k *Fragment) []*Fragment {
	if len(s) == cap(s) {
		n := pl.getKids(max(2*len(s), 4))
		n = append(n, s...)
		pl.putKids(s)
		s = n
	}
	return append(s, k)
}

// lineScratch is the working memory of one line's layout.
type lineScratch struct {
	w, xs, atomTop, alignedH         []float64
	trimSp, hangSp, order, atomAlign []int
	ev                               []edgeEv
	leaves                           []*Fragment
}

func (pl *fragPool) getLine() *lineScratch {
	if n := len(pl.lines); n > 0 {
		s := pl.lines[n-1]
		pl.lines = pl.lines[:n-1]
		return s
	}
	return &lineScratch{}
}

func (pl *fragPool) putLine(s *lineScratch) {
	if len(pl.lines) < 16 {
		pl.lines = append(pl.lines, s)
	}
}

// zeroF returns a zeroed slice of n floats backed by *buf.
func zeroF(buf *[]float64, n int) []float64 {
	if cap(*buf) < n {
		*buf = make([]float64, n, n+n/2+8)
	}
	s := (*buf)[:n]
	clear(s)
	return s
}

// zeroEv is zeroF for edge events.
func zeroEv(buf *[]edgeEv, n int) []edgeEv {
	if cap(*buf) < n {
		*buf = make([]edgeEv, n, n+n/2+8)
	}
	s := (*buf)[:n]
	clear(s)
	return s
}

// zeroI is zeroF for ints.
func zeroI(buf *[]int, n int) []int {
	if cap(*buf) < n {
		*buf = make([]int, n, n+n/2+8)
	}
	s := (*buf)[:n]
	clear(s)
	return s
}

// tableScratch is the working memory of one table's layout.
type tableScratch struct {
	rowH, rowBase, rowY []float64
	hasBase, rowDirty   []bool
}

func (pl *fragPool) getTable() *tableScratch {
	if n := len(pl.tables); n > 0 {
		s := pl.tables[n-1]
		pl.tables = pl.tables[:n-1]
		return s
	}
	return &tableScratch{}
}

func (pl *fragPool) putTable(s *tableScratch) {
	if len(pl.tables) < 8 {
		pl.tables = append(pl.tables, s)
	}
}

// zeroB is zeroF for bools.
func zeroB(buf *[]bool, n int) []bool {
	if cap(*buf) < n {
		*buf = make([]bool, n, n+n/2+8)
	}
	s := (*buf)[:n]
	clear(s)
	return s
}

// pieceMark is a position// pieceMark is a position in the piece arena.
type pieceMark struct{ pieces, lists int }

func (pl *fragPool) markPieces() pieceMark { return pieceMark{pl.pused, pl.lused} }

// releasePieces frees the pieces made since m. A paragraph's pieces live
// only while its block is laid out or measured.
func (pl *fragPool) releasePieces(m pieceMark) { pl.pused, pl.lused = m.pieces, m.lists }

// newPiece returns an empty piece that keeps the storage of its last use.
func (pl *fragPool) newPiece() *piece {
	if pl.pused < len(pl.pieces) {
		p := pl.pieces[pl.pused]
		pl.pused++
		*p = piece{glyphs: p.glyphs[:0], adv: p.adv[:0], cl: p.cl[:0], cuts: p.cuts[:0]}
		return p
	}
	p := &piece{}
	pl.pieces = append(pl.pieces, p)
	pl.pused++
	return p
}

const pieceListCap, pieceListChunk = 8, 64

// newList returns an empty piece list with room for a few pieces; a longer
// list grows on the heap.
func (pl *fragPool) newList() []*piece {
	c, o := pl.lused/pieceListChunk, pl.lused%pieceListChunk*pieceListCap
	if c == len(pl.plists) {
		pl.plists = append(pl.plists, make([]*piece, pieceListChunk*pieceListCap))
	}
	pl.lused++
	return pl.plists[c][o : o : o+pieceListCap]
}
