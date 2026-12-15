package bar

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/service/focus"
)

// fakeFocusSessions is the session a test starts and ends.
type fakeFocusSessions struct {
	mu      sync.Mutex
	session *focus.Session
	changes *feed.Tick
}

func newFakeFocusSessions() *fakeFocusSessions { return &fakeFocusSessions{changes: feed.NewTick()} }

func (f *fakeFocusSessions) Current() (focus.Session, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.session == nil {
		return focus.Session{}, false
	}
	return *f.session, true
}

func (f *fakeFocusSessions) Changes() (<-chan struct{}, func()) { return f.changes.Subscribe() }

// set runs sess, nil for none, and says so.
func (f *fakeFocusSessions) set(sess *focus.Session) {
	f.mu.Lock()
	f.session = sess
	f.mu.Unlock()
	feed.Notify(f.changes)
}

var focusStart = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

// focusFixture is a focus module over fake sessions on a fake clock, in
// a module box.
type focusFixture struct {
	ctx      ModuleContext
	clock    fakeWall
	sessions *fakeFocusSessions
	module   *focusModule
	chrome   *widget.Box
}

func newFocusFixture(t *testing.T) focusFixture {
	t.Helper()
	ctx := newTestContext(t, config.Defaults())
	clock := fakeWallAt(focusStart)
	ctx.Clock = clock
	f := focusFixture{ctx: ctx, clock: clock, sessions: newFakeFocusSessions(), chrome: widget.NewBox(widget.Row, 0, 0)}
	f.module = onHeadlessLoop(ctx.loop, func() *focusModule {
		m := followFocus(ctx, f.sessions)
		m.setChrome(f.chrome)
		return m
	})
	return f
}

func (f focusFixture) shows(t *testing.T, what, label string) {
	t.Helper()
	waitHeadless(t, f.ctx.loop, what, func() bool { return f.chrome.Visible() && f.module.btn.Text() == label })
}

func (f focusFixture) hidden(t *testing.T, what string) {
	t.Helper()
	waitHeadless(t, f.ctx.loop, what, func() bool { return !f.chrome.Visible() })
}

func TestTheFocusModuleShowsTheMinutesLeftOfTheSessionRunning(t *testing.T) {
	f := newFocusFixture(t)
	if onHeadlessLoop(f.ctx.loop, f.chrome.Visible) {
		t.Error("the focus module shows with no session running")
	}
	if n := f.clock.Armed(); n != 0 {
		t.Errorf("%d timers armed with no session running, want none", n)
	}
	sess := focus.Session{Profile: focus.Profile{Name: "Deep Work"}, Started: focusStart, Ends: focusStart.Add(25 * time.Minute)}
	f.sessions.set(&sess)
	f.shows(t, "the session's 25 minutes", "25m")
	if got, want := onHeadlessLoop(f.ctx.loop, f.module.btn.Detail), sess.Summary(focusStart); got != want {
		t.Errorf("the tooltip says %q, want %q", got, want)
	}
	f.clock.Advance(59 * time.Second)
	if got := onHeadlessLoop(f.ctx.loop, f.module.btn.Text); got != "25m" {
		t.Errorf("59 seconds in the module shows %q, want 25m until the minute runs out", got)
	}
	f.clock.Advance(time.Second)
	f.shows(t, "24 minutes once the first one ran out", "24m")
	f.clock.Advance(23 * time.Minute)
	f.shows(t, "the last minute", "1m")
	f.sessions.set(nil)
	f.hidden(t, "the module hidden once the session ended")
	if n := f.clock.Armed(); n != 0 {
		t.Errorf("%d timers still armed after the session ended, want none", n)
	}
}

func TestTheFocusModuleNamesTheProfileItsFormatAsksFor(t *testing.T) {
	sess := focus.Session{Ends: focusStart.Add(time.Hour)}
	if got, want := focusLabel("{{ profile }} · {{ minutes }}m", sess, focusStart), (focus.Profile{}).Title()+" · 60m"; got != want {
		t.Errorf("a session of no profile renders %q, want %q", got, want)
	}
	sess.Profile.Name = "Meetings"
	if got := focusLabel("{{ profile }}", sess, focusStart); got != "Meetings" {
		t.Errorf("a session of Meetings renders %q", got)
	}
}

func TestTheFocusModuleStopsItsMinuteOnceItsGenerationRetires(t *testing.T) {
	f := newFocusFixture(t)
	f.sessions.set(&focus.Session{Started: focusStart, Ends: focusStart.Add(time.Hour)})
	f.shows(t, "the session's hour", "60m")
	if n := f.clock.Armed(); n != 1 {
		t.Fatalf("%d timers armed while a session runs, want the next minute's", n)
	}
	retireAndWait(t, f.ctx.loop, f.ctx.gen)
	if n := f.clock.Armed(); n != 0 {
		t.Errorf("%d timers still armed after the module retired, want none", n)
	}
}

func TestTheFocusModuleNeedsTheFocusSessions(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	if _, err := createOnHeadlessLoop(string(config.ModuleFocus), ctx); !errors.Is(err, errFocusNoService) {
		t.Errorf("without Focus sessions the module built with %v, want %v", err, errFocusNoService)
	}
}
