package focus

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/notifications"
)

// fakeDND records the hold a session has on do not disturb.
type fakeDND struct {
	mu   sync.Mutex
	held *notifications.FocusSession
	now  func() time.Time
}

func (d *fakeDND) HoldFocus(sess notifications.FocusSession) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !sess.Until.After(d.now()) {
		return notifications.ErrUntilPassed
	}
	d.held = &sess
	return nil
}

func (d *fakeDND) ReleaseFocus() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.held = nil
}

func (d *fakeDND) holding() (notifications.FocusSession, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.held == nil {
		return notifications.FocusSession{}, false
	}
	return *d.held, true
}

// fakeWindow is a window of a fakeList.
type fakeWindow struct {
	list      *fakeList
	appID     string
	minimized bool
}

func (w *fakeWindow) AppID() string   { return w.appID }
func (w *fakeWindow) Minimized() bool { return w.minimized }
func (w *fakeWindow) Minimize()       { w.minimized = true; w.list.changed() }
func (w *fakeWindow) Restore()        { w.minimized = false; w.list.changed() }

// fakeList is the compositor's window list, on the test's goroutine.
type fakeList struct {
	windows  []*fakeWindow
	watchers []*func()
}

func (l *fakeList) open(appID string) *fakeWindow {
	w := &fakeWindow{list: l, appID: appID}
	l.windows = append(l.windows, w)
	l.changed()
	return w
}

func (l *fakeList) List() []Window {
	out := make([]Window, len(l.windows))
	for i, w := range l.windows {
		out[i] = w
	}
	return out
}

func (l *fakeList) OnChanged(fn func()) func() {
	w := &fn
	l.watchers = append(l.watchers, w)
	return func() { l.watchers = slices.DeleteFunc(l.watchers, func(o *func()) bool { return o == w }) }
}

func (l *fakeList) changed() {
	for _, w := range slices.Clone(l.watchers) {
		(*w)()
	}
}

// now posts work at once, as the loop would.
func now(fn func()) { fn() }

var deepWork = Profile{Name: "Deep Work", BlockApps: []string{"slack", "org.telegram.*"}, AllowApps: []string{"calendar"}, AllowPeople: []string{"Ada*"}}

type rig struct {
	clock *fakeclock.Clock
	dnd   *fakeDND
	list  *fakeList
	store FileStore
}

func newRig(t *testing.T) *rig {
	t.Helper()
	clock := fakeclock.New()
	return &rig{clock: clock, dnd: &fakeDND{now: clock.Now}, list: &fakeList{}, store: NewFileStore(filepath.Join(t.TempDir(), SessionFileName))}
}

func (r *rig) service() *Service {
	return New(Deps{Clock: r.clock, DND: r.dnd, Blocker: NewHider(r.list, now), Store: r.store})
}

// before is a shell that ran before a restart: its own clock, which the
// test leaves standing, as a shell that is gone arms nothing.
func (r *rig) before() *Service {
	return New(Deps{Clock: fakeclock.At(r.clock.Now()), DND: &fakeDND{now: r.clock.Now}, Blocker: NewHider(&fakeList{}, now), Store: r.store})
}

func TestAProfileBlocksItsAppsByGlobInAnyCase(t *testing.T) {
	for id, want := range map[string]bool{"slack": true, "Slack": true, "org.telegram.desktop": true, "firefox": false, "": false} {
		if got := deepWork.Blocks(id); got != want {
			t.Errorf("Blocks(%q) = %v, want %v", id, got, want)
		}
	}
	if !deepWork.BlocksAny("Slack-Electron", "slack") || deepWork.BlocksAny("firefox", "org.mozilla.firefox") {
		t.Error("BlocksAny does not read every id given")
	}
}

func TestASessionHoldsDoNotDisturbAndHidesItsAppsUntilItEnds(t *testing.T) {
	r := newRig(t)
	slack, browser := r.list.open("Slack"), r.list.open("firefox")
	s := r.service()
	ends := r.clock.Now().Add(45 * time.Minute)
	if _, err := s.Start(deepWork, ends); err != nil {
		t.Fatal(err)
	}
	held, ok := r.dnd.holding()
	if !ok || !held.Until.Equal(ends) || !slices.Equal(held.AllowApps, deepWork.AllowApps) || !slices.Equal(held.AllowPeople, deepWork.AllowPeople) {
		t.Fatalf("do not disturb held %+v (%v), want until the end with the profile's allowances", held, ok)
	}
	if !slack.minimized || browser.minimized {
		t.Fatalf("slack hidden %v, firefox hidden %v: want only the blocked app hidden", slack.minimized, browser.minimized)
	}
	telegram := r.list.open("org.telegram.desktop")
	if !telegram.minimized {
		t.Error("a blocked app's window opened during the session stayed shown")
	}
	slack.Restore()
	if !slack.minimized {
		t.Error("a blocked window brought back during the session stayed shown")
	}
	if sess, blocked := s.Blocked("slack"); !blocked || sess.Left(r.clock.Now()) != 45*time.Minute {
		t.Errorf("Blocked(slack) = %+v %v, want the session with 45 minutes left", sess, blocked)
	}
	if _, blocked := s.Blocked("firefox"); blocked {
		t.Error("an app the profile does not name is blocked")
	}
	r.clock.Advance(45 * time.Minute)
	if _, ok := r.dnd.holding(); ok {
		t.Error("do not disturb still held after the session's end")
	}
	if slack.minimized || telegram.minimized {
		t.Error("the hidden windows stayed hidden after the session's end")
	}
	if _, ok := s.Current(); ok {
		t.Error("the session still runs after its end")
	}
	if kept, err := r.store.Load(); kept.Session != nil || err != nil {
		t.Errorf("the ended session is still kept (%+v, %v)", kept, err)
	}
	late := r.list.open("slack")
	if late.minimized {
		t.Error("a blocked app opened after the session was hidden")
	}
}

func TestASessionEndingAtATimePassedIsRefusedAndHoldsNothing(t *testing.T) {
	r := newRig(t)
	slack := r.list.open("slack")
	s := r.service()
	if _, err := s.Start(deepWork, r.clock.Now()); !errors.Is(err, ErrEndPassed) {
		t.Fatalf("a session ending now gave %v, want ErrEndPassed", err)
	}
	if _, held := r.dnd.holding(); held || slack.minimized {
		t.Errorf("a refused session held do not disturb %v and hid slack %v", held, slack.minimized)
	}
}

func TestEndingASessionEarlyRestoresEverythingAndEndingNoneSaysSo(t *testing.T) {
	r := newRig(t)
	slack := r.list.open("slack")
	s := r.service()
	if _, err := s.Start(deepWork, r.clock.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !s.End() {
		t.Fatal("End found no session")
	}
	if _, held := r.dnd.holding(); held || slack.minimized {
		t.Errorf("after End do not disturb held %v, slack hidden %v", held, slack.minimized)
	}
	if s.End() {
		t.Error("End ended a session when none ran")
	}
	r.clock.Advance(2 * time.Hour)
	if _, held := r.dnd.holding(); held {
		t.Error("the ended session's timer held do not disturb again")
	}
}

func TestStartingASessionReplacesTheOneRunning(t *testing.T) {
	r := newRig(t)
	slack, mail := r.list.open("slack"), r.list.open("thunderbird")
	s := r.service()
	if _, err := s.Start(deepWork, r.clock.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	meetings := Profile{Name: "Meetings", BlockApps: []string{"thunderbird"}}
	if _, err := s.Start(meetings, r.clock.Now().Add(30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if slack.minimized || !mail.minimized {
		t.Errorf("slack hidden %v, thunderbird hidden %v: want the new profile's block alone", slack.minimized, mail.minimized)
	}
	r.clock.Advance(30 * time.Minute)
	if _, ok := s.Current(); ok {
		t.Fatal("the new session outlived its end")
	}
	r.clock.Advance(time.Hour)
	if _, held := r.dnd.holding(); held {
		t.Error("the replaced session's end held do not disturb again")
	}
}

func TestAShellRestartedMidSessionTakesItUp(t *testing.T) {
	r := newRig(t)
	if _, err := r.before().Start(deepWork, r.clock.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	slack := r.list.open("slack")
	r.clock.Advance(20 * time.Minute)
	s := r.service()
	sess, ok := s.Current()
	if !ok || sess.Profile.Name != deepWork.Name || sess.Left(r.clock.Now()) != 40*time.Minute {
		t.Fatalf("after the restart the session is %+v (%v), want Deep Work with 40 minutes left", sess, ok)
	}
	if _, held := r.dnd.holding(); !held || !slack.minimized {
		t.Fatalf("after the restart do not disturb held %v, slack hidden %v", held, slack.minimized)
	}
	r.clock.Advance(40 * time.Minute)
	if _, held := r.dnd.holding(); held || slack.minimized {
		t.Errorf("the session taken up did not restore at its end: do not disturb %v, slack hidden %v", held, slack.minimized)
	}
}

func TestAShellRestartedAfterTheSessionEndedRestoresWhatItHid(t *testing.T) {
	r := newRig(t)
	if _, err := r.before().Start(deepWork, r.clock.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	slack, other := r.list.open("slack"), r.list.open("firefox")
	slack.minimized, other.minimized = true, true
	r.clock.Advance(2 * time.Hour)
	s := r.service()
	if _, ok := s.Current(); ok {
		t.Fatal("a session that ended while the shell was down runs again")
	}
	if slack.minimized {
		t.Error("the blocked window stayed hidden after the session ended while the shell was down")
	}
	if !other.minimized {
		t.Error("a window the session did not block was brought back")
	}
	if _, held := r.dnd.holding(); held {
		t.Error("do not disturb held for a session that ended")
	}
	if kept, err := r.store.Load(); kept.Session != nil || err != nil {
		t.Errorf("the ended session is still kept (%+v, %v)", kept, err)
	}
}

func TestAnUnreadableSavedSessionIsNotTakenUp(t *testing.T) {
	r := newRig(t)
	if err := os.WriteFile(r.store.path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := r.service()
	if _, ok := s.Current(); ok {
		t.Fatal("an unreadable session runs")
	}
	if _, err := s.Start(deepWork, r.clock.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(r.store.path); err != nil || string(data) != "{" {
		t.Errorf("the unreadable file was overwritten: %q %v", data, err)
	}
}

func TestChangesTickAsASessionStartsAndEnds(t *testing.T) {
	r := newRig(t)
	s := r.service()
	ticks, stop := s.Changes()
	defer stop()
	if _, err := s.Start(deepWork, r.clock.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	<-ticks
	r.clock.Advance(time.Minute)
	<-ticks
}

func TestAShellRestartedBeforeItsWindowsAreListedRestoresThemOnceTheyAre(t *testing.T) {
	r := newRig(t)
	if _, err := r.before().Start(deepWork, r.clock.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	r.clock.Advance(2 * time.Hour)
	r.service()
	slack := &fakeWindow{list: r.list, appID: "slack", minimized: true}
	r.list.windows = append(r.list.windows, slack)
	r.list.changed()
	if slack.minimized {
		t.Fatal("the blocked window listed after the restart stayed hidden")
	}
	slack.Minimize()
	if !slack.minimized {
		t.Error("a blocked window minimized by hand once the windows were listed was brought back")
	}
}

func TestTheMinutesLeftChangeWhenTheMinuteShownRunsOut(t *testing.T) {
	start := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	sess := Session{Started: start, Ends: start.Add(25 * time.Minute)}
	for _, c := range []struct {
		at      time.Duration
		minutes int64
		changes time.Duration
	}{
		{0, 25, time.Minute},
		{30 * time.Second, 25, time.Minute},
		{time.Minute, 24, 2 * time.Minute},
		{24 * time.Minute, 1, 25 * time.Minute},
		{24*time.Minute + time.Second, 1, 25 * time.Minute},
	} {
		now := start.Add(c.at)
		if got := sess.MinutesLeft(now); got != c.minutes {
			t.Errorf("%v in, %d minutes left, want %d", c.at, got, c.minutes)
		}
		if got := sess.LeftChanges(now); !got.Equal(start.Add(c.changes)) {
			t.Errorf("%v in, the minutes left change at %v, want %v", c.at, got.Sub(start), c.changes)
		}
		if !sess.LeftChanges(now).After(now) {
			t.Errorf("%v in, the minutes left change at %v, not after now", c.at, sess.LeftChanges(now).Sub(start))
		}
	}
	if got := sess.MinutesLeft(start.Add(26 * time.Minute)); got != 0 {
		t.Errorf("past its end the session has %d minutes left, want 0", got)
	}
}

func TestAProfileWithoutANameIsTitledQuiet(t *testing.T) {
	if got := (Profile{Name: "Deep Work"}).Title(); got != "Deep Work" {
		t.Errorf("a named profile is titled %q", got)
	}
	if got, want := (Profile{}).Title(), shelllocale.T("focus-no-profile"); got != want || got == "" {
		t.Errorf("a profile without a name is titled %q, want %q", got, want)
	}
}
