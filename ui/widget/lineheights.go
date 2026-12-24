package widget

import (
	"slices"
	"sort"
)

// heightBlockLines is how many lines a measured block of a lineHeights
// starts with; insertions grow it to twice that before it splits.
const heightBlockLines = 64

// heightSampleShare bounds what an estimate is taken from: once more
// than one line in heightSampleShare was measured, it holds.
const heightSampleShare = 16

// lineHeights is the lines of a list whose rows differ in height. A line
// counts as tall as it was measured, or as the estimate until it is, and
// heights are summed in blocks, so finding a line by offset and changing
// a height cost a block's lines and a search among the blocks, however
// long the list. Lines nothing measured lie in runs that hold no height
// per line: a list costs memory for the blocks it was scrolled to.
type lineHeights struct {
	blocks []heightBlock
	// placed is how many blocks, from the first, know where they start.
	placed int
	n, gap int
	// estimate is what a line not measured counts as, the mean of the
	// first sampled lines measured.
	estimate, sampled int
	// measured is how many lines were measured, and sum their heights.
	measured, sum int
}

// heightBlock is consecutive lines, the first of them first, from offset
// top. heights is each one's height, zero for one not measured, and nil
// for a run in which none was.
type heightBlock struct {
	heights       []int32
	n             int
	measured, sum int
	first, top    int
}

// newLineHeights is a layout of no lines, each counting as estimate px
// until it or the first ones are measured.
func newLineHeights(estimate int) *lineHeights {
	return &lineHeights{estimate: max(1, estimate)}
}

// forget makes every line one nothing measured, the estimate as it was
// and open to change again.
func (h *lineHeights) forget() {
	n := h.n
	*h = lineHeights{blocks: h.blocks[:0], gap: h.gap, estimate: h.estimate}
	h.insert(0, n)
}

func (h *lineHeights) setGap(gap int) {
	if gap != h.gap {
		h.gap = gap
		h.placed = 0
	}
}

func (h *lineHeights) resize(n int) {
	switch {
	case n > h.n:
		h.insert(h.n, n-h.n)
	case n < h.n:
		h.remove(n, h.n-n)
	}
}

// span is the height of n lines whose measured ones add up to sum, each
// with the gap below it.
func (h *lineHeights) span(n, measured, sum int) int {
	return sum + (n-measured)*h.estimate + n*h.gap
}

func (h *lineHeights) extent() int {
	if h.n == 0 {
		return 0
	}
	return h.span(h.n, h.measured, h.sum) - h.gap
}

func (h *lineHeights) step() int { return h.estimate + h.gap }

// placeNext places the first block not placed after those that are.
func (h *lineHeights) placeNext() {
	b := &h.blocks[h.placed]
	b.first, b.top = 0, 0
	if h.placed > 0 {
		p := &h.blocks[h.placed-1]
		b.first, b.top = p.first+p.n, p.top+h.span(p.n, p.measured, p.sum)
	}
	h.placed++
}

// blockOf is the index of the block holding line i.
func (h *lineHeights) blockOf(i int) int {
	for h.placed == 0 || h.blocks[h.placed-1].first+h.blocks[h.placed-1].n <= i {
		h.placeNext()
	}
	return sort.Search(h.placed, func(k int) bool { return h.blocks[k].first > i }) - 1
}

// moved notes that block k changed, so the blocks after it are where
// they were no more.
func (h *lineHeights) moved(k int) { h.placed = min(h.placed, k+1) }

// lineAt is how tall line j of block b counts as.
func (h *lineHeights) lineAt(b *heightBlock, j int) int {
	if b.heights == nil || b.heights[j] == 0 {
		return h.estimate
	}
	return int(b.heights[j])
}

func (h *lineHeights) top(i int) int {
	if i >= h.n {
		return h.span(h.n, h.measured, h.sum)
	}
	b := &h.blocks[h.blockOf(i)]
	in := i - b.first
	if b.heights == nil {
		return b.top + in*h.step()
	}
	y := b.top + in*h.gap
	for j := range in {
		y += h.lineAt(b, j)
	}
	return y
}

func (h *lineHeights) height(i int) int {
	b := &h.blocks[h.blockOf(i)]
	return h.lineAt(b, i-b.first)
}

func (h *lineHeights) at(y int) int {
	if y < 0 {
		return 0
	}
	if y >= h.span(h.n, h.measured, h.sum) {
		return h.n
	}
	for h.placed < len(h.blocks) && (h.placed == 0 || h.blocks[h.placed-1].top <= y) {
		h.placeNext()
	}
	b := &h.blocks[sort.Search(h.placed, func(k int) bool { return h.blocks[k].top > y })-1]
	y -= b.top
	if b.heights == nil {
		return b.first + y/h.step()
	}
	j := 0
	for y -= h.lineAt(b, 0) + h.gap; y >= 0; y -= h.lineAt(b, j) + h.gap {
		j++
	}
	return b.first + j
}

func (h *lineHeights) page(i, dist int) int {
	y := h.top(i) + dist
	if dist >= 0 {
		return h.at(y) - i
	}
	to := h.at(y)
	if h.top(to) < y {
		to++
	}
	return i - to
}

// set records that line i measured px tall, at least one, and returns by
// how much that changes its height.
func (h *lineHeights) set(i, px int) int {
	k := h.blockOf(i)
	if h.blocks[k].heights == nil {
		k = h.carve(k, i)
	}
	b := &h.blocks[k]
	j := i - b.first
	was := h.lineAt(b, j)
	if b.heights[j] == 0 {
		b.measured++
		h.measured++
	} else {
		b.sum -= was
		h.sum -= was
	}
	b.heights[j] = int32(px) //nolint:gosec // a height in px fits an int32
	b.sum += px
	h.sum += px
	if px != was {
		h.moved(k)
	}
	return px - was
}

// carve cuts the block line i lies in out of the run k and returns its
// index.
func (h *lineHeights) carve(k, i int) int {
	run := h.blocks[k]
	before := (i - run.first) / heightBlockLines * heightBlockLines
	n := min(heightBlockLines, run.n-before)
	parts := [3]heightBlock{{n: before}, {heights: make([]int32, n), n: n}, {n: run.n - before - n}}
	from, to := 0, len(parts)
	if parts[0].n == 0 {
		from++
	}
	if parts[2].n == 0 {
		to--
	}
	h.blocks = slices.Replace(h.blocks, k, k+1, parts[from:to]...)
	h.placed = min(h.placed, k)
	return h.blockOf(i)
}

func (h *lineHeights) insert(i, n int) {
	if n <= 0 {
		return
	}
	defer func() { h.n += n }()
	if h.n == 0 {
		h.blocks, h.placed = append(h.blocks[:0], heightBlock{n: n}), 0
		return
	}
	k := h.blockOf(min(i, h.n-1))
	if b := &h.blocks[k]; b.heights != nil && b.n+n > 2*heightBlockLines {
		if n > heightBlockLines {
			at := h.split(k, i-b.first)
			h.blocks = slices.Insert(h.blocks, at, heightBlock{n: n})
			return
		}
		h.split(k, b.n/2)
		k = h.blockOf(min(i, h.n-1))
	}
	b := &h.blocks[k]
	b.n += n
	if b.heights != nil {
		b.heights = slices.Insert(b.heights, i-b.first, make([]int32, n)...)
	}
	h.moved(k)
}

// split cuts block k before its line j and returns the index of the
// block then starting there, which is k's own for its first line.
func (h *lineHeights) split(k, j int) int {
	h.placed = min(h.placed, k)
	b := h.blocks[k]
	if j == 0 {
		return k
	}
	if j == b.n {
		return k + 1
	}
	h.blocks = slices.Insert(h.blocks, k+1, measuredBlock(slices.Clone(b.heights[j:])))
	h.blocks[k] = measuredBlock(b.heights[:j])
	return k + 1
}

// measuredBlock is the block of the lines heights holds.
func measuredBlock(heights []int32) heightBlock {
	b := heightBlock{heights: heights, n: len(heights)}
	b.count(heights, 1)
	return b
}

// count adds the measured lines among heights to b's, or takes them out
// for a negative sign.
func (b *heightBlock) count(heights []int32, sign int) {
	for _, px := range heights {
		if px > 0 {
			b.measured += sign
			b.sum += sign * int(px)
		}
	}
}

func (h *lineHeights) remove(i, n int) {
	for n > 0 {
		k := h.blockOf(i)
		b := &h.blocks[k]
		j := i - b.first
		m := min(n, b.n-j)
		if b.heights != nil {
			measured, sum := b.measured, b.sum
			b.count(b.heights[j:j+m], -1)
			h.measured += b.measured - measured
			h.sum += b.sum - sum
			b.heights = slices.Delete(b.heights, j, j+m)
		}
		b.n -= m
		h.n -= m
		n -= m
		if b.n == 0 {
			h.blocks = slices.Delete(h.blocks, k, k+1)
			h.placed = min(h.placed, k)
			continue
		}
		h.moved(k)
	}
}

// reestimate makes the estimate the mean of the lines measured, the
// first time any was and each time their number doubled since, while they
// are few of the list's: later it holds, since a new one would move the
// scrollbar's thumb on its own. It reports whether the estimate changed.
func (h *lineHeights) reestimate() bool {
	if h.measured == 0 || h.measured < 2*h.sampled || h.sampled > 0 && h.measured*heightSampleShare > h.n {
		return false
	}
	h.sampled = h.measured
	mean := max(1, (h.sum+h.measured/2)/h.measured)
	if mean == h.estimate {
		return false
	}
	h.estimate = mean
	h.placed = 0
	return true
}
