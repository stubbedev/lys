package widget

import (
	"testing"
	"time"
)

func newTestHoverCard(t *testing.T) (*HoverCard, *Button, *fakeSurfaceHost, *animClock) {
	t.Helper()
	c := pinAnimClock(t)
	face := goldenFace(t)
	trigger := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "@nextjs", 0), 8, 8)
	h := NewHoverCard(trigger, NewLabel(TextFace{Font: face, Px: 14}, "The React Framework", 0))
	host := &fakeSurfaceHost{}
	SetSurfaceHost(h, host)
	c.arrangeTree(t, h, 200, 40)
	return h, trigger, host, c
}

func (c *animClock) wakesUntil(done func() bool) (wakes int, took time.Duration) {
	start := c.now()
	for !done() && c.step() {
		wakes++
	}
	return wakes, c.now().Sub(start)
}

// Hovering the trigger opens the card; it stays while the pointer is
// on the card and closes once the pointer left both.
func TestHoverCardFollowsThePointer(t *testing.T) {
	h, trigger, host, c := newTestHoverCard(t)
	r := &Router{Root: h}
	b := trigger.Bounds()
	r.Move(Point{X: b.X + 2, Y: b.Y + 2})
	if h.Open() {
		t.Fatal("the card opened before its delay")
	}
	wakes, took := c.wakesUntil(h.Open)
	if !h.Open() || len(host.popovers) != 1 {
		t.Fatalf("hovering the trigger left the card closed (%d popovers)", len(host.popovers))
	}
	if wakes != 1 || took != hoverCardOpenDelay {
		t.Errorf("the card opened after %d wakes and %v, want 1 wake at %v", wakes, took, hoverCardOpenDelay)
	}
	h.body.hoverWithin(true)
	r.Leave()
	c.wakesUntil(func() bool { return !h.Open() })
	if !h.Open() {
		t.Fatal("the card closed while the pointer was on it")
	}
	h.body.hoverWithin(false)
	wakes, took = c.wakesUntil(func() bool { return !h.Open() })
	if h.Open() || host.closed != 1 {
		t.Errorf("the card stayed open after the pointer left both (%d closes)", host.closed)
	}
	if wakes != 1 || took != hoverCardCloseDelay {
		t.Errorf("the card closed after %d wakes and %v, want 1 wake at %v", wakes, took, hoverCardCloseDelay)
	}
}

func TestHoverCardPassingPointerOpensNothing(t *testing.T) {
	h, trigger, host, c := newTestHoverCard(t)
	r := &Router{Root: h}
	b := trigger.Bounds()
	r.Move(Point{X: b.X + 2, Y: b.Y + 2})
	c.set(c.now().Add(hoverCardOpenDelay / 2))
	r.Leave()
	if c.step() || h.Open() || len(host.popovers) != 0 {
		t.Errorf("a passing pointer opened the card or left a wake (%d popovers)", len(host.popovers))
	}
}

// Visible keyboard focus on the trigger opens the card; moving it away
// closes it.
func TestHoverCardOpensOnKeyboardFocus(t *testing.T) {
	h, trigger, host, c := newTestHoverCard(t)
	other := NewButton(NewLabel(TextFace{Font: goldenFace(t), Px: 14}, "other", 0), 8, 8)
	root := NewBox(Column, 0, 0).Append(h, false).Append(other, false)
	c.arrangeTree(t, root, 200, 100)
	r := &Router{Root: root}
	r.SetFocus(other)
	r.FocusPrev()
	c.wakesUntil(h.Open)
	if r.Focused() != Widget(trigger) || !h.Open() {
		t.Fatalf("keyboard focus on the trigger left the card closed (focus %T)", r.Focused())
	}
	r.FocusNext()
	c.wakesUntil(func() bool { return !h.Open() })
	if h.Open() || host.closed != 1 {
		t.Error("moving the focus away kept the card open")
	}
}

// What the card shows is asked for as the pointer comes, not as it opens, and
// once for each time it comes.
func TestHoverCardWantsItsContentBeforeItOpens(t *testing.T) {
	h, trigger, _, c := newTestHoverCard(t)
	wanted := 0
	h.OnWanted = func() {
		wanted++
		if h.Open() {
			t.Error("the card was open before its content was wanted")
		}
	}
	r := &Router{Root: h}
	b := trigger.Bounds()
	r.Move(Point{X: b.X + 2, Y: b.Y + 2})
	c.wakesUntil(h.Open)
	if wanted != 1 {
		t.Errorf("the content was wanted %d times, want once", wanted)
	}
	r.Leave()
	c.wakesUntil(func() bool { return !h.Open() })
	if wanted != 1 {
		t.Error("the content was wanted as the card closed")
	}
}
