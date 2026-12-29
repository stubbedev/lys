package diff

import (
	"slices"
	"strings"
)

// Merge is base with the changes both a and b made to it, or false where
// the two changed the same lines, or put lines in the same place, and not
// alike. The lines of the one stand next to the lines of the other only
// where each changed some that were there before.
func Merge(base, a, b string) (merged string, ok bool) {
	left, right := Lines(base, a), Lines(base, b)
	var out strings.Builder
	out.Grow(len(a) + len(b))
	kept, i, j := 0, 0, 0
	take := func(d *Diff, c Change) {
		writeLines(&out, d.Old[kept:c.Old.From])
		writeLines(&out, d.New[c.New.From:c.New.To])
		kept = c.Old.To
	}
	for i < len(left.Changes) || j < len(right.Changes) {
		switch {
		case j == len(right.Changes) || i < len(left.Changes) && left.Changes[i].Old.clearOf(right.Changes[j].Old):
			take(left, left.Changes[i])
			i++
		case i == len(left.Changes) || right.Changes[j].Old.clearOf(left.Changes[i].Old):
			take(right, right.Changes[j])
			j++
		case left.puts(i, right, j):
			take(left, left.Changes[i])
			i, j = i+1, j+1
		default:
			return "", false
		}
	}
	writeLines(&out, left.Old[kept:])
	return out.String(), true
}

// clearOf reports that s ends before o begins, with something of the old
// text telling which comes first.
func (s Span) clearOf(o Span) bool {
	return s.To < o.From || s.To == o.From && !s.Empty() && !o.Empty()
}

// puts reports that change i of d and change j of o do the same.
func (d *Diff) puts(i int, o *Diff, j int) bool {
	c, with := d.Changes[i], o.Changes[j]
	return c.Old == with.Old && slices.Equal(d.New[c.New.From:c.New.To], o.New[with.New.From:with.New.To])
}

func writeLines(out *strings.Builder, lines []string) {
	for _, line := range lines {
		out.WriteString(line)
	}
}
