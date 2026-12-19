package onerender

import "math"

// A signature of the state a paint reads that no layout or tree change
// records: what the user has done to controls and the interaction state
// around them. Two paints of a page whose layout, scrolls and signature agree
// make the same list.

type sigHash uint64

const (
	sigOffset sigHash = 14695981039346656037
	sigPrime  sigHash = 1099511628211
)

func (h sigHash) u(v uint64) sigHash {
	for i := 0; i < 8; i++ {
		h = (h ^ sigHash(byte(v>>(8*i)))) * sigPrime
	}
	return h
}

func (h sigHash) f(v float64) sigHash { return h.u(math.Float64bits(v)) }

func (h sigHash) b(v bool) sigHash {
	if v {
		return h.u(1)
	}
	return h.u(0)
}

func (h sigHash) s(v string) sigHash {
	h = h.u(uint64(len(v)))
	for i := 0; i < len(v); i++ {
		h = (h ^ sigHash(v[i])) * sigPrime
	}
	return h
}

// controlSig returns the signature of the controls and the interaction state
// of the page. It is the same for the same state however the controls are
// ordered in memory.
func (p *Page) controlSig() uint64 {
	h := sigOffset
	if s := p.sel; s != nil {
		// the highlight of the selected document text
		h = h.u(uint64(s.anchor.Node)).u(uint64(s.anchor.Offset)).u(uint64(s.focus.Node)).u(uint64(s.focus.Offset)).b(s.dragging)
	}
	f := p.forms
	if f == nil {
		return uint64(h)
	}
	if in := f.in; in != nil {
		h = h.u(uint64(in.focus)).b(in.focusKeyboard).u(uint64(in.hover)).u(uint64(in.active)).
			u(uint64(in.open)).u(uint64(in.hi)).b(in.pageBlurred).u(uint64(in.drag)).u(uint64(in.dragRange)).
			b(p.CaretVisible())
	}
	var sum uint64
	for id, c := range f.ctls {
		x := sigOffset.u(uint64(id)).u(uint64(c.kind)).s(c.typ).f(c.w).f(c.h).f(c.autoW).f(c.autoH).
			s(c.value).b(c.checked).b(c.indet).u(uint64(c.selA)).u(uint64(c.selF)).
			f(c.scrollL).f(c.scrollT).u(uint64(c.selIndex)).s(c.shown)
		for _, i := range c.selSet {
			x = x.u(uint64(i))
		}
		if c.comp != nil {
			x = x.u(1).u(uint64(c.comp.at)).s(c.comp.text).u(uint64(c.comp.caret))
		}
		sum += uint64(x) // order-free: map iteration order must not matter
	}
	return uint64(h) ^ sum*0x9e3779b97f4a7c15
}
