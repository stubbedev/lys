package htmlview

import (
	"unicode/utf16"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/third_party/onerender"
)

// textMark is a place in a text node found before, from which the next is
// found: positions count UTF-16 units, and text is read by the byte.
type textMark struct {
	at   onerender.TextPosition
	byte int
}

// byteOf is where at lies in its text node, the start of the character there.
func (d *Document) byteOf(at onerender.TextPosition) int {
	s, m := d.page.Tree().Text(at.Node), d.sel.mark
	if m.at.Node != at.Node || m.byte > len(s) {
		m = textMark{at: onerender.TextPosition{Node: at.Node}}
	}
	for m.at.Offset < at.Offset && m.byte < len(s) {
		r, size := utf8.DecodeRuneInString(s[m.byte:])
		m.at.Offset, m.byte = m.at.Offset+utf16.RuneLen(r), m.byte+size
	}
	for m.at.Offset > at.Offset && m.byte > 0 {
		r, size := utf8.DecodeLastRuneInString(s[:m.byte])
		m.at.Offset, m.byte = m.at.Offset-utf16.RuneLen(r), m.byte-size
	}
	d.sel.mark = m
	return m.byte
}

// endOf is the end of a text node.
func (d *Document) endOf(node onerender.NodeID) onerender.TextPosition {
	units := 0
	for _, r := range d.page.Tree().Text(node) {
		units += utf16.RuneLen(r)
	}
	return onerender.TextPosition{Node: node, Offset: units}
}

// stepReach is how many bytes about a position a step reads first.
const stepReach = 64

// stepped is where step takes at in the text of its node, of which it is given
// as much about at as it goes over.
func (d *Document) stepped(at onerender.TextPosition, step func(rs []rune, r int) int) onerender.TextPosition {
	s, b := d.page.Tree().Text(at.Node), d.byteOf(at)
	for reach := stepReach; ; reach *= 4 {
		from, to := readFrom(s, b-reach), min(b+reach, len(s))
		for to < len(s) && !utf8.RuneStart(s[to]) {
			to++
		}
		if from > b {
			continue
		}
		rs, r := []rune(s[from:to]), utf8.RuneCountInString(s[from:b])
		next := step(rs, r)
		if next == 0 && from > 0 || next == len(rs) && to < len(s) {
			continue
		}
		for ; r < next; r++ {
			at.Offset += utf16.RuneLen(rs[r])
		}
		for ; r > next; r-- {
			at.Offset -= utf16.RuneLen(rs[r-1])
		}
		return at
	}
}

// readFrom is the first place in s from from on where what comes before does
// not change how the text is read.
func readFrom(s string, from int) int {
	if from <= 0 {
		return 0
	}
	for from < len(s) && !utf8.RuneStart(s[from]) {
		from++
	}
	before, _ := utf8.DecodeLastRuneInString(s[:from])
	for from < len(s) {
		r, size := utf8.DecodeRuneInString(s[from:])
		if text.Parts(before, r) {
			break
		}
		before, from = r, from+size
	}
	return from
}
