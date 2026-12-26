package evdev

import (
	"slices"
	"testing"
)

func TestHoldersDropWhatOnlyOneDeviceHolds(t *testing.T) {
	var h Holders[string]
	h.Press("a", 1)
	h.Press("a", 1)
	h.Press("a", 2)
	h.Press("b", 2)
	h.Press("a", 3)
	h.Press("a", 4)
	h.Release(4)
	if got, want := h.Codes(), []uint32{3, 2, 1}; !slices.Equal(got, want) {
		t.Errorf("%v are held, want %v: each once, the last pressed first", got, want)
	}
	if got, want := h.HeldAlone("a"), []uint32{3, 1}; !slices.Equal(got, want) || !h.Holds(1) {
		t.Errorf("a alone holds %v, want %v, and still does", got, want)
	}
	if got, want := h.Drop("a"), []uint32{3, 1}; !slices.Equal(got, want) {
		t.Errorf("dropping a freed %v, want %v: 2 is still held by b and 4 was released", got, want)
	}
	if h.Holds(1) || !h.Holds(2) {
		t.Errorf("after a left, 1 held: %v, 2 held: %v; want only 2", h.Holds(1), h.Holds(2))
	}
	if got := h.Drop("a"); len(got) != 0 {
		t.Errorf("dropping a again freed %v", got)
	}
	h.Clear()
	if got := append(h.Drop("b"), h.Codes()...); len(got) != 0 {
		t.Errorf("a cleared list freed %v", got)
	}
}
