package focus

import (
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/desktop/feed"
)

// booked is a meeting of a fakeMeetings, from and to so many minutes after the
// clock of a rig starts.
type booked struct {
	id       string
	from, to int
}

type fakeMeetings struct {
	mu      sync.Mutex
	epoch   time.Time
	booked  []booked
	known   bool
	changes *feed.Tick
}

func (m *fakeMeetings) minute(n int) time.Time { return m.epoch.Add(time.Duration(n) * time.Minute) }

func (m *fakeMeetings) Running(now time.Time) (running []Meeting, changes time.Time, known bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, b := range m.booked {
		for _, at := range []time.Time{m.minute(b.from), m.minute(b.to)} {
			if at.After(now) && (changes.IsZero() || at.Before(changes)) {
				changes = at
			}
		}
		if !now.Before(m.minute(b.from)) && now.Before(m.minute(b.to)) {
			running = append(running, Meeting{ID: b.id, Ends: m.minute(b.to)})
		}
	}
	return running, changes, m.known
}

func (m *fakeMeetings) Changes() (<-chan struct{}, func()) { return m.changes.Subscribe() }

func (m *fakeMeetings) plan(known bool, meetings ...booked) {
	m.mu.Lock()
	m.known, m.booked = known, meetings
	m.mu.Unlock()
	feed.Notify(m.changes)
	synctest.Wait()
}

type meetingRig struct {
	*rig
	t        *testing.T
	sessions *Service
	meetings *fakeMeetings
	follower *Follower
}

// duringMeetings runs test with a Focus of deepWork during the meetings.
func duringMeetings(t *testing.T, test func(r *meetingRig), meetings ...booked) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		r := &meetingRig{rig: newRig(t), t: t}
		r.meetings = &fakeMeetings{epoch: r.clock.Now(), booked: meetings, known: true, changes: feed.NewTick()}
		r.start()
		test(r)
		r.follower.Close()
		r.meetings.changes.Close()
	})
}

func (r *meetingRig) start() {
	r.sessions = r.service()
	r.follower = r.sessions.Follow(r.meetings, &deepWork)
	synctest.Wait()
}

// to moves the clock to n minutes after its start.
func (r *meetingRig) to(n int) {
	r.clock.Advance(r.meetings.minute(n).Sub(r.clock.Now()))
	synctest.Wait()
}

// in holds the session running to be that of meeting until so many minutes
// after the start; a meeting of "" is a session of the user's.
func (r *meetingRig) in(meeting string, until int) {
	r.t.Helper()
	s, on := r.sessions.Current()
	if !on || s.Meeting != meeting || !s.Ends.Equal(r.meetings.minute(until)) {
		r.t.Errorf("the session is %+v, %v; want one of %q until %s", s, on, meeting, r.meetings.minute(until))
	}
}

func (r *meetingRig) quiet() {
	r.t.Helper()
	if s, on := r.sessions.Current(); on {
		r.t.Errorf("a session runs: %+v", s)
	}
}

func TestAFocusBeginsAndEndsWithAMeeting(t *testing.T) {
	duringMeetings(t, func(r *meetingRig) {
		r.quiet()
		r.to(10)
		r.in("standup", 30)
		if held, on := r.dnd.holding(); !on || !slices.Equal(held.AllowPeople, deepWork.AllowPeople) {
			t.Errorf("do not disturb is held as %+v, %v", held, on)
		}
		r.to(30)
		r.quiet()
		if _, on := r.dnd.holding(); on {
			t.Error("do not disturb outlasts the meeting")
		}
	}, booked{"standup", 10, 30})
}

func TestMeetingsThatMeetAreOneAfterTheOther(t *testing.T) {
	duringMeetings(t, func(r *meetingRig) {
		r.to(10)
		r.in("standup", 30)
		r.to(20)
		r.in("review", 40)
		r.to(30)
		r.in("review", 40)
		r.to(40)
		r.in("lunch", 60)
	}, booked{"standup", 10, 30}, booked{"review", 20, 40}, booked{"lunch", 40, 60})
}

func TestAFocusFollowsAMeetingThatIsMovedOrCalledOff(t *testing.T) {
	duringMeetings(t, func(r *meetingRig) {
		r.to(10)
		r.meetings.plan(true, booked{"standup", 10, 50})
		r.in("standup", 50)
		r.meetings.plan(false)
		r.in("standup", 50)
		r.meetings.plan(true)
		r.quiet()
		r.meetings.plan(true, booked{"standup", 10, 50})
		r.in("standup", 50)
	}, booked{"standup", 10, 30})
}

func TestAMeetingTheUserEndedTheFocusOfStaysWithout(t *testing.T) {
	duringMeetings(t, func(r *meetingRig) {
		r.to(10)
		r.sessions.End()
		synctest.Wait()
		r.quiet()
		r.meetings.plan(true, booked{"standup", 10, 30}, booked{"review", 20, 25})
		r.quiet()
		r.to(20)
		r.in("review", 25)
		r.to(25)
		r.quiet()
	}, booked{"standup", 10, 30})
}

// restart has the shell gone at once, before it follows what just happened, and
// another one start.
func (r *meetingRig) restart() {
	r.follower.Close()
	r.start()
}

func TestAMeetingTheUserLeftStaysLeftWhenTheShellRestarts(t *testing.T) {
	for name, leave := range map[string]func(r *meetingRig){
		"ended": func(r *meetingRig) { r.sessions.End() },
		"ended and followed": func(r *meetingRig) {
			r.sessions.End()
			synctest.Wait()
		},
		"another in its place": func(r *meetingRig) {
			if _, err := r.sessions.Start(Profile{}, r.meetings.minute(12)); err != nil {
				r.t.Fatal(err)
			}
			r.to(12)
		},
	} {
		t.Run(name, func(t *testing.T) {
			duringMeetings(t, func(r *meetingRig) {
				r.to(10)
				r.in("standup", 30)
				r.restart()
				r.in("standup", 30)
				leave(r)
				r.restart()
				r.quiet()
				r.restart()
				r.quiet()
				r.to(30)
				if kept, err := r.store.Load(); err != nil || kept.Session != nil || len(kept.Left) != 0 {
					t.Errorf("after the meeting %+v is kept, %v", kept, err)
				}
				r.to(40)
				r.in("review", 50)
			}, booked{"standup", 10, 30}, booked{"review", 40, 50})
		})
	}
}

func TestAMeetingTakesThePlaceOfNoFocusOfTheUser(t *testing.T) {
	duringMeetings(t, func(r *meetingRig) {
		if _, err := r.sessions.Start(Profile{}, r.meetings.minute(20)); err != nil {
			t.Fatal(err)
		}
		r.to(10)
		r.in("", 20)
		r.to(20)
		r.in("standup", 30)
		if _, err := r.sessions.Start(Profile{}, r.meetings.minute(25)); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		r.in("", 25)
		r.to(25)
		r.quiet()
	}, booked{"standup", 10, 30})
}

func TestTheFocusOfAMeetingIsSwitchedOffAndOn(t *testing.T) {
	duringMeetings(t, func(r *meetingRig) {
		r.to(10)
		r.follower.Choose(nil)
		synctest.Wait()
		r.quiet()
		r.follower.Choose(&Profile{Name: "Meetings"})
		synctest.Wait()
		r.in("standup", 30)
		if s, _ := r.sessions.Current(); s.Profile.Name != "Meetings" {
			t.Errorf("the session is one of %q", s.Profile.Name)
		}
	}, booked{"standup", 10, 30})
}

func TestAShellRestartedInAMeetingKnowsItsFocus(t *testing.T) {
	duringMeetings(t, func(r *meetingRig) {
		r.to(10)
		r.follower.Close()
		r.meetings.known = false
		r.start()
		r.in("standup", 30)
		r.meetings.plan(true)
		r.quiet()
	}, booked{"standup", 10, 30})
}
