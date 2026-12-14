// Package timers runs the launcher's timers, stopwatches and reminders
// for the shell's lifetime: each ends in a notification, and the ones
// running are listed to cancel. Time is read and waited on through an
// injected clock at wall time, so a reminder set for 17:00 fires at
// 17:00 across a suspend.
package timers

import (
	"cmp"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/i18n"

	"github.com/stubbedev/lys/shell/service/idleinhibit"
)

// Kind is what a run is.
type Kind uint8

// The kinds of run.
const (
	// KindTimer ends after a length.
	KindTimer Kind = iota + 1
	// KindReminder ends at a time of day.
	KindReminder
	// KindStopwatch runs until stopped, then says how long it ran.
	KindStopwatch
)

// ID names one run for the service's lifetime.
type ID uint64

// Run is a timer, reminder or stopwatch running.
type Run struct {
	ID    ID
	Kind  Kind
	Label string
	// Started is when it began; Ends when a timer or reminder fires, the
	// zero time for a stopwatch.
	Started, Ends time.Time
}

// Clock is the wall clock the runs are timed by.
type Clock interface {
	Now() time.Time
	// At runs fn once the clock reaches at; stop disarms it, reporting
	// whether it was still armed.
	At(at time.Time, fn func()) (stop func() bool)
}

// Notifier posts the notification a run ends in.
type Notifier interface {
	Notify(summary, body string)
}

// Service holds the runs.
type Service struct {
	clock  Clock
	notify Notifier

	mu      sync.Mutex
	last    ID
	running map[ID]*run
	changes *feed.Tick
}

type run struct {
	Run
	stop func() bool
}

// New is a service timing by clock and notifying through notify.
func New(clock Clock, notify Notifier) *Service {
	return &Service{clock: clock, notify: notify, running: map[ID]*run{}, changes: feed.NewTick()}
}

// StartTimer starts a timer of length d, labelled label ("" for none).
func (s *Service) StartTimer(d time.Duration, label string) Run {
	now := s.clock.Now()
	return s.start(Run{Kind: KindTimer, Label: label, Started: now, Ends: now.Add(d)})
}

// StartReminder fires at at, labelled label.
func (s *Service) StartReminder(at time.Time, label string) Run {
	return s.start(Run{Kind: KindReminder, Label: label, Started: s.clock.Now(), Ends: at})
}

// StartStopwatch starts a stopwatch, labelled label.
func (s *Service) StartStopwatch(label string) Run {
	return s.start(Run{Kind: KindStopwatch, Label: label, Started: s.clock.Now()})
}

func (s *Service) start(r Run) Run {
	s.mu.Lock()
	s.last++
	r.ID = s.last
	entry := &run{Run: r}
	s.running[r.ID] = entry
	if r.Kind != KindStopwatch {
		entry.stop = s.clock.At(r.Ends, func() { s.fire(r.ID) })
	}
	s.mu.Unlock()
	feed.Notify(s.changes)
	return r
}

// fire ends run id with its notification, unless it was cancelled.
func (s *Service) fire(id ID) {
	r, ok := s.take(id)
	if !ok {
		return
	}
	summary, body := endedText(r.Run, s.clock.Now())
	s.notify.Notify(summary, body)
}

// take removes run id, reporting whether it was running.
func (s *Service) take(id ID) (*run, bool) {
	s.mu.Lock()
	r, ok := s.running[id]
	delete(s.running, id)
	s.mu.Unlock()
	if ok {
		feed.Notify(s.changes)
	}
	return r, ok
}

// Cancel ends run id with no notification; false when it no longer
// runs.
func (s *Service) Cancel(id ID) bool {
	r, ok := s.take(id)
	if ok && r.stop != nil {
		r.stop()
	}
	return ok
}

// Stop ends stopwatch id with the notification of how long it ran;
// false when it no longer runs or is no stopwatch.
func (s *Service) Stop(id ID) bool {
	s.mu.Lock()
	r, ok := s.running[id]
	s.mu.Unlock()
	if !ok || r.Kind != KindStopwatch {
		return false
	}
	if _, ok := s.take(id); !ok {
		return false
	}
	summary, body := endedText(r.Run, s.clock.Now())
	s.notify.Notify(summary, body)
	return true
}

// Running is the runs, stopwatches first, then the timers and reminders
// soonest to end first.
func (s *Service) Running() []Run {
	s.mu.Lock()
	out := make([]Run, 0, len(s.running))
	for _, r := range s.running {
		out = append(out, r.Run)
	}
	s.mu.Unlock()
	slices.SortFunc(out, func(a, b Run) int {
		if c := cmp.Compare(rank(a), rank(b)); c != 0 {
			return c
		}
		if c := a.Ends.Compare(b.Ends); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

func rank(r Run) int {
	if r.Kind == KindStopwatch {
		return 0
	}
	return 1
}

// Changes ticks after a run started or ended, until stop.
func (s *Service) Changes() (ticks <-chan struct{}, stop func()) { return s.changes.Subscribe() }

// Elapsed is how long r has run at now, to the second.
func Elapsed(r Run, now time.Time) time.Duration { return now.Sub(r.Started).Truncate(time.Second) }

// Left is how long r has to run at now, to the second, rounded up.
func Left(r Run, now time.Time) time.Duration {
	left := r.Ends.Sub(now)
	if left <= 0 {
		return 0
	}
	return (left + time.Second - 1).Truncate(time.Second)
}

// FormatDuration is d as M:SS, or H:MM:SS from an hour.
func FormatDuration(d time.Duration) string {
	return idleinhibit.FormatDuration(uint32(min(max(d/time.Second, 0), 1<<32-1)))
}

// endedText is the notification r ends in at now.
func endedText(r Run, now time.Time) (summary, body string) {
	label := r.Label
	switch r.Kind {
	case KindStopwatch:
		return i18n.T("timers-stopwatch-stopped"), labelled(label, i18n.T("timers-ran-for", i18n.Str("time", FormatDuration(Elapsed(r, now)))))
	case KindReminder:
		return i18n.T("timers-reminder"), cmp.Or(label, i18n.T("timers-reminder-unlabelled"))
	}
	return i18n.T("timers-timer-done"), labelled(label, i18n.T("timers-timer-length", i18n.Str("time", FormatDuration(r.Ends.Sub(r.Started)))))
}

// labelled is text under label, when there is one.
func labelled(label, text string) string {
	if label == "" {
		return text
	}
	return label + "\n" + text
}
