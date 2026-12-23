// Package idleinhibit keeps the session from going idle, for the user and
// for the apps that ask: its state in the shell, and
// dev.stubbe.lys.IdleInhibit1, which serves that state to other processes.
package idleinhibit

import (
	"cmp"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/shell/internal/clock"
)

// State is the user's inhibition, which runs until turned off or until its
// end, and the holds apps keep alongside it.
type State struct {
	clock clock.Clock

	mu       sync.Mutex
	run      *run
	duration inhibitduration.Duration
	holds    map[uint32]Hold
	nextHold uint32
	changes  feed.Tick
}

// run is the user's inhibition while it is on.
type run struct {
	// ends is the zero time for one without an end.
	ends   time.Time
	disarm func() bool
}

// Hold is one app's inhibition as the shell keeps it: who asked (an owner
// whose holds go together when it leaves the bus), from which process (0
// when the bus does not know it), for which app, and why.
type Hold struct {
	Owner       string
	PID         int32
	App, Reason string
}

// AppHold is one app's inhibition as the interface lists it.
type AppHold struct {
	ID          uint32
	App, Reason string
}

// Status is the inhibition at one instant. It changes when something does,
// not with the time that passes.
type Status struct {
	// Active is whether the user's inhibition is on, and Ends when it
	// ends, the zero time for one without an end or while it is off.
	Active bool
	Ends   time.Time
	// Duration is how long the user's inhibition runs unless told.
	Duration inhibitduration.Duration
	// Holds are the apps', by id.
	Holds []AppHold
}

// Indefinite reports a user's inhibition that is on and has no end.
func (s Status) Indefinite() bool { return s.Active && s.Ends.IsZero() }

// Remaining is how long the user's inhibition has left at now, rounded up
// to the second: 0 while it is off or has no end.
func (s Status) Remaining(now time.Time) time.Duration {
	if s.Ends.IsZero() {
		return 0
	}
	return clock.Left(s.Ends, now, time.Second)
}

// NewState starts with the user's inhibition off, timing it by clk.
func NewState(clk clock.Clock, duration inhibitduration.Duration) *State {
	return &State{clock: clk, duration: duration, holds: map[uint32]Hold{}}
}

// Status is the inhibition now.
func (s *State) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := Status{Active: s.run != nil, Duration: s.duration, Holds: make([]AppHold, 0, len(s.holds))}
	if s.run != nil {
		now.Ends = s.run.ends
	}
	for id, h := range s.holds {
		now.Holds = append(now.Holds, AppHold{ID: id, App: h.App, Reason: h.Reason})
	}
	slices.SortFunc(now.Holds, func(a, b AppHold) int { return cmp.Compare(a.ID, b.ID) })
	return now
}

// Active reports whether the user's inhibition is on.
func (s *State) Active() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.run != nil
}

// Duration is how long the user's inhibition runs unless told.
func (s *State) Duration() inhibitduration.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.duration
}

// Inhibiting reports whether idle must be inhibited: the user's inhibition
// is on, or an app holds one.
func (s *State) Inhibiting() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.run != nil || len(s.holds) > 0
}

// Changes ticks after every change of the status, until stop. Time passing
// is none.
func (s *State) Changes() (ticks <-chan struct{}, stop func()) { return s.changes.Subscribe() }

// Enable turns the user's inhibition on for length from now. One that is
// on already gets the new end.
func (s *State) Enable(length inhibitduration.Duration) {
	s.mu.Lock()
	s.enableLocked(length)
	s.mu.Unlock()
	feed.Notify(&s.changes)
}

// Disable turns the user's inhibition off.
func (s *State) Disable() {
	s.mu.Lock()
	s.stopLocked()
	s.mu.Unlock()
	feed.Notify(&s.changes)
}

// Toggle turns the user's inhibition off, or on for length when it is off.
func (s *State) Toggle(length inhibitduration.Duration) {
	s.mu.Lock()
	if s.run != nil {
		s.stopLocked()
	} else {
		s.enableLocked(length)
	}
	s.mu.Unlock()
	feed.Notify(&s.changes)
}

// SetDuration sets how long the user's inhibition runs unless told; one
// that is on starts over with it.
func (s *State) SetDuration(duration inhibitduration.Duration) {
	s.mu.Lock()
	s.duration = duration
	if s.run != nil {
		s.enableLocked(duration)
	}
	s.mu.Unlock()
	feed.Notify(&s.changes)
}

// enableLocked keeps the end as wall time only: against a monotonic reading
// the clock would not count a suspend.
func (s *State) enableLocked(length inhibitduration.Duration) {
	s.stopLocked()
	r := &run{}
	s.run = r
	if length.Indefinite() {
		return
	}
	r.ends = s.clock.Now().Add(length.Length()).Round(0)
	r.disarm = s.clock.At(r.ends, func() { s.expire(r) })
}

func (s *State) stopLocked() {
	if s.run != nil && s.run.disarm != nil {
		s.run.disarm()
	}
	s.run = nil
}

func (s *State) expire(r *run) {
	s.mu.Lock()
	ended := s.run == r
	if ended {
		s.run = nil
	}
	s.mu.Unlock()
	if ended {
		feed.Notify(&s.changes)
	}
}

// AddHold registers an app's inhibition, leaving the user's untouched,
// until the returned id is released.
func (s *State) AddHold(h Hold) uint32 {
	s.mu.Lock()
	s.nextHold++
	id := s.nextHold
	s.holds[id] = h
	s.mu.Unlock()
	feed.Notify(&s.changes)
	return id
}

// ReleaseHold drops one hold; false when id names none.
func (s *State) ReleaseHold(id uint32) bool {
	return s.release(func(held uint32, _ Hold) bool { return held == id })
}

// ReleaseOwnHold drops one hold owner took; false when id names none of
// its.
func (s *State) ReleaseOwnHold(owner string, id uint32) bool {
	return s.release(func(held uint32, h Hold) bool { return held == id && h.Owner == owner })
}

// ReleaseOwner drops every hold owner took.
func (s *State) ReleaseOwner(owner string) {
	s.release(func(_ uint32, h Hold) bool { return h.Owner == owner })
}

func (s *State) release(dropped func(id uint32, h Hold) bool) bool {
	s.mu.Lock()
	before := len(s.holds)
	maps.DeleteFunc(s.holds, dropped)
	released := len(s.holds) != before
	s.mu.Unlock()
	if released {
		feed.Notify(&s.changes)
	}
	return released
}

// Holds lists the apps' holds, by id.
func (s *State) Holds() map[uint32]Hold {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.holds)
}
