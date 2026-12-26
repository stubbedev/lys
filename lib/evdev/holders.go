package evdev

import "slices"

type holding[D comparable] struct {
	by   D
	code uint32
}

// Holders is which devices hold which keys or buttons down, as whoever gets
// their events sees it: a release from one of them lets the code go for all.
type Holders[D comparable] struct {
	held []holding[D]
}

// Press adds by to the devices that hold code.
func (h *Holders[D]) Press(by D, code uint32) {
	if p := (holding[D]{by, code}); !slices.Contains(h.held, p) {
		h.held = append(h.held, p)
	}
}

// Release lets code go for every device.
func (h *Holders[D]) Release(code uint32) {
	h.held = slices.DeleteFunc(h.held, func(p holding[D]) bool { return p.code == code })
}

// Holds is whether any device holds code.
func (h *Holders[D]) Holds(code uint32) bool {
	return slices.ContainsFunc(h.held, func(p holding[D]) bool { return p.code == code })
}

// Codes are the codes held, the last one pressed first.
func (h *Holders[D]) Codes() []uint32 {
	var codes []uint32
	for _, p := range slices.Backward(h.held) {
		if !slices.Contains(codes, p.code) {
			codes = append(codes, p.code)
		}
	}
	return codes
}

// HeldAlone are the codes only by holds, the last one pressed first.
func (h *Holders[D]) HeldAlone(by D) []uint32 {
	var codes []uint32
	for _, p := range slices.Backward(h.held) {
		if p.by == by && !slices.ContainsFunc(h.held, func(o holding[D]) bool { return o.code == p.code && o.by != by }) {
			codes = append(codes, p.code)
		}
	}
	return codes
}

// Drop forgets by and returns the codes it alone held.
func (h *Holders[D]) Drop(by D) []uint32 {
	codes := h.HeldAlone(by)
	h.held = slices.DeleteFunc(h.held, func(p holding[D]) bool { return p.by == by })
	return codes
}

// Clear forgets every device.
func (h *Holders[D]) Clear() {
	clear(h.held)
	h.held = h.held[:0]
}
