package widget

import (
	"testing"
	"unsafe"

	"github.com/stubbedev/lys/lib/render"
)

// baseStructBudget is the size of the node every widget embeds, in
// bytes. It was 1360 before #577 moved the state a widget rarely needs
// into one lazily allocated pointer (nodeRare); the gate keeps it from
// growing back. A change that adds a field to node belongs in nodeRare
// unless every widget reads it at rest.
const baseStructBudget = 1112

// TestBaseStructBudget pins the base struct every widget allocates: each
// one carrying attached sheets, data attributes, anchors, callbacks and
// the rest as fields made a page's widgets cost 1.36 KB apiece (#577).
func TestBaseStructBudget(t *testing.T) {
	if got := unsafe.Sizeof(node{}); got > baseStructBudget {
		t.Errorf("a widget's base struct is %d bytes, budget %d: put the new field in nodeRare", got, baseStructBudget)
	}
}

// TestAPlainWidgetKeepsNoRareState pins the other half: a widget that
// sets none of the rare state allocates no nodeRare, so the bytes above
// are saved per widget and not merely moved.
func TestAPlainWidgetKeepsNoRareState(t *testing.T) {
	face := goldenFace(t)
	l := NewLabel(TextFace{Font: face, Px: 14}, "Name", 0)
	b := NewBox(Row, 0, 0)
	btn := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "Save", 0), 8, 6)
	b.Append(l, false)
	b.Append(btn, false)
	for _, w := range []Widget{l, b, btn} {
		if n := nodeOf(w); n != nil && n.rare != nil {
			t.Errorf("%T allocated its rare state at rest", w)
		}
	}
	ArrangeOwn(b, render.Rect{W: 300, H: 40})
	for _, w := range []Widget{l, b, btn} {
		if n := nodeOf(w); n != nil && n.rare != nil {
			t.Errorf("%T allocated its rare state laid out and inked", w)
		}
	}

	// A widget that uses one of them, and only then, carries it.
	l.SetOnClickWithin(func() {})
	if nodeOf(l).rare == nil {
		t.Fatal("a widget with a within-callback kept no rare state")
	}
	if nodeOf(b).rare != nil {
		t.Error("one widget's callback gave its sibling rare state")
	}
}
