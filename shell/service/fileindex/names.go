package fileindex

import (
	"iter"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/intconv"
)

// Child is one name a directory listing keeps.
type Child struct {
	Name string
	Dir  bool
}

// Names are the children of one directory in the order they were listed.
// One string holds every name, so fifty thousand files are a few
// allocations a directory rather than one each. They are never written
// again: whoever holds them reads what was listed.
type Names struct {
	text string
	// ends is where each name ends in text, with isDir set for a
	// directory.
	ends []uint32
}

// isDir marks a directory in Names.ends; the names of one directory stay
// far below what is left.
const isDir = 1 << 31

// NamesOf packs children.
func NamesOf(children ...Child) Names {
	var p packer
	for _, c := range children {
		p.add(c.Name, c.Dir)
	}
	return p.names()
}

// Len is how many names there are.
func (n Names) Len() int { return len(n.ends) }

// At is the i-th child, its name lying in n's memory.
func (n Names) At(i int) Child {
	start, end := span(n.ends, i)
	return Child{Name: n.text[start:end], Dir: n.ends[i]&isDir != 0}
}

// span is where the i-th name lies in the text ends mark.
func span(ends []uint32, i int) (start, end uint32) {
	if i > 0 {
		start = ends[i-1] &^ isDir
	}
	return start, ends[i] &^ isDir
}

// All are the children with their places.
func (n Names) All() iter.Seq2[int, Child] {
	return func(yield func(int, Child) bool) {
		start := uint32(0)
		for i, end := range n.ends {
			at := end &^ isDir
			if !yield(i, Child{Name: n.text[start:at], Dir: end&isDir != 0}) {
				return
			}
			start = at
		}
	}
}

// first are the first count names of n, in memory of their own.
func (n Names) first(count int) Names {
	var p packer
	for i, c := range n.All() {
		if i == count {
			break
		}
		p.add(c.Name, c.Dir)
	}
	return p.names()
}

// packer gathers names, over memory reused from one listing to the next.
type packer struct {
	text []byte
	ends []uint32
}

func (p *packer) reset() { p.text, p.ends = p.text[:0], p.ends[:0] }

func (p *packer) add(name string, dir bool) {
	p.text = append(p.text, name...)
	p.end(dir)
}

// name is the i-th name gathered.
func (p *packer) name(i int) []byte {
	start, end := span(p.ends, i)
	return p.text[start:end]
}

func (p *packer) end(dir bool) {
	end := intconv.Clamp[uint32](len(p.text))
	if dir {
		end |= isDir
	}
	p.ends = append(p.ends, end)
}

// names are those gathered, in memory of their own size.
func (p *packer) names() Names {
	ends := make([]uint32, len(p.ends))
	copy(ends, p.ends)
	return Names{text: string(p.text), ends: ends}
}

// appendFold appends name lower-cased, as strings.ToLower has it: what a
// search compares.
func appendFold(dst []byte, name string) []byte {
	for i, r := range name {
		if r < utf8.RuneSelf {
			c := name[i]
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			dst = append(dst, c)
			continue
		}
		dst = utf8.AppendRune(dst, unicode.ToLower(r))
	}
	return dst
}
