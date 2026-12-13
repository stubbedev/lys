package bar

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/compositor"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// fakeTimers stands in for the loop's Every: it counts the timers it
// holds and fires them on demand.
type fakeTimers struct {
	running map[int]func()
	next    int
	every   []time.Duration
}

func (f *fakeTimers) Every(d time.Duration, fn func()) func() {
	if f.running == nil {
		f.running = map[int]func(){}
	}
	id := f.next
	f.next++
	f.running[id] = fn
	f.every = append(f.every, d)
	return func() { delete(f.running, id) }
}

// fire runs every held timer once, as an interval passing does.
func (f *fakeTimers) fire() {
	for _, fn := range f.running {
		fn()
	}
}

// urgentStrip is a cws module over eight workspaces, the first urgent,
// its pulse on fake timers and on hub.
func urgentStrip(t *testing.T, hub *pollHub) (*cwsModule, *fakeTimers) {
	t.Helper()
	m := newTestCws(t, config.DefaultsWorkspaces().View(compositor.Sway), newFakeCws(cwsCostWorkspaces(), nil))
	onHeadlessLoop(m.ctx.loop, func() bool { m.blink.close(); return true })
	timers := &fakeTimers{}
	m.blink = newUrgentBlink(m.strip, hub, timers.Every, m.ctx.Invoke)
	return m, timers
}

// The pulse keeps no timer while the session is locked or idle, so the
// loop wakes for nothing on a blanked screen, and pulses again once it
// comes back: the blink ran through both for as long as a workspace
// stayed urgent (#779). Without urgency it holds no timer at all.
func TestUrgentBlinkHoldsWhileLockedOrIdle(t *testing.T) {
	hub := newPollHub()
	m, timers := urgentStrip(t, hub)
	seg := m.strip.Segments().Segment(0)
	urgentShown := func() bool { return onHeadlessLoop(m.ctx.loop, func() bool { return widget.HasClass(seg, "urgent") }) }
	onHeadlessLoop(m.ctx.loop, func() bool { m.blink.set(true); return true })
	if len(timers.running) != 1 || timers.every[0] != cwsBlinkInterval {
		t.Fatalf("an urgent workspace holds %d timers every %v, want one every %v", len(timers.running), timers.every, cwsBlinkInterval)
	}
	onHeadlessLoop(m.ctx.loop, func() bool { timers.fire(); return true })
	if urgentShown() {
		t.Fatal("a pulse left the urgent mark shown")
	}
	for name, pause := range map[string]func(bool){"locked": hub.setLocked, "idle": hub.setIdle} {
		pause(true)
		hub.waitWork()
		if len(timers.running) != 0 {
			t.Errorf("%s: the loop holds %d pulse timers, want none", name, len(timers.running))
		}
		if !urgentShown() {
			t.Errorf("%s: the held pulse hides the urgent mark", name)
		}
		pause(false)
		hub.waitWork()
		if len(timers.running) != 1 {
			t.Errorf("back from %s: %d pulse timers, want the pulse again", name, len(timers.running))
		}
		onHeadlessLoop(m.ctx.loop, func() bool { timers.fire(); return true })
		if urgentShown() {
			t.Errorf("back from %s: an interval did not pulse", name)
		}
		onHeadlessLoop(m.ctx.loop, func() bool { timers.fire(); return true })
	}
	onHeadlessLoop(m.ctx.loop, func() bool { m.blink.set(false); return true })
	if len(timers.running) != 0 {
		t.Errorf("without urgency the loop holds %d pulse timers, want none", len(timers.running))
	}
	onHeadlessLoop(m.ctx.loop, func() bool { m.blink.close(); return true })
	hub.setLocked(false)
	hub.waitWork()
	if len(timers.running) != 0 {
		t.Error("a closed pulse came back with the session")
	}
}

// A pulse repaints the urgent segment alone: the strip's other seven
// workspaces owe nothing.
func TestUrgentBlinkDamagesOnlyTheUrgentSegment(t *testing.T) {
	ctx := styledContext(t, config.Defaults())
	ctx.Connector = "DP-1"
	m := newCwsModuleOnHeadlessLoop(ctx, cwsSpec{kind: compositor.Sway, flavor: barview.FlavorWorkspaces, cfg: config.DefaultsWorkspaces().View(compositor.Sway)}, newFakeCws(cwsCostWorkspaces(), nil))
	bar, size := cwsBar(t, ctx, m)
	layout := func() []render.Rect {
		return onHeadlessLoop(ctx.loop, func() []render.Rect {
			widget.SizeWithin(bar, availSize(size.W, size.H))
			bar.Arrange(render.Rect{W: size.W, H: size.H})
			rects, _ := widget.CollectDamage(bar)
			return rects
		})
	}
	layout()
	urgent := m.strip.Segments().Segment(0).Bounds()
	for i := range 2 {
		onHeadlessLoop(m.ctx.loop, func() bool { m.blink.tick(); return true })
		rects := layout()
		if len(rects) == 0 {
			t.Fatalf("pulse %d damaged nothing", i)
		}
		for _, r := range rects {
			if r.Intersect(urgent) != r {
				t.Errorf("pulse %d damaged %v outside the urgent segment %v", i, r, urgent)
			}
		}
	}
}
