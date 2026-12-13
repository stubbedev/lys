package widget

import (
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/anim"
)

const testStatefulSVG = `<svg xmlns='http://www.w3.org/2000/svg' xmlns:gpa='https://www.gtk.org/grappa'
     gpa:version='1' gpa:state-names='off on' gpa:state='off' width='16' height='16' viewBox='0 0 16 16'>
  <path d='M2 4h12' fill='none' stroke='black' stroke-width='2'/>
  <path d='M2 12h12' fill='none' stroke='black' stroke-width='2'
        gpa:states='on' gpa:transition-type='fade' gpa:transition-duration='100ms'/>
</svg>`

func hostPinned(t *testing.T, w Widget) *time.Time {
	t.Helper()
	now := time.Unix(1000, 0)
	t.Cleanup(Host(w, anim.NewClock(func() time.Time { return now })))
	return &now
}

func TestIconStateFadesBetweenStates(t *testing.T) {
	red := render.RGB(0xff, 0, 0)
	black := render.RGB(0, 0, 0)
	w := NewSVGIcon([]byte(testStatefulSVG), 16)
	now := hostPinned(t, w)
	w.SetTint(red)

	data, dev := paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if got := pxAt(data, dev, 8, 4); got != red {
		t.Fatalf("always-shown path = %v, want red", got)
	}
	if got := pxAt(data, dev, 8, 12); got != black {
		t.Fatalf("path of state on, while off = %v, want nothing drawn", got)
	}

	w.SetIconState("on")
	*now = now.Add(50 * time.Millisecond)
	data, dev = paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if got := pxAt(data, dev, 8, 12); got == black || got == red {
		t.Fatalf("path halfway through its fade = %v, want partly red", got)
	}
	if !w.play.moving {
		t.Fatal("a fading icon reports no motion, so no frame would follow")
	}

	*now = now.Add(100 * time.Millisecond)
	data, dev = paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if got := pxAt(data, dev, 8, 12); got != red {
		t.Fatalf("path after its fade = %v, want red", got)
	}
	if w.play.moving {
		t.Fatal("a settled icon still reports motion")
	}
}

func TestIconStateUnderReducedMotionLandsAtOnce(t *testing.T) {
	red := render.RGB(0xff, 0, 0)
	w := NewSVGIcon([]byte(testStatefulSVG), 16)
	t.Cleanup(Host(w, motionClock(anim.MotionReduced)))
	w.SetTint(red)
	w.SetIconState("on")
	data, dev := paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if got := pxAt(data, dev, 8, 12); got != red {
		t.Fatalf("path of the new state under reduced motion = %v, want red at once", got)
	}
	if w.play.moving {
		t.Fatal("reduced motion still reports motion")
	}
}

func TestIconStateSetBeforeDecodeApplies(t *testing.T) {
	red := render.RGB(0xff, 0, 0)
	w := NewSVGIcon([]byte(testStatefulSVG), 16)
	hostPinned(t, w)
	w.SetTint(red)
	w.SetIconState("on")
	paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if w.play.player == nil || w.play.player.State() != 1 {
		t.Fatalf("player = %+v, want it in state on", w.play.player)
	}
}

func TestIconStateUnknownNameSurfaces(t *testing.T) {
	w := NewSVGIcon([]byte(testStatefulSVG), 16)
	hostPinned(t, w)
	paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	w.SetIconState("sideways")
	if err := w.Err(); err == nil || !strings.Contains(err.Error(), `"sideways"`) {
		t.Fatalf("Err = %v, want the unknown state named", err)
	}
}

func TestIconStateOnAPlainIconDrawsItWhole(t *testing.T) {
	w := NewSVGIcon([]byte(testBlueSVG), 16)
	w.SetIconState("on")
	data, dev := paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if got := centerPx(data, dev); got != render.RGB(0, 0, 0xff) {
		t.Fatalf("center = %v, want blue", got)
	}
	if w.Err() != nil || w.play.icon != nil {
		t.Fatalf("plain icon: err=%v stateful=%v", w.Err(), w.play.icon != nil)
	}
}

func TestIconStateFollowsDeviceScale(t *testing.T) {
	red := render.RGB(0xff, 0, 0)
	w := NewSVGIcon([]byte(testStatefulSVG), 16)
	now := hostPinned(t, w)
	w.SetTint(red)
	w.SetIconState("on")
	paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	player := w.play.player
	*now = now.Add(time.Second)
	data, dev := paintIcon(w, 16, render.DeviceScale{Num: 2, Denom: 1})
	if w.play.player != player {
		t.Fatal("a re-rasterization at a new scale restarted the player")
	}
	if got := pxAt(data, dev, 16, 24); got == render.RGB(0, 0, 0) {
		t.Fatal("state on's path missing at 2x")
	}
}

func TestIconStatesAreTheDecodedIcons(t *testing.T) {
	w := NewSVGIcon([]byte(testStatefulSVG), 16)
	hostPinned(t, w)
	if got := w.IconStates(); got != nil {
		t.Fatalf("states before the decode = %v, want none", got)
	}
	paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if got := strings.Join(w.IconStates(), " "); got != "off on" {
		t.Fatalf("states = %q, want \"off on\"", got)
	}
	plain := NewSVGIcon([]byte(testBlueSVG), 16)
	paintIcon(plain, 16, render.DeviceScale{Num: 1, Denom: 1})
	if got := plain.IconStates(); got != nil {
		t.Fatalf("a plain icon's states = %v, want none", got)
	}
}

func TestIconStateShownFirstLandsWithoutATransition(t *testing.T) {
	red := render.RGB(0xff, 0, 0)
	w := NewSVGIcon([]byte(testStatefulSVG), 16)
	hostPinned(t, w)
	w.SetTint(red)
	w.SetIconState("on")
	data, dev := paintIcon(w, 16, render.DeviceScale{Num: 1, Denom: 1})
	if got := pxAt(data, dev, 8, 12); got != red {
		t.Fatalf("path of the state a new icon is shown in = %v, want red at once", got)
	}
	if w.play.moving {
		t.Fatal("a newly shown icon plays a transition into its first state")
	}
}
