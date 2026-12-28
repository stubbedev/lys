// Package diff compares two texts line by line, and two lines word by
// word: what changed as a list of changes, the hunks a reader is shown,
// the patch another program applies, and a text with one hunk of it
// taken back.
package diff

import "strings"

// Span is the lines [From, To) of a text, or the runes of a line.
type Span struct{ From, To int }

// Len is how many lines or runes the span holds.
func (s Span) Len() int { return s.To - s.From }

// Empty reports a span holding nothing: a place between two lines.
func (s Span) Empty() bool { return s.From == s.To }

func (s Span) shifted(by int) Span { return Span{s.From + by, s.To + by} }

// Change is the old lines that went and the new lines that stand where
// they stood; one of the two may be empty, never both. The lines between
// one change and the next are the same in both texts.
type Change struct{ Old, New Span }

// Diff is two texts compared.
type Diff struct {
	// Old and New are the texts' lines, each with the line break ending
	// it: the last has none where its text ends without one.
	Old, New []string
	// Changes are what differs, in order.
	Changes []Change
}

// Lines compares the text before with the text after by lines.
func Lines(before, after string) *Diff {
	d := &Diff{Old: splitLines(before), New: splitLines(after)}
	a, b := intern(d.Old, d.New)
	d.Changes = changes(a, b)
	d.settle(a, b)
	return d
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.SplitAfter(s, "\n")
	if last := len(lines) - 1; lines[last] == "" {
		lines = lines[:last]
	}
	return lines
}

// Counts is how many lines went and how many came.
func (d *Diff) Counts() (removed, added int) {
	for _, c := range d.Changes {
		removed += c.Old.Len()
		added += c.New.Len()
	}
	return removed, added
}

// settle moves each change that only adds or only removes lines, among
// the places it reads the same at, to the one a reader expects: where
// it starts and what follows it stand least indented, the last of equals.
func (d *Diff) settle(a, b []int) {
	for i := range d.Changes {
		c := &d.Changes[i]
		ids, lines, at := b, d.New, c.New
		if c.New.Empty() {
			ids, lines, at = a, d.Old, c.Old
		} else if !c.Old.Empty() {
			continue
		}
		up := at.From
		if i > 0 {
			up = c.Old.From - d.Changes[i-1].Old.To - 1
		}
		down := len(ids) - at.To
		if i+1 < len(d.Changes) {
			down = d.Changes[i+1].Old.From - c.Old.To - 1
		}
		best, bestCost := 0, boundaryCost(lines, at)
		for by := -1; -by <= up && ids[at.From+by] == ids[at.To+by]; by-- {
			if cost := boundaryCost(lines, at.shifted(by)); cost < bestCost {
				best, bestCost = by, cost
			}
		}
		for by := 1; by <= down && ids[at.From+by-1] == ids[at.To+by-1]; by++ {
			if cost := boundaryCost(lines, at.shifted(by)); cost < bestCost || cost == bestCost && by > best {
				best, bestCost = by, cost
			}
		}
		c.Old, c.New = c.Old.shifted(best), c.New.shifted(best)
	}
}

// boundaryCost is how deep in the text the lines at start and what
// follows them stand.
func boundaryCost(lines []string, at Span) int {
	cost := indentOf(lines[at.From])
	if at.To < len(lines) {
		cost += indentOf(lines[at.To])
	}
	return cost
}

// indentOf is how many columns of space line begins with, a tab
// counting as tabColumns; a blank line stands at the margin.
func indentOf(line string) int {
	const tabColumns = 4
	n := 0
	for _, r := range line {
		switch r {
		case ' ':
			n++
		case '\t':
			n += tabColumns
		case '\n', '\r':
			return 0
		default:
			return n
		}
	}
	return 0
}
