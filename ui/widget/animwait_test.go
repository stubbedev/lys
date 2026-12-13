package widget

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
)

// A CSS animation styled while its box is in no window waits for a
// clock: hosted an hour of clock time later, it starts there, from its
// first keyframe, instead of having run out unseen.
func TestACSSAnimationStyledInNoWindowStartsOnTheClockItIsHostedOn(t *testing.T) {
	c := pinAnimClock(t)
	loadCSS(t, `@keyframes fade { from { opacity: 1; } to { opacity: 0.5; } }
	box { animation: fade 100ms linear; }`)
	b := NewBox(Column, 0, 0)
	SizeWithin(b, Size{W: 50, H: 50})
	b.Arrange(render.Rect{W: 50, H: 50})
	if got := b.style(b).Opacity; got != 1 {
		t.Fatalf("opacity %v in no window, want the first keyframe's 1", got)
	}
	c.set(c.now().Add(time.Hour))
	c.frame(t, b, 50, 50)
	c.tick(c.now().Add(50 * time.Millisecond))
	if got := b.style(b).Opacity; got <= 0.5 || got >= 1 {
		t.Errorf("opacity %v 50ms after the box was hosted, want the 100ms fade halfway", got)
	}
}

// An animated icon state in no window holds where it is however long
// passes, and plays once its icon is hosted.
func TestAnIconStateFadeInNoWindowHoldsUntilHosted(t *testing.T) {
	red := render.RGB(0xff, 0, 0)
	w := NewSVGIcon([]byte(testStatefulSVG), 16)
	w.SetTint(red)
	paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	w.SetIconState("on")
	paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if !w.play.moving {
		t.Fatal("the icon's fade does not report motion")
	}
	now := hostPinned(t, w)
	*now = now.Add(time.Hour)
	data, dev := paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if got := pxAt(data, dev, 8, 12); got == red {
		t.Fatalf("the fade begun in no window ran out before its icon was hosted: %v", got)
	}
	*now = now.Add(50 * time.Millisecond)
	data, dev = paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if got := pxAt(data, dev, 8, 12); got == red || got == render.RGB(0, 0, 0) {
		t.Errorf("50ms into the hosted fade the path is %v, want it partly red", got)
	}
}
