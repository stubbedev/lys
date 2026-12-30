package focus

import (
	"context"
	"log"
	"slices"
	"time"
)

// Meeting is an event the user is busy with.
type Meeting struct {
	// ID tells the meeting from others, and from itself at another time.
	ID   string
	Ends time.Time
}

// Meetings is the calendars as Focus follows them.
type Meetings interface {
	// Running is the meetings running at now, and when others may be, the
	// zero time for when Changes ticks; false while that is not known.
	Running(now time.Time) (running []Meeting, changes time.Time, known bool)
	Changes() (ticks <-chan struct{}, stop func())
}

// Follower runs a session for each meeting: it begins and ends with it, takes
// the place of none the user started, and does not come back to a meeting the
// user ended it in.
type Follower struct {
	sessions *Service
	meetings Meetings
	chosen   chan *Profile
	stop     context.CancelFunc
	done     chan struct{}

	profile *Profile
	// seen is the session that ran when the follower last looked.
	seen *Session
}

// Follow runs sessions of profile during meetings until Close, none for nil.
func (s *Service) Follow(meetings Meetings, profile *Profile) *Follower {
	life, stop := context.WithCancel(context.Background())
	f := &Follower{sessions: s, meetings: meetings, chosen: make(chan *Profile), stop: stop, done: make(chan struct{}), profile: profile}
	go f.run(life)
	return f
}

// Choose has the meetings from now on run sessions of profile, none for nil.
func (f *Follower) Choose(profile *Profile) {
	select {
	case f.chosen <- profile:
	case <-f.done:
	}
}

// Close stops following; a session that runs goes on to its end.
func (f *Follower) Close() {
	f.stop()
	<-f.done
}

func (f *Follower) run(life context.Context) {
	defer close(f.done)
	planned, stopPlanned := f.meetings.Changes()
	defer stopPlanned()
	sessions, stopSessions := f.sessions.Changes()
	defer stopSessions()
	due := make(chan struct{}, 1)
	for {
		disarm := func() bool { return false }
		if at := f.follow(); !at.IsZero() {
			disarm = f.sessions.d.Clock.At(at, func() {
				select {
				case due <- struct{}{}:
				default:
				}
			})
		}
		select {
		case <-life.Done():
			disarm()
			return
		case _, more := <-planned:
			if !more {
				planned = nil
			}
		case <-sessions:
		case <-due:
		case f.profile = <-f.chosen:
		}
		disarm()
	}
}

// follow has the session that runs be that of the meeting to be in, and is when
// to look again.
func (f *Follower) follow() time.Time {
	now := f.sessions.d.Clock.Now()
	running, changes, known := f.meetings.Running(now)
	if !known {
		return changes
	}
	current, on := f.sessions.Current()
	left := f.sessions.leftMeetings()
	if f.seen != nil && now.Before(f.seen.Ends) && (!on || !current.is(*f.seen)) {
		left = ids(running)
	}
	left = slices.DeleteFunc(slices.Clone(left), func(id string) bool { return !slices.Contains(ids(running), id) })
	f.sessions.setLeft(left)
	if !on || current.Meeting != "" {
		f.hold(current, f.toBeIn(running, left))
	}
	f.seen = nil
	if current, on = f.sessions.Current(); on {
		f.seen = &current
	}
	return changes
}

// toBeIn is the meeting to run a session for: of those running the one that
// ends last, without those the user left.
func (f *Follower) toBeIn(running []Meeting, left []string) *Meeting {
	if f.profile == nil {
		return nil
	}
	var last *Meeting
	for i, m := range running {
		if !slices.Contains(left, m.ID) && (last == nil || m.Ends.After(last.Ends)) {
			last = &running[i]
		}
	}
	return last
}

// hold has the session of a meeting, the zero one for none, be that of m.
func (f *Follower) hold(current Session, m *Meeting) {
	switch {
	case m == nil:
		if current.Meeting != "" {
			f.sessions.end(nil)
		}
	case current.Meeting != m.ID || !current.Ends.Equal(m.Ends):
		if _, err := f.sessions.start(Session{Profile: *f.profile, Ends: m.Ends, Meeting: m.ID}); err != nil {
			log.Printf("focus: during a meeting: %v", err)
		}
	}
}

// is reports whether s is the session o.
func (s Session) is(o Session) bool {
	return s.Meeting == o.Meeting && s.Started.Equal(o.Started) && s.Ends.Equal(o.Ends)
}

func ids(meetings []Meeting) []string {
	out := make([]string, len(meetings))
	for i, m := range meetings {
		out[i] = m.ID
	}
	return out
}
