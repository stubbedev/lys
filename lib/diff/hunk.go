package diff

import (
	"fmt"
	"strconv"
	"strings"
)

// Hunk is changes near one another, and the unchanged lines shown
// around them: every line of Old and New, changed or not.
type Hunk struct {
	Old, New Span
	Changes  []Change
}

// Hunks are the changes with up to context unchanged lines before and
// after each; changes whose context meets are one hunk.
func (d *Diff) Hunks(context int) []Hunk {
	var out []Hunk
	for i, c := range d.Changes {
		if n := len(out); n > 0 && c.Old.From-d.Changes[i-1].Old.To <= 2*context {
			out[n-1].Changes = append(out[n-1].Changes, c)
			continue
		}
		out = append(out, Hunk{Changes: []Change{c}})
	}
	for i := range out {
		h := &out[i]
		first, last := h.Changes[0], h.Changes[len(h.Changes)-1]
		before := min(context, first.Old.From)
		after := min(context, len(d.Old)-last.Old.To)
		h.Old = Span{first.Old.From - before, last.Old.To + after}
		h.New = Span{first.New.From - before, last.New.To + after}
	}
	return out
}

// Header is the line a patch heads the hunk with, without its line
// break.
func (h Hunk) Header() string {
	return fmt.Sprintf("@@ -%s +%s @@", patchRange(h.Old), patchRange(h.New))
}

// patchRange is s as a patch counts lines: from one, an empty range at
// the line before it.
func patchRange(s Span) string {
	switch s.Len() {
	case 0:
		return fmt.Sprintf("%d,0", s.From)
	case 1:
		return strconv.Itoa(s.From + 1)
	}
	return fmt.Sprintf("%d,%d", s.From+1, s.Len())
}

// The marks a patch begins its lines with.
const (
	keptMark    = ' '
	removedMark = '-'
	addedMark   = '+'
)

const noNewline = "\n\\ No newline at end of file\n"

// Patch is the differences as a unified patch between files named
// before and after, with context unchanged lines around each; "" for
// equal texts.
func (d *Diff) Patch(before, after string, context int) string {
	if len(d.Changes) == 0 {
		return ""
	}
	return fmt.Sprintf("--- %s\n+++ %s\n", before, after) + d.Unified(context)
}

// Unified is the hunks of a patch without the names of its files, for a
// reader who knows which file changed; "" for equal texts.
func (d *Diff) Unified(context int) string {
	var b strings.Builder
	put := func(mark byte, lines []string) {
		for _, l := range lines {
			b.WriteByte(mark)
			b.WriteString(l)
			if !strings.HasSuffix(l, "\n") {
				b.WriteString(noNewline)
			}
		}
	}
	for _, h := range d.Hunks(context) {
		b.WriteString(h.Header())
		b.WriteByte('\n')
		at := h.Old.From
		for _, c := range h.Changes {
			put(keptMark, d.Old[at:c.Old.From])
			put(removedMark, d.Old[c.Old.From:c.Old.To])
			put(addedMark, d.New[c.New.From:c.New.To])
			at = c.Old.To
		}
		put(keptMark, d.Old[at:h.Old.To])
	}
	return b.String()
}

// Without is the new text with the changes of h taken back.
func (d *Diff) Without(h Hunk) string {
	var b strings.Builder
	put := func(lines []string) {
		for _, l := range lines {
			b.WriteString(l)
		}
	}
	at := 0
	for _, c := range h.Changes {
		put(d.New[at:c.New.From])
		put(d.Old[c.Old.From:c.Old.To])
		at = c.New.To
	}
	put(d.New[at:])
	return b.String()
}
