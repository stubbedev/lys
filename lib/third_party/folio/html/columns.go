package html

import (
	"slices"
	"sort"
)

// columnRow is a row of columns: where it lies down the box, how tall
// its columns are, how many it fills, and where they lie across it and
// how wide each is.
type columnRow struct {
	top, h float32
	n      int
	x, w   float32
	gap    float32
}

// columnSlice is a stretch of the blocks laid out in one column, from
// from to to down the column they were laid out in, and where it moves
// to: across by dx and down by dy.
type columnSlice struct {
	from, to, dx, dy float32
}

// columns lays a box's blocks out in its columns, CSS Multi-column
// Layout: laid out in one column as wide as each, then cut between lines
// into columns of rows: a row fills the rest of the page it starts on
// and each one after a page, but for the last, whose columns are
// balanced unless the box fills them in turn (column-fill: auto); a
// forced break starts the next column. A table moves whole
// with its first row.
func (l *layout) columns(b *box, x, w float32) {
	s := b.style
	n := s.ColumnCount
	gap := s.ColumnGap.Resolve(w)
	if s.ColumnGap.Auto() {
		gap = l.face(s).size
	}
	cw := float32((w - float32(gap*float32(n-1))) / float32(n))
	if cw <= 0 {
		for _, k := range b.kids {
			l.block(k, x, w)
		}
		return
	}
	l.apply()
	top := l.y
	sub := l.sub(top)
	sub.pw, sub.ph = cw, l.ph
	for _, k := range b.kids {
		sub.block(k, x, cw)
	}
	sub.apply()
	l.errs = append(l.errs, sub.errs...)
	spans := slices.Clone(sub.spans)
	slices.SortStableFunc(spans, func(a, b lineSpan) int {
		switch {
		case a.top < b.top:
			return -1
		case a.top > b.top:
			return 1
		}
		return 0
	})
	if len(spans) == 0 {
		l.y = sub.y
		return
	}
	end := max(sub.y, spans[len(spans)-1].bottom)
	page := l.ph
	avail := page
	if page > 0 {
		avail = page - float32(top-float32(float32(int(top/page))*page))
		if avail < spans[0].bottom-spans[0].top {
			avail = page
		}
	} else {
		avail = end - top
	}
	var moves []columnSlice
	var rows []columnRow
	rowTop := top
	for i := 0; i < len(spans); {
		h := avail
		if !s.ColumnFill && end-spans[i].top <= float32(avail*float32(n)) {
			h = balance(spans[i:], end, n, avail)
		}
		used, next, cuts := fill(spans, i, end, n, h)
		for k, c := range cuts {
			moves = append(moves, columnSlice{from: c[0], to: c[1], dx: float32(float32(k) * (cw + gap)), dy: rowTop - c[0]})
		}
		rows = append(rows, columnRow{top: rowTop, h: used, n: len(cuts), x: x, w: cw, gap: gap})
		l.spans = append(l.spans, lineSpan{top: rowTop, bottom: rowTop + used, force: l.next && len(rows) == 1})
		rowTop += used
		i, avail = next, page
		if page <= 0 {
			avail = end - spans[min(i, len(spans)-1)].top
		}
	}
	l.next = false
	for _, k := range b.kids {
		moveColumns(k, moves)
	}
	b.rows = rows
	l.y = rowTop
}

// balance is the least height up to most that n columns hold the spans
// from in, to end, in, so the last row's columns come out even.
func balance(spans []lineSpan, end float32, n int, most float32) float32 {
	lo := float32(0)
	for _, s := range spans {
		lo = max(lo, s.bottom-s.top)
	}
	hi := max(most, lo)
	for range 24 {
		mid := float32((lo + hi) / 2)
		if _, next, _ := fill(spans, 0, end, n, mid); next >= len(spans) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return hi
}

// fill cuts the spans from i into at most n columns of height h: each
// takes spans while they fit, at least one, a forced break starting the
// next. It reports the tallest column, the span the next row starts at,
// and each column's stretch.
func fill(spans []lineSpan, i int, end float32, n int, h float32) (float32, int, [][2]float32) {
	var cuts [][2]float32
	used := float32(0)
	for len(cuts) < n && i < len(spans) {
		from := spans[i].top
		j := i + 1
		for j < len(spans) && !spans[j].force && spans[j].bottom-from <= h {
			j++
		}
		to := end
		if j < len(spans) {
			to = spans[j].top
		}
		cuts = append(cuts, [2]float32{from, to})
		used = max(used, spans[j-1].bottom-from)
		i = j
	}
	return used, i, cuts
}

// moveColumns moves a box laid out in one column to the columns its
// lines fall in: each line of a block by where it lies, a table, a
// picture and anything with no lines whole by where it starts.
func moveColumns(b *box, cuts []columnSlice) {
	at := func(y float32) (float32, float32) {
		i := sort.Search(len(cuts), func(i int) bool { return cuts[i].to > y })
		if i == len(cuts) {
			i = len(cuts) - 1
		}
		return cuts[i].dx, cuts[i].dy
	}
	if len(b.lines) > 0 {
		dx, dy := at(b.y)
		b.x, b.y = b.x+dx, b.y+dy
		for i := range b.lines {
			ln := &b.lines[i]
			dx, dy := at(ln.y)
			ln.y += dy
			for j := range ln.frags {
				f := &ln.frags[j]
				f.x += dx
				if f.sub != nil {
					shift(f.sub, dx, dy)
				}
			}
		}
		for _, k := range b.kids {
			if k.floated() || k.placed() {
				dx, dy := at(k.y)
				shift(k, dx, dy)
			}
		}
		return
	}
	if b.style.Display == DisplayTable || b.kind == imageBox || len(b.kids) == 0 {
		dx, dy := at(b.y)
		shift(b, dx, dy)
		return
	}
	dx, dy := at(b.y)
	b.x, b.y = b.x+dx, b.y+dy
	for _, k := range b.kids {
		moveColumns(k, cuts)
	}
}
