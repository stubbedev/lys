package widget

// lineLayout is where a List's lines lie down its content: line i from
// top(i) for height(i), the gap to the next line below it. A line is a
// row, or as many of a grid's cells as share one.
type lineLayout interface {
	// resize makes it n lines long, added or dropped at the end.
	resize(n int)
	// insert puts n lines before line i.
	insert(i, n int)
	// remove drops n lines from line i on.
	remove(i, n int)
	// setGap sets the gap between lines.
	setGap(gap int)
	// top is line i's offset; the line after the last starts a gap past
	// the content's end.
	top(i int) int
	// height is how tall line i is, or counts as.
	height(i int) int
	// at is the line holding offset y, its gap included: one past the last
	// line below them all.
	at(y int) int
	// extent is the height of all lines, the gaps between them included.
	extent() int
	// step is the distance from one line's top to the next's a list of
	// usual lines has.
	step() int
	// page is how many lines a page of h px moves down from line i, or up
	// for a negative h.
	page(i, h int) int
}

// evenLines is the lines of a list whose rows share one height: their
// places are arithmetic, and a row costs it nothing.
type evenLines struct{ rowH, gap, n int }

func (e *evenLines) resize(n int)    { e.n = n }
func (e *evenLines) insert(_, n int) { e.n += n }
func (e *evenLines) remove(_, n int) { e.n -= n }
func (e *evenLines) setGap(gap int)  { e.gap = gap }
func (e *evenLines) top(i int) int   { return i * e.step() }
func (e *evenLines) height(int) int  { return e.rowH }
func (e *evenLines) extent() int     { return e.n*e.rowH + max(0, e.n-1)*e.gap }
func (e *evenLines) step() int       { return e.rowH + e.gap }

// at is the first line while the height is yet to be measured.
func (e *evenLines) at(y int) int {
	if e.step() <= 0 {
		return 0
	}
	return y / e.step()
}

func (e *evenLines) page(_, h int) int {
	if e.step() <= 0 {
		return 0
	}
	return max(h, -h) / e.step()
}
