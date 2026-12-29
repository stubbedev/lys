package widget

import "github.com/stubbedev/lys/lib/render"

// standing is where the blocks show now, the zero Rect for one that does not.
func (e *BlockEditor) standing() []render.Rect {
	out := make([]render.Rect, len(e.places))
	for i, p := range e.places {
		if p.row != nil && !p.hidden {
			out[i] = p.Bounds()
		}
	}
	return out
}

// slide has the blocks move from where they stood: block i from from(i), which
// is the zero Rect for one to show at once.
func (e *BlockEditor) slide(from func(i int) render.Rect) {
	for i, p := range e.places {
		if was := from(i); was != (render.Rect{}) && !p.hidden {
			p.slideFrom(LayoutMotionSmooth, was)
			e.sliding = append(e.sliding, p)
		}
	}
}

// settleSlides has the blocks that still move be where they belong: nothing
// moves under what is typed.
func (e *BlockEditor) settleSlides() {
	for _, p := range e.sliding {
		p.still()
	}
	e.sliding = nil
}

// cameFrom is which block of before a move of n blocks from from to to is block
// i.
func cameFrom(i, from, to, n int) int {
	switch {
	case i >= to && i < to+n:
		return from + i - to
	case i >= to+n:
		i -= n
	}
	if i >= from {
		i += n
	}
	return i
}
