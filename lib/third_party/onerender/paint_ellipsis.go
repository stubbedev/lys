package onerender

import (
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

// ellCut says how one text fragment paints on a line that text-overflow
// shortens: hidden entirely, or cut to room px of glyphs with the ellipsis
// run following.
type ellCut struct {
	hide bool
	room float64
	ell  []ellRun
	// rtl cuts the visual start of the fragment instead of its end: skip px
	// of glyphs are hidden and the string is drawn against what is kept (the
	// end-edge ellipsis of a right-to-left line).
	rtl  bool
	skip float64
}

// ellipsisCut returns the cut of a text fragment, ok false when its line is
// painted whole. The line is shortened when its block container clips the
// inline axis, text-overflow is not clip and the line's content ends past the
// container's content box (CSS Overflow 4 section 3.3). Only containers whose
// lines run in the reading direction of a left-to-right inline axis are
// handled; in a vertical mode the line runs down the page (up for
// sideways-lr).
func (q *painter) ellipsisCut(f *Fragment) (ellCut, bool) {
	if q.vcutSet {
		return q.vcut, q.vcutOK
	}
	line := f.parent
	for line != nil && line.Kind != FragLine {
		line = line.parent
	}
	if line == nil || line.parent == nil {
		return ellCut{}, false
	}
	cont := line.parent
	if cont.Kind != FragBox || cont.Box == nil {
		return ellCut{}, false
	}
	if text, ok := q.clampEll[line]; ok {
		// The block ellipsis of a line-clamped container follows the last
		// text of its last line, which is painted whole (CSS Overflow 4
		// section 3.1.1).
		if q.clampLast[line] == f {
			// Trailing white space hangs and does not move the ellipsis.
			end, room := len(strings.TrimRight(f.Text, " \t\n\r")), 0.0
			for _, r := range f.Runs {
				for i, a := range r.Advances {
					if i < len(r.Clusters) && r.Clusters[i] < end {
						room += a
					}
				}
			}
			return ellCut{room: room + 1e-4, ell: q.shapeEllipsisRuns(text, lineStyle(cont.Box.Style, line))}, true
		}
		return ellCut{}, false
	}
	// An anonymous block box inherits neither overflow nor text-overflow: the
	// block container it sits in clips and shortens its lines (observed in
	// browsers).
	sc := cont
	for sc.Box.Anonymous && sc.parent != nil && sc.parent.Kind == FragBox && sc.parent.Box != nil {
		sc = sc.parent
	}
	if vertical := sc.Box.Style.WritingMode.Vertical(); vertical && !sc.clipY || !vertical && !sc.clipX {
		return ellCut{}, false
	}
	cs := sc.Box.Style
	if cs.Paint.TextOverflow == "" {
		return ellCut{}, false
	}
	if c, ok := q.ell[line]; ok {
		cut, ok := c[f]
		return cut, ok
	}
	cuts := q.lineEllipsis(line, cont, cs)
	if q.ell == nil {
		q.ell = map[*Fragment]map[*Fragment]ellCut{}
	}
	q.ell[line] = cuts
	cut, ok := cuts[f]
	return cut, ok
}

// lineEllipsis works out the cuts of every text fragment on a line.
func (q *painter) lineEllipsis(line, cont *Fragment, cs *Style) map[*Fragment]ellCut {
	cs = lineStyle(cs, line)
	type leaf struct {
		f         *Fragment
		left, top float64
		atom      bool // an atomic inline-level box, shown or hidden whole
	}
	var leaves []leaf
	type frame struct {
		f        *Fragment
		off, top float64
	}
	stack := []frame{{line, 0, 0}}
	for len(stack) > 0 && len(leaves) < 1<<16 {
		fr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if fr.f.Kind == FragText {
			leaves = append(leaves, leaf{fr.f, fr.off, fr.top, false})
			continue
		}
		if fr.f != line && fr.f.Kind == FragBox && fr.f.Box != nil && fr.f.Box.Atomic && !fr.f.Box.OutOfFlow {
			// An inline-block or replaced box is hidden whole when the string
			// needs its room (CSS Overflow 4 section 3.3); what it holds is
			// no part of the line.
			leaves = append(leaves, leaf{fr.f, fr.off, fr.top, true})
			continue
		}
		for i := len(fr.f.Children) - 1; i >= 0; i-- {
			c := fr.f.Children[i]
			stack = append(stack, frame{c, fr.off + c.X, fr.top + c.Y})
		}
	}
	// Along the line: the horizontal axis, or the vertical one in a vertical
	// mode, measured from where the line starts.
	mode := cs.WritingMode
	vertical := mode.Vertical()
	bottomUp := mode.flow() == flowSLR
	limit := cont.padL + cont.contW - line.X
	if vertical {
		limit = cont.padT + cont.contH - line.Y
		if bottomUp {
			limit = line.Y + line.H - cont.padT
		}
	}
	along := func(l leaf) (start, length float64) {
		switch {
		case bottomUp:
			return line.H - (l.top + l.f.H), l.f.H
		case vertical:
			return l.top, l.f.H
		}
		return l.left, l.f.W
	}
	if cs.Direction == DirectionRTL && !(vertical && bottomUp) {
		// A right-to-left line ends at the left, or at the top of a vertical
		// one; its leaves are measured from that edge.
		var text []ellLeaf
		for _, l := range leaves {
			if !l.atom {
				if vertical {
					text = append(text, ellLeaf{l.f, l.top})
				} else {
					text = append(text, ellLeaf{l.f, l.left})
				}
			}
		}
		return q.rtlEllipsis(line, cont, cs, text, vertical)
	}
	end := 0.0
	for _, l := range leaves {
		s, n := along(l)
		end = math.Max(end, s+n)
	}
	if len(leaves) == 0 || end <= limit+1e-6 {
		return nil
	}
	text := cs.Paint.TextOverflow
	ell := q.shapeEllipsisRuns(text, cs)
	ew := ellWidth(ell)
	budget := limit - ew
	cuts := map[*Fragment]ellCut{}
	done := false
	var prevText *Fragment // the last text kept whole
	for li, l := range leaves {
		start, length := along(l)
		switch {
		case done:
			cuts[l.f] = ellCut{hide: true}
		case start+length <= budget+1e-6:
			// kept whole
			if !l.atom {
				prevText = l.f
			}
		case l.atom && li == 0:
			// The first atomic inline of a line is clipped, not ellipsed.
		case l.atom:
			cuts[l.f] = ellCut{hide: true}
			if prevText != nil {
				cuts[prevText] = ellCut{room: math.Inf(1), ell: ell}
			}
			done = true
		default:
			room := math.Max(budget-start, 0)
			if li == 0 {
				// The first character of a line is clipped, never ellipsed
				// (CSS Overflow 4 section 3.3), so it stays even when the
				// string leaves it no room.
				room = math.Max(room, firstCluster(l.f))
			}
			cuts[l.f] = ellCut{room: room, ell: ell}
			done = true
		}
	}
	return cuts
}

// ellRun is one font run of a shaped ellipsis string, with the part of the
// string its clusters index.
type ellRun struct {
	run  *GlyphRun
	text string
}

// ellWidth is the advance of a shaped ellipsis string.
func ellWidth(runs []ellRun) float64 {
	w := 0.0
	for _, r := range runs {
		for _, a := range r.run.Advances {
			w += a
		}
	}
	return w
}

// shapeEllipsisRuns shapes the replacement string with the container's font, one
// run per font and bidi level, in visual order: the string is bidi text in its
// own right (CSS Overflow 4 section 3.3).
func (q *painter) shapeEllipsisRuns(text string, st *Style) []ellRun {
	if text == "" {
		return nil
	}
	lc := &layoutCtx{p: q.p, fonts: q.p.fonts, ts: q.p.ts, lim: q.p.limits}
	defer q.p.fpool.releasePieces(q.p.fpool.markPieces())
	ps := []byte(text)
	dir := onefont.DirectionLTR
	if st.Direction == DirectionRTL {
		dir = onefont.DirectionRTL
	}
	lc.ts.bidi.Resolve(text, dir)
	levels := append([]onefont.BidiLevel(nil), lc.ts.bidi.Levels()...)
	for i, lv := range levels {
		if lv == onefont.BidiRemoved {
			levels[i] = 0
		}
	}
	runes := make([]int, len(ps)+1)
	ri := 0
	for i := 0; i < len(ps); {
		_, n := utf8.DecodeRune(ps[i:])
		for k := 0; k < n; k++ {
			runes[i+k] = ri
		}
		i += n
		ri++
	}
	if len(levels) < ri {
		levels = append(levels, make([]onefont.BidiLevel, ri-len(levels))...)
	}
	ps2 := lc.shapePieces(ps, 0, len(ps), st, levels, func(b int) int { return runes[b] }, nil)
	// Rule L2: reverse each run of pieces at or above a level, from the
	// highest level down to the lowest odd one.
	max, minOdd := uint8(0), uint8(255)
	for _, p := range ps2 {
		if p.level > max {
			max = p.level
		}
		if p.level&1 == 1 && p.level < minOdd {
			minOdd = p.level
		}
	}
	for lv := max; lv >= minOdd && lv > 0; lv-- {
		for a := 0; a < len(ps2); {
			if ps2[a].level < lv {
				a++
				continue
			}
			b := a
			for b < len(ps2) && ps2[b].level >= lv {
				b++
			}
			slices.Reverse(ps2[a:b])
			a = b
		}
	}
	var out []ellRun
	for _, p := range ps2 {
		r := &GlyphRun{Face: p.face, Size: p.size, RTL: p.rtl}
		r.Glyphs = append(r.Glyphs, p.glyphs...)
		r.Advances = append(r.Advances, p.adv...)
		for _, c := range p.cl {
			r.Clusters = append(r.Clusters, int(c)-p.s)
		}
		out = append(out, ellRun{r, text[p.s:p.e]})
	}
	return out
}

// firstCluster is the advance of the first character (cluster) of a text
// fragment.
func firstCluster(f *Fragment) float64 {
	for _, r := range f.Runs {
		if len(r.Advances) == 0 {
			continue
		}
		w := 0.0
		for i, a := range r.Advances {
			if i > 0 && i < len(r.Clusters) && r.Clusters[i] != r.Clusters[0] {
				break
			}
			w += a
		}
		return w
	}
	return 0
}

// shapeEllipsis shapes the replacement string with the container's font.
func (q *painter) shapeEllipsis(text string, st *Style) *GlyphRun {
	if text == "" {
		return nil
	}
	lc := &layoutCtx{p: q.p, fonts: q.p.fonts, ts: q.p.ts, lim: q.p.limits}
	defer q.p.fpool.releasePieces(q.p.fpool.markPieces())
	ps := []byte(text)
	levels := make([]onefont.BidiLevel, 1)
	ps2 := lc.shapePieces(ps, 0, len(ps), st, levels, func(int) int { return 0 }, nil)
	if len(ps2) == 0 {
		return nil
	}
	r := &GlyphRun{Face: ps2[0].face, Size: ps2[0].size}
	for _, p := range ps2 {
		if p.face != r.Face {
			break
		}
		r.Glyphs = append(r.Glyphs, p.glyphs...)
		r.Advances = append(r.Advances, p.adv...)
		for _, c := range p.cl {
			r.Clusters = append(r.Clusters, int(c))
		}
	}
	return r
}

// ellLeaf is a text fragment of a line and its offset along it.
type ellLeaf struct {
	f    *Fragment
	left float64
}

// rtlEllipsis works out the cuts of a right-to-left line whose content runs
// out past the left edge of the container: the string goes at that edge and
// the characters it covers are hidden, the first character of the line (at
// the right) being clipped rather than ellipsed (CSS Overflow 4 section 3.3).
func (q *painter) rtlEllipsis(line, cont *Fragment, cs *Style, leaves []ellLeaf, vertical bool) map[*Fragment]ellCut {
	slices.SortStableFunc(leaves, func(a, b ellLeaf) int {
		switch {
		case a.left < b.left:
			return -1
		case a.left > b.left:
			return 1
		}
		return 0
	})
	leftEdge := cont.padL - line.X
	if vertical {
		leftEdge = cont.padT - line.Y
	}
	begin := math.Inf(1)
	for _, l := range leaves {
		begin = math.Min(begin, l.left)
	}
	if len(leaves) == 0 || begin >= leftEdge-1e-6 {
		return nil
	}
	ell := q.shapeEllipsisRuns(cs.Paint.TextOverflow, cs)
	budget := leftEdge + ellWidth(ell)
	cuts := map[*Fragment]ellCut{}
	done := false
	for i := len(leaves) - 1; i >= 0; i-- {
		l := leaves[i]
		switch {
		case done:
			cuts[l.f] = ellCut{hide: true}
		case l.left >= budget-1e-6:
			// kept whole
		default:
			skip := math.Max(budget-l.left, 0)
			if i == len(leaves)-1 {
				along := l.f.W
				if vertical {
					along = l.f.H
				}
				skip = math.Min(skip, math.Max(along-lastCluster(l.f), 0))
			}
			cuts[l.f] = ellCut{rtl: true, skip: skip, room: math.Inf(1), ell: ell}
			done = true
		}
	}
	return cuts
}

// lastCluster is the advance of the last character (cluster) of a text
// fragment in its visual order.
func lastCluster(f *Fragment) float64 {
	for i := len(f.Runs) - 1; i >= 0; i-- {
		r := f.Runs[i]
		if len(r.Advances) == 0 {
			continue
		}
		w := 0.0
		last := len(r.Advances) - 1
		for k := last; k >= 0; k-- {
			if k < last && k < len(r.Clusters) && r.Clusters[k] != r.Clusters[last] {
				break
			}
			w += r.Advances[k]
		}
		return w
	}
	return 0
}

// graphemeStart returns the glyph index, not below lo, from which the glyphs
// up to n belong to the extended grapheme cluster that glyph n continues, so
// that they are hidden together with it. clusters are byte offsets into text,
// one per glyph. It is n when glyph n starts a character.
func graphemeStart(text string, clusters []int, lo, n int) int {
	var breaks []int
	for b := range onefont.GraphemeBreaks(text) {
		breaks = append(breaks, b)
	}
	starts := func(m int) bool {
		if m <= 0 || clusters[m-1] == clusters[m] {
			return m <= 0
		}
		c := clusters[m]
		if c == 0 {
			return true
		}
		_, ok := slices.BinarySearch(breaks, c)
		return ok
	}
	for n > lo && !starts(n) {
		n--
	}
	return n
}

// lineStyle returns the style of a container as its line sees it: the line's
// resolved paragraph direction, which for unicode-bidi: plaintext comes from
// the text and not from direction. The ellipsis string takes its base
// direction from the line, not from its own first strong character (observed
// behaviour).
func lineStyle(cs *Style, line *Fragment) *Style {
	if cs.WritingMode.Vertical() || line == nil || line.lineRTL == (cs.Direction == DirectionRTL) {
		return cs
	}
	c := *cs
	c.Direction = DirectionLTR
	if line.lineRTL {
		c.Direction = DirectionRTL
	}
	return &c
}
