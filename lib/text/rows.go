package text

import "github.com/stubbedev/lys/lib/third_party/typesetting/segmenter"

// RowFill breaks a line into rows, each as long as fits. It is stepped
// through the places where the line may break, and at last to its end.
type RowFill struct {
	// Breaks are where the rows after the first begin.
	Breaks []int
	// Start is where the row that is being filled begins.
	Start int
	// SplitWords breaks between grapheme clusters what fits no row on its
	// own; it runs past the row otherwise.
	SplitWords bool

	end int
}

// Step takes the line up to end into the rows. fits reports whether the
// runes from start to end fit the row that is being filled.
func (f *RowFill) Step(line []rune, end int, fits func(start, end int) bool) {
	if f.end > f.Start && !fits(f.Start, end) {
		f.breakAt(f.end)
	}
	if f.SplitWords {
		f.split(line, end, fits)
	}
	f.end = end
}

func (f *RowFill) breakAt(at int) {
	f.Breaks = append(f.Breaks, at)
	f.Start = at
}

// split breaks what is left of the line up to end into rows of as many
// clusters as fit, and at least one.
func (f *RowFill) split(line []rune, end int, fits func(start, end int) bool) {
	for !fits(f.Start, end) {
		at := NextCluster(line, f.Start)
		for at < end {
			next := NextCluster(line, at)
			if !fits(f.Start, next) {
				break
			}
			at = next
		}
		if at >= end {
			return
		}
		f.breakAt(at)
	}
}

// Hangs reports whether r is a space that takes no room at the end of a row.
func Hangs(r rune) bool { return r == ' ' || r == '\t' }

// Wrapper breaks lines between words. Its storage serves the next line.
type Wrapper struct{ seg segmenter.Segmenter }

// AppendBreaks appends to breaks where the rows of line after the first
// begin: at the last break opportunity (UAX #14) that fits, and inside a
// word where that is wider than a row. fits reports whether the runes from
// start to end fit a row. The spaces a row ends with hang past it, and fits
// is asked without them.
func (w *Wrapper) AppendBreaks(breaks []int, line []rune, fits func(start, end int) bool) []int {
	hanging := func(start, end int) bool {
		for end > start && Hangs(line[end-1]) {
			end--
		}
		return fits(start, end)
	}
	if hanging(0, len(line)) {
		return breaks
	}
	w.seg.Init(line)
	fill := RowFill{Breaks: breaks, SplitWords: true}
	for it := w.seg.LineIterator(); it.Next(); {
		opportunity := it.Line()
		fill.Step(line, opportunity.Offset+len(opportunity.Text), hanging)
	}
	return fill.Breaks
}
