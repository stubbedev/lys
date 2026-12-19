package htmlwidget

import (
	"image/color"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

const linksDoc = `<style>a:hover{background:#ff0000}</style><body style="margin:0;font:16px sans-serif">` +
	`<a href="https://example.com/one" style="display:block;height:40px">one</a>` +
	`<p style="margin:0;height:40px">between</p>` +
	`<a href="https://example.com/two" style="display:block;height:40px">two</a>`

func painted(v *View, x, y int) color.RGBA {
	const w, h = 300, 120
	buf := make([]byte, render.Stride(w)*h)
	v.Paint(render.New(buf, render.Stride(w), w, h))
	i := y*render.Stride(w) + x*4
	return color.RGBA{R: buf[i+2], G: buf[i+1], B: buf[i], A: buf[i+3]}
}

func TestALinkTakesItsHoverStyleUnderThePointerAndLosesItAfter(t *testing.T) {
	v := newView(t, &host{}, 1)
	shown(t, v, linksDoc, 300)
	onLink, between := widget.Point{X: 200, Y: 20}, widget.Point{X: 200, Y: 60}
	if got := painted(v, onLink.X, onLink.Y); got == red {
		t.Fatal("the link is red before the pointer reaches it")
	}
	v.HoverMove(onLink)
	if got := painted(v, onLink.X, onLink.Y); got != red {
		t.Errorf("under the pointer the link reads %v, want its :hover red", got)
	}
	v.HoverMove(between)
	if got := painted(v, onLink.X, onLink.Y); got == red {
		t.Error("the pointer moved off the link and it stayed red")
	}
	v.HoverMove(onLink)
	v.SetHovered(false)
	if got := painted(v, onLink.X, onLink.Y); got == red {
		t.Error("the pointer left the view and the link stayed red")
	}
}

func TestTabStepsThroughTheLinksWithARingAndEnterOpensTheFocusedOne(t *testing.T) {
	h := &host{}
	v := newView(t, h, 1)
	shown(t, v, linksDoc, 300)
	unfocused := painted(v, 1, 1)
	if ring, _ := v.FocusRing(); ring != v.Bounds() {
		t.Fatalf("with no link focused the ring goes around %v, want the view %v", ring, v.Bounds())
	}
	var rings []render.Rect
	for range 2 {
		if !v.TrapTab(widget.FocusForward) {
			t.Fatal("Tab left the view with a link still to focus")
		}
		ring, _ := v.FocusRing()
		rings = append(rings, ring)
		v.KeyAction(widget.KeyEnter, 0)
	}
	if want := []string{"https://example.com/one", "https://example.com/two"}; !slices.Equal(h.links, want) {
		t.Errorf("Enter on each focused link opened %q, want %q", h.links, want)
	}
	if want := (render.Rect{W: 300, H: 40}); rings[0] != want || rings[1] != (render.Rect{Y: 80, W: 300, H: 40}) {
		t.Errorf("the rings went around %v, want each link's box", rings)
	}
	if got := painted(v, 1, 1); got != unfocused {
		t.Errorf("a focused link's corner reads %v, unfocused %v: the page drew a ring of its own", got, unfocused)
	}
	if v.TrapTab(widget.FocusForward) {
		t.Error("Tab past the last link kept the focus in the view")
	}
	if ring, _ := v.FocusRing(); ring != v.Bounds() {
		t.Errorf("past the last link the ring goes around %v, want the view", ring)
	}
	v.KeyAction(widget.KeyEnter, 0)
	if len(h.links) != 2 {
		t.Errorf("Enter with no link focused opened %q", h.links[2:])
	}
}

func TestShiftTabStepsBackThroughTheLinksAndLeavesFromTheFirst(t *testing.T) {
	h := &host{}
	v := newView(t, h, 1)
	shown(t, v, linksDoc, 300)
	for range 2 {
		if !v.TrapTab(widget.FocusBackward) {
			t.Fatal("Shift+Tab left the view with a link still to focus")
		}
		v.KeyAction(widget.KeyEnter, 0)
	}
	if want := []string{"https://example.com/two", "https://example.com/one"}; !slices.Equal(h.links, want) {
		t.Errorf("Enter on each link Shift+Tab focused opened %q, want %q", h.links, want)
	}
	if v.TrapTab(widget.FocusBackward) {
		t.Error("Shift+Tab past the first link kept the focus in the view")
	}
	if ring, _ := v.FocusRing(); ring != v.Bounds() {
		t.Errorf("past the first link the ring goes around %v, want the view", ring)
	}
}

func TestTabAndShiftTabTurnBackAtTheLinkTheFocusIsOn(t *testing.T) {
	h := &host{}
	v := newView(t, h, 1)
	shown(t, v, linksDoc, 300)
	for _, dir := range []widget.FocusDirection{widget.FocusForward, widget.FocusForward, widget.FocusBackward} {
		if !v.TrapTab(dir) {
			t.Fatalf("Tab in %d left the view with a link still to focus", dir)
		}
	}
	if ring, _ := v.FocusRing(); ring != (render.Rect{W: 300, H: 40}) {
		t.Errorf("Shift+Tab from the second link put the ring around %v, want the first link's box", ring)
	}
}
