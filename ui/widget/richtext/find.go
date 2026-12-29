package richtext

import (
	"slices"
	"unicode"
)

// Range is a piece of a document, from Start up to End.
type Range struct{ Start, End Pos }

// Find is where query stands in the text of the blocks, in any case, in the
// order of the document; no two of them overlap.
func (d Doc) Find(query string) []Range {
	want := folded([]rune(query))
	if len(want) == 0 {
		return nil
	}
	var out []Range
	for i := range d.Len() {
		in := folded([]rune(d.Block(i).Text()))
		for at := 0; at+len(want) <= len(in); {
			if !slices.Equal(in[at:at+len(want)], want) {
				at++
				continue
			}
			out = append(out, Range{Pos{Block: i, Offset: at}, Pos{Block: i, Offset: at + len(want)}})
			at += len(want)
		}
	}
	return out
}

// folded is text without its case, rune for rune.
func folded(text []rune) []rune {
	for i, r := range text {
		text[i] = unicode.ToLower(r)
	}
	return text
}

// Swap puts plain text in place of a range, in the style it starts in, and
// returns the place after it.
func (d Doc) Swap(r Range, with string) (Doc, Pos) {
	style, _ := styleOf(d.Block(r.Start.Block), r.Start.Offset)
	return d.InsertText(r.Start, r.End, with, style)
}

// SwapAll is Swap for every range of at, which are in the order of the document
// and apart.
func (d Doc) SwapAll(at []Range, with string) Doc {
	for _, r := range slices.Backward(at) {
		d, _ = d.Swap(r, with)
	}
	return d
}
