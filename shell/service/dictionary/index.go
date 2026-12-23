package dictionary

import (
	"cmp"
	"slices"
	"sort"
)

// entry is one headword of an index and where its definition is.
type entry struct {
	headword string
	offset   uint64
	size     uint32
}

// spellings are texts end to end, ends saying where each does. An index
// file is at most maxIndexBytes, so uint32 numbers its bytes.
type spellings struct {
	text []byte
	ends []uint32
}

func (s *spellings) add(spelling string) {
	s.text = append(s.text, spelling...)
	s.ends = append(s.ends, uint32(len(s.text))) //nolint:gosec // see spellings
}

func (s *spellings) at(i int32) []byte {
	from := uint32(0)
	if i > 0 {
		from = s.ends[i-1]
	}
	return s.text[from:s.ends[i]]
}

// index is a dictionary's entries in a handful of arrays, however many
// there are, so that a collection has nothing in them to walk.
type index struct {
	// names are the entries' headwords in the order they were added, then
	// the other spellings entries are found by, others saying whose.
	names   spellings
	others  []int32
	offsets []uint64
	sizes   []uint32
	// order is the names by what they fold to, then by their entry.
	order []int32
}

func (x *index) len() int { return len(x.offsets) }

func (x *index) entry(i int32) entry {
	return entry{headword: string(x.names.at(i)), offset: x.offsets[i], size: x.sizes[i]}
}

// entryOf is the entry the name is a spelling of.
func (x *index) entryOf(name int32) int32 {
	if count := int32(x.len()); name >= count { //nolint:gosec // at most maxEntries
		return x.others[name-count]
	}
	return name
}

// find is the entries word names, case aside, in the order they were
// added.
func (x *index) find(word string) []int32 {
	folded := fold(word)
	foldedAt := func(i int) string { return fold(string(x.names.at(x.order[i]))) }
	var hits []int32
	for i := sort.Search(len(x.order), func(i int) bool { return foldedAt(i) >= folded }); i < len(x.order) && foldedAt(i) == folded; i++ {
		hits = append(hits, x.entryOf(x.order[i]))
	}
	slices.Sort(hits)
	return slices.Compact(hits)
}

// indexBuilder collects entries in the order they are read.
type indexBuilder struct {
	names, others spellings
	otherOf       []int32
	offsets       []uint64
	sizes         []uint32
}

// newIndexBuilder makes room for entries headwords of size bytes together.
func newIndexBuilder(entries, size int) *indexBuilder {
	return &indexBuilder{
		names:   spellings{text: make([]byte, 0, size), ends: make([]uint32, 0, entries)},
		offsets: make([]uint64, 0, entries),
		sizes:   make([]uint32, 0, entries),
	}
}

func (b *indexBuilder) len() int { return len(b.offsets) }

// add adds e, found by its headword and by other, its other spelling, ""
// for none.
func (b *indexBuilder) add(e entry, other string) {
	if other != "" && fold(other) != fold(e.headword) {
		b.others.add(other)
		b.otherOf = append(b.otherOf, int32(b.len())) //nolint:gosec // at most maxEntries
	}
	b.names.add(e.headword)
	b.offsets = append(b.offsets, e.offset)
	b.sizes = append(b.sizes, e.size)
}

// index is the entries added, their names in order.
func (b *indexBuilder) index() index {
	x := index{
		names: spellings{
			text: make([]byte, 0, len(b.names.text)+len(b.others.text)),
			ends: make([]uint32, 0, len(b.names.ends)+len(b.others.ends)),
		},
		others:  slices.Clone(b.otherOf),
		offsets: slices.Clone(b.offsets),
		sizes:   slices.Clone(b.sizes),
	}
	folded := spellings{text: make([]byte, 0, cap(x.names.text)), ends: make([]uint32, 0, cap(x.names.ends))}
	for _, s := range [...]*spellings{&b.names, &b.others} {
		for i := range s.ends {
			name := string(s.at(int32(i)))
			x.names.add(name)
			folded.add(fold(name))
		}
	}
	x.order = make([]int32, len(x.names.ends))
	for i := range x.order {
		x.order[i] = int32(i)
	}
	slices.SortFunc(x.order, func(l, r int32) int {
		return cmp.Or(slices.Compare(folded.at(l), folded.at(r)), cmp.Compare(x.entryOf(l), x.entryOf(r)))
	})
	return x
}
