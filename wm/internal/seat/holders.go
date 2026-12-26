package seat

import "slices"

type holding[D comparable] struct {
	by   D
	code uint32
}

type Holders[D comparable] struct {
	held []holding[D]
}

func (h *Holders[D]) Press(by D, code uint32) {
	if p := (holding[D]{by, code}); !slices.Contains(h.held, p) {
		h.held = append(h.held, p)
	}
}

func (h *Holders[D]) Release(code uint32) {
	h.held = slices.DeleteFunc(h.held, func(p holding[D]) bool { return p.code == code })
}

func (h *Holders[D]) Holds(code uint32) bool {
	return slices.ContainsFunc(h.held, func(p holding[D]) bool { return p.code == code })
}

func (h *Holders[D]) Drop(by D) (heldAlone []uint32) {
	for _, p := range slices.Backward(h.held) {
		if p.by == by {
			heldAlone = append(heldAlone, p.code)
		}
	}
	h.held = slices.DeleteFunc(h.held, func(p holding[D]) bool { return p.by == by })
	return slices.DeleteFunc(heldAlone, h.Holds)
}

func (h *Holders[D]) Clear() {
	clear(h.held)
	h.held = h.held[:0]
}
