package timers

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/identity"
)

// notes records the notifications posted, and a reminder's Snooze to
// press.
type notes struct {
	mu       sync.Mutex
	sent     []string
	snoozes  []func()
	reminded chan struct{}
}

func (n *notes) Notify(summary, body string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sent = append(n.sent, summary+"|"+body)
}

func (n *notes) Remind(summary, body string, snooze func()) {
	n.mu.Lock()
	n.sent = append(n.sent, summary+"|"+body)
	n.snoozes = append(n.snoozes, snooze)
	n.mu.Unlock()
	n.reminded <- struct{}{}
}

func (n *notes) snooze(i int) {
	n.mu.Lock()
	press := n.snoozes[i]
	n.mu.Unlock()
	press()
}

func (n *notes) all() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.sent)
}

func newNotes() *notes { return &notes{reminded: make(chan struct{}, 16)} }

func newService() (*Service, *fakeclock.Clock, *notes) {
	clock := fakeclock.New()
	n := newNotes()
	return New(clock, n, nil), clock, n
}

func TestATimerNotifiesWhenItsLengthHasPassedAndNotBefore(t *testing.T) {
	s, clock, n := newService()
	r := s.StartTimer(10*time.Minute, "tea")
	clock.Advance(10*time.Minute - time.Second)
	if got := n.all(); len(got) != 0 {
		t.Fatalf("notified %q a second early", got)
	}
	if got := s.Running(); len(got) != 1 || got[0].ID != r.ID {
		t.Fatalf("running %+v, want the timer", got)
	}
	clock.Advance(time.Second)
	want := []string{shelllocale.T("timers-timer-done") + "|tea\n" + shelllocale.T("timers-timer-length", i18n.Str("time", "10:00"))}
	if got := n.all(); !slices.Equal(got, want) {
		t.Fatalf("notified %q, want %q", got, want)
	}
	if got := s.Running(); len(got) != 0 {
		t.Errorf("running %+v after it fired", got)
	}
}

func TestAReminderFiresAtItsTime(t *testing.T) {
	s, clock, n := newService()
	at := clock.Now().Add(3 * time.Hour)
	s.StartReminder(at, "call")
	clock.Advance(3 * time.Hour)
	want := []string{shelllocale.T("timers-reminder") + "|call"}
	if got := n.all(); !slices.Equal(got, want) {
		t.Fatalf("notified %q, want %q", got, want)
	}
}

func TestACancelledRunNeverNotifies(t *testing.T) {
	s, clock, n := newService()
	r := s.StartTimer(time.Minute, "")
	if !s.Cancel(r.ID) {
		t.Fatal("cancel refused a running timer")
	}
	clock.Advance(time.Hour)
	if got := n.all(); len(got) != 0 {
		t.Errorf("a cancelled timer notified %q", got)
	}
	if s.Cancel(r.ID) {
		t.Error("cancelling twice succeeded")
	}
	if clock.Armed() != 0 {
		t.Errorf("%d timers still armed", clock.Armed())
	}
}

func TestAStopwatchSaysHowLongItRanOnceStopped(t *testing.T) {
	s, clock, n := newService()
	r := s.StartStopwatch("")
	clock.Advance(time.Hour + 2*time.Minute + 3*time.Second)
	if got := n.all(); len(got) != 0 {
		t.Fatalf("a running stopwatch notified %q", got)
	}
	if !s.Stop(r.ID) {
		t.Fatal("stop refused a running stopwatch")
	}
	want := []string{shelllocale.T("timers-stopwatch-stopped") + "|" + shelllocale.T("timers-ran-for", i18n.Str("time", "1:02:03"))}
	if got := n.all(); !slices.Equal(got, want) {
		t.Fatalf("notified %q, want %q", got, want)
	}
	if s.Stop(r.ID) {
		t.Error("stopping a stopped stopwatch succeeded")
	}
}

func TestStopRefusesATimer(t *testing.T) {
	s, _, n := newService()
	r := s.StartTimer(time.Minute, "")
	if s.Stop(r.ID) {
		t.Error("stop ended a timer")
	}
	if len(n.all()) != 0 || len(s.Running()) != 1 {
		t.Error("a refused stop changed the timer")
	}
}

func TestRunningListsStopwatchesThenSoonestFirst(t *testing.T) {
	s, clock, _ := newService()
	late := s.StartTimer(time.Hour, "late")
	soon := s.StartReminder(clock.Now().Add(time.Minute), "soon")
	watch := s.StartStopwatch("")
	var got []ID
	for _, r := range s.Running() {
		got = append(got, r.ID)
	}
	if want := []ID{watch.ID, soon.ID, late.ID}; !slices.Equal(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}

func TestChangesTickWhenARunStartsAndEnds(t *testing.T) {
	s, clock, _ := newService()
	ticks, stop := s.Changes()
	defer stop()
	s.StartTimer(time.Minute, "")
	<-ticks
	clock.Advance(time.Minute)
	<-ticks
}

func TestLeftRoundsUpAndElapsedDown(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	r := Run{Started: start, Ends: start.Add(time.Minute)}
	if got := Left(r, start.Add(500*time.Millisecond)); got != time.Minute {
		t.Errorf("left %v, want 1m", got)
	}
	if got := Left(r, start.Add(2*time.Minute)); got != 0 {
		t.Errorf("left %v past the end, want 0", got)
	}
	if got := Elapsed(r, start.Add(1500*time.Millisecond)); got != time.Second {
		t.Errorf("elapsed %v, want 1s", got)
	}
}

func TestSnoozeRemindsAgainTenMinutesLater(t *testing.T) {
	s, clock, n := newService()
	s.StartReminder(clock.Now().Add(time.Hour), "call")
	clock.Advance(time.Hour)
	<-n.reminded
	n.snooze(0)
	running := s.Running()
	if len(running) != 1 || running[0].Label != "call" || !running[0].Ends.Equal(clock.Now().Add(SnoozeLength)) {
		t.Fatalf("after Snooze running %+v, want call again in %v", running, SnoozeLength)
	}
	clock.Advance(SnoozeLength - time.Second)
	if got := n.all(); len(got) != 1 {
		t.Fatalf("a snoozed reminder fired early: %q", got)
	}
	clock.Advance(time.Second)
	<-n.reminded
	if got := n.all(); len(got) != 2 {
		t.Errorf("notified %q, want the reminder twice", got)
	}
}

func TestATimerOffersNoSnooze(t *testing.T) {
	s, clock, n := newService()
	s.StartTimer(time.Minute, "tea")
	clock.Advance(time.Minute)
	if len(n.snoozes) != 0 {
		t.Error("a timer's notification offered Snooze")
	}
}

func remindersAt(t *testing.T) FileStore {
	t.Helper()
	return NewFileStore(filepath.Join(t.TempDir(), identity.Name, RemindersFileName))
}

func TestRemindersOutliveARestartAndTimersDoNot(t *testing.T) {
	store := remindersAt(t)
	clock := fakeclock.New()
	s := New(clock, newNotes(), store)
	s.StartReminder(clock.Now().Add(2*time.Hour), "call bank")
	s.StartTimer(time.Hour, "tea")
	saved, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || saved[0].Label != "call bank" || !saved[0].At.Equal(clock.Now().Add(2*time.Hour)) {
		t.Fatalf("saved %+v, want the reminder alone", saved)
	}
	n := newNotes()
	again := New(clock, n, store)
	running := again.Running()
	if len(running) != 1 || running[0].Kind != KindReminder || running[0].Label != "call bank" {
		t.Fatalf("after a restart running %+v, want the reminder", running)
	}
	clock.Advance(2 * time.Hour)
	<-n.reminded
	if saved, err := store.Load(); err != nil || len(saved) != 0 {
		t.Errorf("after it fired saved %+v, %v, want none", saved, err)
	}
}

func TestAReminderDueWhileTheShellWasNotRunningFiresAtOnce(t *testing.T) {
	store := remindersAt(t)
	clock := fakeclock.New()
	if err := store.Save([]SavedReminder{{Label: "missed", Started: clock.Now().Add(-2 * time.Hour), At: clock.Now().Add(-time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	n := newNotes()
	New(clock, n, store)
	<-n.reminded
	if want := []string{shelllocale.T("timers-reminder") + "|missed"}; !slices.Equal(n.all(), want) {
		t.Errorf("notified %q, want %q", n.all(), want)
	}
}

func TestAReminderFileItCannotReadIsLeftAsItIs(t *testing.T) {
	store := remindersAt(t)
	if err := os.MkdirAll(filepath.Dir(store.path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	clock := fakeclock.New()
	s := New(clock, newNotes(), store)
	s.StartReminder(clock.Now().Add(time.Hour), "new")
	data, err := os.ReadFile(store.path)
	if err != nil || string(data) != "{not json" {
		t.Errorf("the file it could not read became %q, %v, want it untouched", data, err)
	}
	if _, err := store.Load(); err == nil {
		t.Error("a file that is no JSON loaded")
	}
	if err := os.WriteFile(store.path, []byte(`{"version":9,"reminders":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); err == nil {
		t.Error("a file of another version loaded")
	}
}
