package widget

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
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
	h.card.body.hoverWithin(true)
	r.Leave()
	c.wakesUntil(func() bool { return !h.Open() })
	if !h.Open() {
		t.Fatal("the card closed while the pointer was on it")
	}
	h.card.body.hoverWithin(false)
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

type fixedAnchor struct{ at render.Rect }

func (a *fixedAnchor) Bounds() render.Rect { return a.at }

// A card over what is no widget follows the pointer as a hover card does,
// beside what it was last told, and opens at once for the keyboard.
func TestAFloatingCardOpensOverWhatItIsTold(t *testing.T) {
	c := pinAnimClock(t)
	face := goldenFace(t)
	text := NewLabel(TextFace{Font: face, Px: 14}, "ask @nora or @sam", 0)
	action := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "Write", 0), 8, 8)
	host := &fakeSurfaceHost{}
	SetSurfaceHost(text, host)
	c.arrangeTree(t, text, 200, 40)
	word := &fixedAnchor{render.Rect{X: 30, Y: 4, W: 40, H: 16}}
	f := NewFloatingCard(text, action)

	f.Rest(word)
	f.Leave()
	if c.step() || f.Showing() {
		t.Error("a passing pointer opened the card or left a wake")
	}
	f.Rest(word)
	if _, took := c.wakesUntil(f.Showing); took != hoverCardOpenDelay || len(host.popovers) != 1 {
		t.Fatalf("the card opened after %v, %d popovers, want one after %v", took, len(host.popovers), hoverCardOpenDelay)
	}
	if host.popoverAnchors[0] != Boundser(word) || !host.opts[0].NoGrab {
		t.Errorf("it opened over %v taking the input %v, want over the word taking none", host.popoverAnchors[0], !host.opts[0].NoGrab)
	}
	f.Leave()
	if c.wakesUntil(func() bool { return !f.Showing() }); f.Showing() || host.closed != 1 {
		t.Error("the card stayed once the pointer left")
	}

	f.Open(word, action)
	if !f.Showing() || len(host.opts) != 2 || host.opts[1].NoGrab || host.opts[1].Focus != Widget(action) {
		t.Fatalf("the keyboard opened the card %v with %+v, want at once and with the keyboard in it", f.Showing(), host.opts)
	}
	f.Leave()
	if c.step() || !f.Showing() {
		t.Error("a pointer that leaves closes a card the keyboard opened")
	}
	host.opts[1].OnClosed()
	if f.Showing() || c.step() {
		t.Error("the card closed by Escape still shows or wakes")
	}
	f.Rest(word)
	f.Close()
	if c.step() || f.Showing() {
		t.Error("a card that was closed opens")
	}
}
