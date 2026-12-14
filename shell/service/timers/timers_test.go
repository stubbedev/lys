package timers

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/i18n"
)

// notes records the notifications posted.
type notes struct {
	mu   sync.Mutex
	sent []string
}

func (n *notes) Notify(summary, body string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sent = append(n.sent, summary+"|"+body)
}

func (n *notes) all() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.sent)
}

func newService() (*Service, *fakeclock.Clock, *notes) {
	clock := fakeclock.New()
	n := &notes{}
	return New(clock, n), clock, n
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
	want := []string{i18n.T("timers-timer-done") + "|tea\n" + i18n.T("timers-timer-length", i18n.Str("time", "10:00"))}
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
	want := []string{i18n.T("timers-reminder") + "|call"}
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
	want := []string{i18n.T("timers-stopwatch-stopped") + "|" + i18n.T("timers-ran-for", i18n.Str("time", "1:02:03"))}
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
