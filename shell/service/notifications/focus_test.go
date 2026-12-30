package notifications

import (
	"errors"
	"sync"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/daytime"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/service/notifications/notifypolicy"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

func critical() map[string]dbus.Variant {
	return map[string]dbus.Variant{"urgency": dbus.MakeVariant(byte(2))}
}

func popped(s *Service, id uint32) bool {
	for _, n := range s.Popups() {
		if n.ID == id {
			return true
		}
	}
	return false
}

func TestCriticalPassesDoNotDisturbOnlyWhenAllowed(t *testing.T) {
	for _, allow := range []bool{true, false} {
		s := newTestService(t)
		s.SetFocusRules(notifypolicy.FocusRules{AllowCritical: allow})
		s.SetDND(true)
		alarm := s.Receive(Request{AppName: "battery", Summary: "Battery at 3%", Hints: critical()})
		chat := s.Receive(Request{AppName: "chat", Summary: "hi"})
		if popped(s, alarm) != allow {
			t.Errorf("allow-critical %v: critical popped up %v", allow, popped(s, alarm))
		}
		if popped(s, chat) {
			t.Errorf("allow-critical %v: a normal notification popped up in do-not-disturb", allow)
		}
		if s.Count() != 2 {
			t.Errorf("allow-critical %v: history holds %d, want both", allow, s.Count())
		}
	}
}

// Its name is in the user's language, and its desktop entry the same in each.
func TestAFocusRuleForTheProgramLetsItsRemindersThrough(t *testing.T) {
	for _, name := range []string{"Calendar", "Agenda"} {
		s := newTestService(t)
		s.SetFocusRules(notifypolicy.FocusRules{AllowApps: []string{calendarapi.AppID}})
		s.SetDND(true)
		of := func(entry string) uint32 {
			return s.Receive(Request{AppName: name, Summary: "Standup", Hints: map[string]dbus.Variant{
				fdnotify.DesktopEntryHint: dbus.MakeVariant(entry), fdnotify.CategoryHint: dbus.MakeVariant(fdnotify.ReminderCategory),
			}})
		}
		if !popped(s, of(calendarapi.AppID)) {
			t.Errorf("a reminder of %s does not pop up", name)
		}
		if popped(s, of("org.example.calendar")) {
			t.Errorf("one of another program named %s pops up", name)
		}
	}
}

func TestAnAllowedAppPopsUpThroughDoNotDisturb(t *testing.T) {
	s := newTestService(t)
	s.SetFocusRules(notifypolicy.FocusRules{AllowApps: []string{"org.gnome.Calendar", "*alarm*"}})
	s.SetDND(true)
	cal := s.Receive(Request{AppName: "org.gnome.Calendar", Summary: "Standup"})
	clock := s.Receive(Request{AppName: "Clocks", Summary: "Wake up", Hints: map[string]dbus.Variant{fdnotify.DesktopEntryHint: dbus.MakeVariant("org.gnome.alarm-clock")}})
	other := s.Receive(Request{AppName: "chat", Summary: "hi"})
	if !popped(s, cal) || !popped(s, clock) {
		t.Errorf("allowed apps: calendar %v, alarm desktop entry %v", popped(s, cal), popped(s, clock))
	}
	if popped(s, other) {
		t.Error("an app no glob matches popped up")
	}
	s.SetFocusRules(notifypolicy.FocusRules{AllowApps: []string{"*nothing-matches*"}})
	if popped(s, s.Receive(Request{AppName: "chat", Summary: "again"})) || !s.DND() {
		t.Error("a glob matching no app changed do-not-disturb")
	}
}

type countingClock struct {
	*fakeclock.Clock
	mu   sync.Mutex
	loc  *time.Location
	live int
	made int
}

func (c *countingClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Clock.Now().In(c.loc)
}

func (c *countingClock) setZone(loc *time.Location) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loc = loc
}

func (c *countingClock) AfterFunc(d time.Duration, fn func()) func() bool {
	return c.count(func(fn func()) func() bool { return c.Clock.AfterFunc(d, fn) }, fn)
}

func (c *countingClock) At(at time.Time, fn func()) func() bool {
	return c.count(func(fn func()) func() bool { return c.Clock.At(at, fn) }, fn)
}

func (c *countingClock) count(arm func(func()) func() bool, fn func()) func() bool {
	c.mu.Lock()
	c.live++
	c.made++
	c.mu.Unlock()
	var once sync.Once
	done := func() {
		once.Do(func() {
			c.mu.Lock()
			c.live--
			c.mu.Unlock()
		})
	}
	stop := arm(func() { done(); fn() })
	return func() bool { done(); return stop() }
}

func (c *countingClock) counts() (live, made int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.live, c.made
}

func scheduledService(t *testing.T, start time.Time, loc *time.Location, windows ...notifypolicy.Window) (*Service, *countingClock) {
	t.Helper()
	fc := fakeclock.New()
	fc.Advance(start.Sub(fc.Now()))
	clock := &countingClock{Clock: fc, loc: loc}
	s := newService(t)
	s.UseClock(clock)
	s.SetFocusRules(notifypolicy.FocusRules{Schedule: windows})
	return s, clock
}

func everyDay() notifypolicy.DaySet {
	var d notifypolicy.DaySet
	for day := time.Sunday; day <= time.Saturday; day++ {
		d = d.With(day)
	}
	return d
}

func mustWindow(t *testing.T, days notifypolicy.DaySet, from, to string) notifypolicy.Window {
	t.Helper()
	f, err := daytime.Parse(from)
	if err != nil {
		t.Fatal(err)
	}
	tt, err := daytime.Parse(to)
	if err != nil {
		t.Fatal(err)
	}
	w, err := notifypolicy.NewWindow(days, f, tt)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestAScheduleCrossesMidnightAndADaylightSavingChange(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 3, 28, 21, 0, 0, 0, berlin)
	s, clock := scheduledService(t, start, berlin, mustWindow(t, everyDay(), "22:00", "07:00"))
	step := func(to time.Time, want bool) {
		t.Helper()
		clock.Advance(to.Add(-time.Minute).Sub(clock.Now()))
		if s.DND() == want {
			t.Fatalf("a minute before %s do-not-disturb is already %v", to, want)
		}
		clock.Advance(time.Minute)
		f := s.Focus()
		if f.On != want {
			t.Fatalf("at %s do-not-disturb is %v, want %v", to, f.On, want)
		}
		if live, _ := clock.counts(); live != 1 {
			t.Fatalf("at %s %d timers armed, want exactly one", to, live)
		}
	}
	on := time.Date(2026, 3, 28, 22, 0, 0, 0, berlin)
	step(on, true)
	if f := s.Focus(); f.Reason != notificationsipc.FocusScheduled || !f.Until.Equal(time.Date(2026, 3, 29, 7, 0, 0, 0, berlin)) {
		t.Fatalf("scheduled focus = %+v", f)
	}
	off := time.Date(2026, 3, 29, 7, 0, 0, 0, berlin)
	if got := off.Sub(on); got != 8*time.Hour {
		t.Fatalf("the night the clocks go forward lasts %s, want 8h", got)
	}
	step(off, false)
	step(time.Date(2026, 3, 29, 22, 0, 0, 0, berlin), true)
	step(time.Date(2026, 3, 30, 7, 0, 0, 0, berlin), false)
	if _, made := clock.counts(); made > 6 {
		t.Errorf("%d timers armed over four boundaries: polling", made)
	}
}

func TestAChangeOfTimeZoneMovesTheSchedule(t *testing.T) {
	s, clock := scheduledService(t, time.Date(2026, 1, 5, 21, 30, 0, 0, time.UTC), time.UTC, mustWindow(t, everyDay(), "22:00", "07:00"))
	if s.DND() {
		t.Fatal("on at 21:30 before the window")
	}
	clock.setZone(time.FixedZone("CET", 3600))
	s.ClockJumped()
	if f := s.Focus(); !f.On || f.Reason != notificationsipc.FocusScheduled {
		t.Fatalf("at 22:30 in the new zone focus = %+v, want scheduled on", f)
	}
	clock.setZone(time.FixedZone("GMT-1", -3600))
	s.ClockJumped()
	if s.DND() {
		t.Fatal("on at 20:30 in a zone west of the first")
	}
}

func TestADayOffScheduleStaysOff(t *testing.T) {
	var weekdays notifypolicy.DaySet
	for _, d := range []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday} {
		weekdays = weekdays.With(d)
	}
	saturday := time.Date(2026, 3, 28, 21, 0, 0, 0, time.UTC)
	s, clock := scheduledService(t, saturday, time.UTC, mustWindow(t, weekdays, "22:00", "07:00"))
	clock.Advance(2 * time.Hour)
	if s.DND() {
		t.Fatal("a weekday schedule turned on on a Saturday night")
	}
	clock.Advance(time.Date(2026, 3, 30, 22, 0, 0, 0, time.UTC).Sub(clock.Now()))
	if !s.DND() {
		t.Fatal("the Monday window never started")
	}
}

func TestATimerIsArmedOnlyForTheNextBoundary(t *testing.T) {
	s, clock := scheduledService(t, time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC), time.UTC, mustWindow(t, everyDay(), "22:00", "07:00"))
	if live, made := clock.counts(); live != 1 || made > 2 {
		t.Fatalf("after setup %d live, %d made", live, made)
	}
	_, before := clock.counts()
	clock.Advance(9*time.Hour + 59*time.Minute)
	if _, made := clock.counts(); made != before {
		t.Errorf("%d timers armed between boundaries", made-before)
	}
	s.SetFocusRules(notifypolicy.FocusRules{})
	if live, _ := clock.counts(); live != 0 {
		t.Errorf("no schedule left %d timers armed", live)
	}
}

func TestSharingTurnsDoNotDisturbOnAndKeepsTheManualState(t *testing.T) {
	for _, manual := range []bool{false, true} {
		s := newTestService(t)
		s.SetFocusRules(notifypolicy.FocusRules{WhileSharing: true})
		s.SetDND(manual)
		s.SetSharing(true)
		if f := s.Focus(); !f.On || f.Reason != notificationsipc.FocusSharing {
			t.Fatalf("manual %v: sharing focus = %+v", manual, f)
		}
		s.SetSharing(false)
		if s.DND() != manual {
			t.Errorf("manual %v: after the share do-not-disturb is %v", manual, s.DND())
		}
	}
	s := newTestService(t)
	s.SetFocusRules(notifypolicy.FocusRules{})
	s.SetSharing(true)
	if s.DND() {
		t.Error("sharing turned do-not-disturb on without while-sharing")
	}
}

func TestTheManualToggleOverridesARuleUntilItsNextBoundary(t *testing.T) {
	s, clock := scheduledService(t, time.Date(2026, 1, 5, 23, 0, 0, 0, time.UTC), time.UTC, mustWindow(t, everyDay(), "22:00", "07:00"))
	if !s.DND() {
		t.Fatal("not on inside the window")
	}
	s.SetDND(false)
	if f := s.Focus(); f.On || f.Reason != notificationsipc.FocusOverride {
		t.Fatalf("overridden focus = %+v", f)
	}
	clock.Advance(8 * time.Hour)
	if s.DND() {
		t.Fatal("the override outlived the boundary")
	}
	clock.Advance(15 * time.Hour)
	if !s.DND() {
		t.Fatal("the next window did not turn on after an override")
	}
}

func TestDoNotDisturbUntilATime(t *testing.T) {
	s := newTestService(t)
	s.SetFocusRules(notifypolicy.FocusRules{})
	if err := s.SetDNDUntil(testClock(s).Now()); !errors.Is(err, ErrUntilPassed) || s.DND() {
		t.Fatalf("an end time already reached gave %v and do-not-disturb %v, want it refused", err, s.DND())
	}
	until := testClock(s).Now().Add(time.Hour)
	if err := s.SetDNDUntil(until); err != nil {
		t.Fatal(err)
	}
	if f := s.Focus(); !f.On || f.Reason != notificationsipc.FocusUntil || !f.Until.Equal(until) {
		t.Fatalf("until focus = %+v", f)
	}
	advance(s, time.Hour)
	if s.DND() {
		t.Fatal("still on after its time")
	}
}

func TestAHandSetDoNotDisturbIsAnnouncedEvenUnchangedAndARuleChangeOnlyWhenItChangesFocus(t *testing.T) {
	s := newTestService(t)
	feed, _ := s.Subscribe()
	s.SetFocusRules(notifypolicy.FocusRules{})
	select {
	case ev := <-feed:
		t.Fatalf("a rule change that left focus off announced %+v", ev)
	case <-time.After(quietWindow):
	}
	s.SetDND(false)
	settle(s)
	if ev := waittest.For(t, feed, "the dnd event"); ev.Kind != EventDnd {
		t.Fatalf("event = %+v, want the dnd event", ev)
	}
	s.SetFocusRules(notifypolicy.FocusRules{WhileSharing: true})
	s.SetSharing(true)
	if ev := waittest.For(t, feed, "the dnd event of the share"); ev.Kind != EventDnd {
		t.Fatalf("event = %+v, want the dnd event", ev)
	}
}

func TestAFocusSessionHoldsDoNotDisturbUntilItEnds(t *testing.T) {
	s := newTestService(t)
	s.SetFocusRules(notifypolicy.FocusRules{})
	if err := s.HoldFocus(FocusSession{Until: testClock(s).Now()}); !errors.Is(err, ErrUntilPassed) || s.DND() {
		t.Fatalf("a session already over gave %v and do-not-disturb %v, want it refused", err, s.DND())
	}
	until := testClock(s).Now().Add(45 * time.Minute)
	if err := s.HoldFocus(FocusSession{Until: until}); err != nil {
		t.Fatal(err)
	}
	if f := s.Focus(); !f.On || f.Reason != notificationsipc.FocusUntil || !f.Until.Equal(until) {
		t.Fatalf("session focus = %+v, want on until its end", f)
	}
	advance(s, 45*time.Minute)
	if s.DND() {
		t.Fatal("do-not-disturb still on once the session ended")
	}
}

func TestReleasingAFocusSessionEndsItsHoldAndAChoiceMadeDuringIt(t *testing.T) {
	s := newTestService(t)
	s.SetFocusRules(notifypolicy.FocusRules{})
	if err := s.HoldFocus(FocusSession{Until: testClock(s).Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	s.SetDND(false)
	if s.DND() {
		t.Fatal("turning do-not-disturb off by hand during a session left it on")
	}
	s.ReleaseFocus()
	if f := s.Focus(); f.On || f.Reason != notificationsipc.FocusOff {
		t.Fatalf("after the session focus = %+v, want off with nothing holding it", f)
	}
	s.ReleaseFocus()
	if s.DND() {
		t.Fatal("releasing no session turned do-not-disturb on")
	}
}

func TestAFocusSessionLetsItsAppsAndPeopleThroughAndNothingElse(t *testing.T) {
	s := newTestService(t)
	s.SetFocusRules(notifypolicy.FocusRules{})
	if err := s.HoldFocus(FocusSession{Until: testClock(s).Now().Add(time.Hour), AllowApps: []string{"calendar*"}, AllowPeople: []string{"Ada*"}}); err != nil {
		t.Fatal(err)
	}
	meeting := s.Receive(Request{AppName: "calendar-app", Summary: "Standup in 5 minutes"})
	ada := s.Receive(Request{AppName: "chat", Summary: "Ada Lovelace"})
	other := s.Receive(Request{AppName: "chat", Summary: "Charles Babbage"})
	if !popped(s, meeting) || !popped(s, ada) {
		t.Errorf("an allowed app popped up %v, an allowed person %v; want both", popped(s, meeting), popped(s, ada))
	}
	if popped(s, other) {
		t.Error("a sender the session does not allow popped up")
	}
	s.ReleaseFocus()
	s.SetDND(true)
	if later := s.Receive(Request{AppName: "chat", Summary: "Ada Lovelace"}); popped(s, later) {
		t.Error("a person the ended session allowed still passed do-not-disturb")
	}
}
