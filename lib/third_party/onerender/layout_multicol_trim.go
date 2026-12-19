package onerender

import "math"

// Text-box-trim in columns. A multicol container's columns are
// fragmentainers: its first line in each column is trimmed at the start and
// its last at the end, the way a box with box-decoration-break: clone trims
// each fragment (CSS Inline 3 section 6.1; CSS Fragmentation 3 section 5.4).
// A block of its own with text-box-trim keeps its own sides to its first and
// last line only, so the container supplies just the side the block lacks.
// The strip is cut with the room the trims give back, and each column is
// then moved up by what its first line loses.

// maxTrimScan bounds the fragments looked at for lines to trim.
const maxTrimScan = 1 << 18

// colTrimLine is a line of the strip that a column break may trim.
type colTrimLine struct {
	top, bot float64 // strip offsets of the line box
	s, e     float64 // distance trimmed from its top and from its bottom
	first    bool    // nothing precedes it in the strip
	// atStart are the sides trimmed when the line starts or ends the whole
	// strip, atBreak the sides trimmed at a column break.
	atStart, atBreak TextBoxTrim
}

// trimLines lists the lines of a strip that the container's own text-box-trim
// or a cloning block's can trim at the start or end of a column.
func (c *layoutCtx) trimLines(root *Fragment, st *Style) []colTrimLine {
	type item struct {
		f     *Fragment
		y     float64
		first bool
		depth int
	}
	var out []colTrimLine
	stack := []item{{root, 0, true, 0}}
	budget := maxTrimScan
	for len(stack) > 0 && budget > 0 {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		budget--
		f := it.f
		if f.Kind == FragLine && f.Box != nil && f.Box.Style != nil && f.H > 0 {
			bs := f.Box.Style
			own := bs.TextBoxTrim
			mine := st.TextBoxTrim &^ own
			br := mine
			if bs.BoxDecorationClone {
				br |= own
			}
			if br|mine == 0 {
				continue
			}
			l := colTrimLine{top: it.y, bot: it.y + f.H, first: it.first, atStart: mine, atBreak: br}
			side := func(t TextBoxTrim) *Style {
				if mine&t != 0 {
					return st
				}
				return bs
			}
			if ss := side(TextBoxTrimStart); br&TextBoxTrimStart != 0 {
				if d, ok := ss.TextBoxEdge.over(c.metricsFor(ss)); ok {
					l.s = math.Max(f.baseline-d, 0)
				}
			}
			if es := side(TextBoxTrimEnd); br&TextBoxTrimEnd != 0 {
				if d, ok := es.TextBoxEdge.under(c.metricsFor(es)); ok {
					l.e = math.Max(f.H-f.baseline-d, 0)
				}
			}
			if l.s > 0 || l.e > 0 {
				out = append(out, l)
			}
			continue
		}
		if it.depth >= c.lim.MaxBoxDepth {
			continue
		}
		// Push children last first so they pop in document order.
		for i := len(f.Children) - 1; i >= 0; i-- {
			k := f.Children[i]
			stack = append(stack, item{k, it.y + k.Y, it.first && i == 0, it.depth + 1})
		}
	}
	return out
}

// startTrim is what the column that starts at strip offset start gives back
// at its top.
func startTrim(lines []colTrimLine, start float64, firstCol bool) float64 {
	for i := range lines {
		l := &lines[i]
		if math.Abs(l.top-start) > fragEps {
			continue
		}
		if firstCol {
			if l.first && l.atStart&TextBoxTrimStart != 0 && l.s > 0 {
				return l.s
			}
			continue
		}
		if l.atBreak&TextBoxTrimStart != 0 && l.s > 0 {
			return l.s
		}
	}
	return 0
}

// endTrim is what a column that ends at strip offset end gives back at its
// bottom; atEnd says the end is the end of the whole strip.
func endTrim(lines []colTrimLine, end float64, atEnd bool) float64 {
	for i := range lines {
		l := &lines[i]
		if math.Abs(l.bot-end) > fragEps || l.e <= 0 {
			continue
		}
		if atEnd && l.atStart&TextBoxTrimEnd != 0 || !atEnd && l.atBreak&TextBoxTrimEnd != 0 {
			return l.e
		}
	}
	return 0
}

// sliceTrimmed cuts the strip into columns of block size h that each also
// hold what their first and last lines are trimmed by. It returns the cuts
// with, per column, the trimmed distance at its top and bottom.
func (c *layoutCtx) sliceTrimmed(fr *Fragmenter, lines []colTrimLine, h float64, maxN int) (cuts []Cut, tops, bottoms []float64) {
	emax := 0.0
	for i := range lines {
		if lines[i].atBreak&TextBoxTrimEnd != 0 {
			emax = math.Max(emax, lines[i].e)
		}
	}
	start := 0.0
	cursor := fr.firstCursor(0)
	for k := 0; ; k++ {
		last := k >= maxN-1
		s := startTrim(lines, start, k == 0)
		room := h + s
		// Try the room the last line's trim would give back; keep the cut
		// only if the line it ends really has that trim.
		cut, next, done, cur := fr.nextFrom(start, room+emax, last, cursor)
		e := endTrim(lines, cut.End, done)
		if emax > 0 && !cut.Overflow && cut.End > start+room+e+fragEps {
			cut, next, done, cur = fr.nextFrom(start, room, last, cursor)
			e = endTrim(lines, cut.End, done)
		} else if emax == 0 {
			e = endTrim(lines, cut.End, done)
		}
		cursor = cur
		cuts = append(cuts, cut)
		tops = append(tops, s)
		bottoms = append(bottoms, e)
		if done {
			return
		}
		start = next
	}
}

// trimColumn moves the content of a column up by top, the trim of its first
// line, and shortens the boxes that end with its last line by bottom. Only
// the boxes on the way down to those lines change; the rest of the column
// follows the first line. A column whose first or last content is not a line
// is left alone.
func trimColumn(kids []*Fragment, top, bottom float64, maxDepth int) {
	if top > 0 && leafIsLine(kids, true, maxDepth) {
		level := kids
		for d := 0; d <= maxDepth && len(level) > 0; d++ {
			first := level[0]
			if first.Kind == FragLine {
				for _, k := range level {
					k.Y -= top
				}
				break
			}
			for _, k := range level[1:] {
				k.Y -= top
			}
			first.H -= top
			level = first.Children
		}
	}
	if bottom > 0 && leafIsLine(kids, false, maxDepth) {
		level := kids
		for d := 0; d <= maxDepth && len(level) > 0; d++ {
			last := level[len(level)-1]
			if last.Kind == FragLine {
				break
			}
			last.H -= bottom
			level = last.Children
		}
	}
}

// leafIsLine reports whether following first (or last) children from kids
// reaches a line fragment.
func leafIsLine(kids []*Fragment, first bool, maxDepth int) bool {
	level := kids
	for d := 0; d <= maxDepth && len(level) > 0; d++ {
		f := level[len(level)-1]
		if first {
			f = level[0]
		}
		if f.Kind == FragLine {
			return true
		}
		level = f.Children
	}
	return false
}
