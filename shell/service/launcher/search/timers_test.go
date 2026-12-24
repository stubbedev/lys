package search

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/timers"
)

// fakeTimers records what is started and holds the runs listed.
type fakeTimers struct {
	mu        sync.Mutex
	started   []timers.Run
	running   []timers.Run
	cancelled []timers.ID
	stopped   []timers.ID
	gone      bool
}

func (f *fakeTimers) record(r timers.Run) timers.Run {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = append(f.started, r)
	return r
}

func (f *fakeTimers) StartTimer(d time.Duration, label string) timers.Run {
	return f.record(timers.Run{Kind: timers.KindTimer, Label: label, Ends: timerClock.Add(d)})
}

func (f *fakeTimers) StartReminder(at time.Time, label string) timers.Run {
	return f.record(timers.Run{Kind: timers.KindReminder, Label: label, Ends: at})
}

func (f *fakeTimers) StartStopwatch(label string) timers.Run {
	return f.record(timers.Run{Kind: timers.KindStopwatch, Label: label})
}

func (f *fakeTimers) Running() []timers.Run { return slices.Clone(f.running) }

func (f *fakeTimers) Cancel(id timers.ID) bool {
	f.cancelled = append(f.cancelled, id)
	return !f.gone
}

func (f *fakeTimers) Stop(id timers.ID) bool {
	f.stopped = append(f.stopped, id)
	return !f.gone
}

var timerClock = time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC)

func startedBy(t *testing.T, query string) timers.Run {
	t.Helper()
	f := &fakeTimers{}
	a := NewTimerAnswer(f, func() time.Time { return timerClock })
	rows := a.Answer(query)
	if len(rows) != 1 {
		t.Fatalf("%q: rows %q", query, answerTitles(rows))
	}
	closes(t, a.Actions(rows[0])[0].Run(context.Background()))
	if len(f.started) != 1 {
		t.Fatalf("%q started %+v", query, f.started)
	}
	return f.started[0]
}

func TestTimersStartWhenChosen(t *testing.T) {
	if r := startedBy(t, "timer 10m tea"); r.Kind != timers.KindTimer || r.Label != "tea" || !r.Ends.Equal(timerClock.Add(10*time.Minute)) {
		t.Errorf("timer 10m tea started %+v", r)
	}
	if r := startedBy(t, "timer 1m30s"); !r.Ends.Equal(timerClock.Add(90 * time.Second)) {
		t.Errorf("timer 1m30s started %+v", r)
	}
	if r := startedBy(t, "stopwatch"); r.Kind != timers.KindStopwatch {
		t.Errorf("stopwatch started %+v", r)
	}
	if r := startedBy(t, "remind 17:00 call mum"); r.Kind != timers.KindReminder || r.Label != "call mum" || !r.Ends.Equal(time.Date(2026, 3, 1, 17, 0, 0, 0, time.UTC)) {
		t.Errorf("remind 17:00 started %+v", r)
	}
	if r := startedBy(t, "remind 08:00 run"); !r.Ends.Equal(time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC)) {
		t.Errorf("a time already passed today reminds %v, want tomorrow", r.Ends)
	}
	if r := startedBy(t, "remind 45m stretch"); !r.Ends.Equal(timerClock.Add(45 * time.Minute)) {
		t.Errorf("remind 45m started %+v", r)
	}
}

func TestARemindersDayIsNamedBeforeItsTime(t *testing.T) {
	if r := startedBy(t, "remind tomorrow 9:00 call bank"); r.Kind != timers.KindReminder || r.Label != "call bank" || !r.Ends.Equal(time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("remind tomorrow 9:00 call bank started %+v", r)
	}
	if r := startedBy(t, "remind Today 23:30"); r.Label != "" || !r.Ends.Equal(time.Date(2026, 3, 1, 23, 30, 0, 0, time.UTC)) {
		t.Errorf("remind today 23:30 started %+v", r)
	}
	if r := startedBy(t, "remind fri 8:15 standup"); !r.Ends.Equal(time.Date(2026, 3, 6, 8, 15, 0, 0, time.UTC)) {
		t.Errorf("remind fri 8:15 started %+v, want the coming Friday", r)
	}
	if r := startedBy(t, "remind sunday 08:00 run"); !r.Ends.Equal(time.Date(2026, 3, 8, 8, 0, 0, 0, time.UTC)) {
		t.Errorf("remind sunday 08:00 on a Sunday past 08:00 reminds %v, want next Sunday", r.Ends)
	}
}

func TestARemindersDayWithoutATimeOrPastStartsNothing(t *testing.T) {
	a := NewTimerAnswer(&fakeTimers{}, func() time.Time { return timerClock })
	for _, q := range []string{"remind tomorrow", "remind tomorrow call", "remind tomorrow 25:00", "remind today 08:00 run", "remind someday 9:00"} {
		if rows := a.Answer(q); rows != nil {
			t.Errorf("%q answered %q", q, answerTitles(rows))
		}
	}
}

func TestWhatIsNoTimerStartsNothing(t *testing.T) {
	a := NewTimerAnswer(&fakeTimers{}, func() time.Time { return timerClock })
	for _, q := range []string{"timer", "timer tea", "timer 0m", "remind", "remind noon call", "remind 25:00", "timers 10m", "stopwatches"} {
		if rows := a.Answer(q); rows != nil {
			t.Errorf("%q answered %q", q, answerTitles(rows))
		}
	}
}

func TestTheRunningTimersAreListedWithCancel(t *testing.T) {
	f := &fakeTimers{running: []timers.Run{
		{ID: 1, Kind: timers.KindStopwatch, Started: timerClock.Add(-65 * time.Second)},
		{ID: 2, Kind: timers.KindTimer, Label: "tea", Started: timerClock, Ends: timerClock.Add(4 * time.Minute)},
		{ID: 3, Kind: timers.KindReminder, Label: "call", Ends: time.Date(2026, 3, 1, 17, 0, 0, 0, time.UTC)},
	}}
	r := NewRunningTimers(f, func() time.Time { return timerClock })
	rows := loaded(t, r)
	if got, want := answerTitles(rows), []string{shelllocale.T("launcher-timer-kind-stopwatch"), "tea", "call"}; !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	if want := shelllocale.T("launcher-timer-running-for", i18n.Str("time", "1:05")); rows[0].Subtitle != want {
		t.Errorf("stopwatch subtitle %q, want %q", rows[0].Subtitle, want)
	}
	if want := shelllocale.T("launcher-timer-left", i18n.Str("time", "4:00")); rows[1].Subtitle != want {
		t.Errorf("timer subtitle %q, want %q", rows[1].Subtitle, want)
	}
	watch := r.Actions(rows[0])
	if got := actionTitles(watch); !slices.Equal(got, []string{shelllocale.T("launcher-action-stop-stopwatch"), shelllocale.T("launcher-action-cancel-timer")}) {
		t.Errorf("stopwatch actions %q", got)
	}
	closes(t, watch[0].Run(context.Background()))
	tea := r.Actions(rows[1])
	if got := actionTitles(tea); !slices.Equal(got, []string{shelllocale.T("launcher-action-cancel-timer")}) {
		t.Errorf("timer actions %q", got)
	}
	if _, ok := tea[0].Run(context.Background()).(Reload); !ok {
		t.Error("cancelling does not list the runs again")
	}
	if !slices.Equal(f.stopped, []timers.ID{1}) || !slices.Equal(f.cancelled, []timers.ID{2}) {
		t.Errorf("stopped %v, cancelled %v", f.stopped, f.cancelled)
	}
}

func TestARunEndedSinceItWasListedSaysSo(t *testing.T) {
	f := &fakeTimers{running: []timers.Run{{ID: 7, Kind: timers.KindStopwatch}}, gone: true}
	r := NewRunningTimers(f, func() time.Time { return timerClock })
	for _, a := range r.Actions(loaded(t, r)[0]) {
		o, ok := a.Run(context.Background()).(Failed)
		if !ok || o.Summary != shelllocale.T("launcher-timer-gone") {
			t.Errorf("%s on a gone run: %#v", a.Title, o)
		}
	}
}

func TestNoRunsListNothing(t *testing.T) {
	if rows := loaded(t, NewRunningTimers(&fakeTimers{}, time.Now)); len(rows) != 0 {
		t.Errorf("rows %q", answerTitles(rows))
	}
}
