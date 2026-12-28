package widget

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
)

type modsHeard struct {
	node
	heard []string
	mods  Mods
}

func (w *modsHeard) Measure(Axis, int) Sizes { return FixedSizes(10) }
func (w *modsHeard) Paint(*render.Canvas)    {}
func (w *modsHeard) HitTest(p Point) Widget  { return w.HitLeaf(w, p) }
func (w *modsHeard) HoldMods(mods Mods)      { w.mods = mods; w.heard = append(w.heard, "mods") }
func (w *modsHeard) SetPressed(on bool)      { w.heard = append(w.heard, "pressed") }
func (w *modsHeard) DragMove(Point)          { w.heard = append(w.heard, "drag") }

func TestAPressedWidgetHearsTheModifiersHeld(t *testing.T) {
	w := &modsHeard{}
	arrangeStill(t, w, 10, 10)
	r := &Router{Root: w}
	at := Point{X: 5, Y: 5}
	r.Move(at)
	r.HoldMods(ModShift)
	if len(w.heard) != 0 {
		t.Fatalf("heard %v before a press", w.heard)
	}
	r.Press(evdev.BTNLeft, at, ModShift, 0)
	if w.mods != ModShift {
		t.Errorf("holds %v at the press, want Shift", w.mods)
	}
	r.HoldMods(ModShift)
	r.HoldMods(ModAlt)
	r.Move(Point{X: 6, Y: 5})
	if want := []string{"mods", "pressed", "mods", "drag"}; w.mods != ModAlt || !slices.Equal(w.heard, want) {
		t.Errorf("heard %v holding %v, want %v holding Alt", w.heard, w.mods, want)
	}
	r.Release(evdev.BTNLeft, at, 0)
	r.HoldMods(0)
	if w.mods != ModAlt {
		t.Error("a widget let go of still hears the modifiers")
	}
}
