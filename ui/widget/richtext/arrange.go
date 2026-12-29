package richtext

import "slices"

// Blocks are the blocks of a document from From up to To, which is not one.
type Blocks struct{ From, To int }

// Len is how many there are.
func (r Blocks) Len() int { return r.To - r.From }

// Has reports whether block i is one of them.
func (r Blocks) Has(i int) bool { return i >= r.From && i < r.To }

// Whole is r with what stands in the items it ends with.
func (d Doc) Whole(r Blocks) Blocks {
	bs := d.all()
	last := bs[r.To-1]
	for r.To < len(bs) && bs[r.To].Quotes == last.Quotes && bs[r.To].Depth > last.Depth {
		r.To++
	}
	return r
}

// Landing is where blocks go: before block Before, or after them all for the
// number of blocks, and in Depth list items.
type Landing struct{ Before, Depth int }

// Depths are the least and the most list items that r may stand in once it is
// put before block before: those of the block it comes under, and that block
// too where it is an item, but no fewer than what then follows it needs.
func (d Doc) Depths(r Blocks, before int) (least, most int) {
	bs := d.all()
	above, below := before-1, before
	if above >= r.From && above < r.To {
		above = r.From - 1
	}
	if r.Has(below) {
		below = r.To
	}
	if above < 0 {
		return 0, 0
	}
	most = bs[above].Depth
	if bs[above].Kind.Holds() {
		most++
	}
	if below < len(bs) && bs[below].Quotes == bs[above].Quotes {
		least = bs[below].Depth
		if bs[r.From].Kind.Holds() && !bs[below].Kind.Holds() {
			least--
		}
	}
	return min(max(least, 0), most), most
}

// Move puts the blocks r where to says, returning where they are then. They
// stand in the quotes that the blocks on both sides of them are in, besides
// their own.
func (d Doc) Move(r Blocks, to Landing) (Doc, Blocks) {
	bs := d.all()
	moved := slices.Clone(bs[r.From:r.To])
	rest := slices.Concat(bs[:r.From], bs[r.To:])
	at := to.Before
	switch {
	case at >= r.To:
		at -= r.Len()
	case at > r.From:
		at = r.From
	}
	by := to.Depth - moved[0].Depth
	quotes := 0
	if at > 0 && at < len(rest) {
		quotes = min(rest[at-1].Quotes, rest[at].Quotes)
	}
	for i := range moved {
		moved[i].Depth = max(moved[i].Depth+by, 0)
		moved[i].Quotes = max(moved[i].Quotes, quotes)
	}
	return d.of(nested(slices.Insert(rest, at, moved...))), Blocks{From: at, To: at + r.Len()}
}

// Step is where r goes one block up, or down with a dir of 1, past what stands
// in that block too; false at the end of the document.
func (d Doc) Step(r Blocks, dir int) (Landing, bool) {
	bs := d.all()
	depth := bs[r.From].Depth
	if dir > 0 {
		if r.To >= len(bs) {
			return Landing{}, false
		}
		next := d.Whole(Blocks{From: r.To, To: r.To + 1})
		return d.landing(r, next.To, depth), true
	}
	if r.From == 0 {
		return Landing{}, false
	}
	at := r.From - 1
	for at > 0 && bs[at].Depth > depth && bs[at].Quotes == bs[at-1].Quotes {
		at--
	}
	return d.landing(r, at, depth), true
}

// landing is before block before in as near depth items as it allows.
func (d Doc) landing(r Blocks, before, depth int) Landing {
	least, most := d.Depths(r, before)
	return Landing{Before: before, Depth: min(max(depth, least), most)}
}

// Duplicate puts a copy of r under it, returning where that is.
func (d Doc) Duplicate(r Blocks) (Doc, Blocks) {
	copies := slices.Clone(d.all()[r.From:r.To])
	for i := range copies {
		copies[i] = copies[i].fresh()
	}
	return d.of(nested(slices.Insert(slices.Clone(d.all()), r.To, copies...))), Blocks{From: r.To, To: r.To + r.Len()}
}

// Without is the document without the blocks r.
func (d Doc) Without(r Blocks) Doc {
	return d.of(nested(slices.Concat(d.all()[:r.From], d.all()[r.To:])))
}
