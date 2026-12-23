package xkb

import "iter"

const invalidComposeLocale = 679

// ComposeEntry is one compose sequence of a table.
type ComposeEntry struct {
	Sequence []Keysym
	Sym      Keysym
	UTF8     string
}

// Entries yields every sequence of the table, ordered by keysym at each step
// of the sequence. An entry's Sequence is reused between steps: clone it to
// keep it.
func (t *ComposeTable) Entries() iter.Seq[ComposeEntry] {
	return func(yield func(ComposeEntry) bool) {
		t.walk(composeRoot, nil, yield)
	}
}

func (t *ComposeTable) walk(node uint32, seq []Keysym, yield func(ComposeEntry) bool) bool {
	first := t.nodes[node].from
	for i, child := range t.children(node) {
		next := append(seq, child.key)
		if child.leaf {
			if !yield(ComposeEntry{Sequence: next, Sym: child.sym, UTF8: t.textOf(child)}) {
				return false
			}
			continue
		}
		if !t.walk(first+uint32(i), next, yield) {
			return false
		}
	}
	return true
}

// Table is the table the state runs on.
func (s *ComposeState) Table() *ComposeTable { return s.table }
