package focusipc

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/waittest"
)

var started = time.Unix(1_800_000_000, 0)

// fakeSessions runs sessions of the profile Deep Work.
type fakeSessions struct {
	mu      sync.Mutex
	session Session
	changes chan struct{}
}

func newFakeSessions() *fakeSessions { return &fakeSessions{changes: make(chan struct{}, 8)} }

func (f *fakeSessions) set(session Session) (was Session) {
	f.mu.Lock()
	defer f.mu.Unlock()
	was, f.session = f.session, session
	f.changes <- struct{}{}
	return was
}

func (f *fakeSessions) Start(profile string, ends time.Time) error {
	if profile != "" && profile != "Deep Work" {
		return dbusx.ErrNotFound.Errorf("no Focus profile is called %q", profile)
	}
	if !ends.After(started) {
		return dbusx.ErrInvalidArgs.Errorf("the end has passed")
	}
	f.set(Session{Running: true, Profile: "Deep Work", Started: started, Ends: ends})
	return nil
}

func (f *fakeSessions) End() bool {
	if !f.Current().Running {
		return false
	}
	return f.set(Session{}).Running
}

func (f *fakeSessions) Current() Session {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.session
}

func (f *fakeSessions) Changes() (<-chan struct{}, func()) {
	return f.changes, func() { close(f.changes) }
}

func TestASessionIsStartedReadAndEnded(t *testing.T) {
	bus := dbustest.Start(t)
	client := NewClient(bus.Conn(t))
	if _, err := client.Session(t.Context()); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("without a shell: %v, want %v", err, dbusx.ErrNotRunning)
	}
	conn := bus.Conn(t)
	shellbustest.Own(t, conn)
	if err := client.End(t.Context()); !errors.Is(err, dbusx.ErrUnavailable) {
		t.Errorf("a shell without Focus sessions: %v, want %v", err, dbusx.ErrUnavailable)
	}
	daemon := NewDaemon(newFakeSessions(), []string{"Deep Work"})
	shellbustest.Serve(t, conn, daemon.Export)
	requireSession := func(want Session) {
		t.Helper()
		if got, err := client.Session(t.Context()); err != nil || got != want {
			t.Errorf("the session is %+v, %v, want %+v", got, err, want)
		}
	}
	requireSession(Session{})
	if err := client.End(t.Context()); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("end no session: %v, want %v", err, dbusx.ErrNotFound)
	}
	ends := started.Add(time.Hour)
	if err := client.Start(t.Context(), "", ends); err != nil {
		t.Fatal(err)
	}
	running := Session{Running: true, Profile: "Deep Work", Started: started, Ends: ends}
	requireSession(running)
	if err := client.Start(t.Context(), "Nap", ends); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("an unknown profile: %v, want %v", err, dbusx.ErrNotFound)
	}
	if err := client.Start(t.Context(), "", started); !errors.Is(err, dbusx.ErrInvalidArgs) {
		t.Errorf("an end that has passed: %v, want %v", err, dbusx.ErrInvalidArgs)
	}
	requireSession(running)
	if err := client.End(t.Context()); err != nil {
		t.Fatal(err)
	}
	requireSession(Session{})
	for _, want := range [][]string{{"Deep Work"}, {"Meetings", "Deep Work"}} {
		daemon.SetProfiles(want)
		if got, err := client.Profiles(t.Context()); err != nil || !slices.Equal(got, want) {
			t.Errorf("the profiles are %q, %v, want %q", got, err, want)
		}
	}
}

func TestASessionTheShellStartsOrEndsIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	sessions := newFakeSessions()
	shellbustest.Serve(t, bus.Conn(t), NewDaemon(sessions, nil).Export)
	seen := make(chan Session, 4)
	watch, err := NewClient(bus.Conn(t)).Follow(t.Context(), func(session Session) { seen <- session }, func(err error) { t.Error(err) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watch.Stop() })
	if got := waittest.For(t, seen, "the session as it is"); got.Running {
		t.Errorf("followed %+v first", got)
	}
	running := Session{Running: true, Started: started, Ends: started.Add(time.Minute)}
	for _, want := range []Session{running, {}} {
		sessions.set(want)
		if got := waittest.For(t, seen, "the session to change"); got != want {
			t.Errorf("followed %+v, want %+v", got, want)
		}
	}
}

func TestTheTimeLeftIsRoundedUpToTheMinute(t *testing.T) {
	for left, want := range map[time.Duration]time.Duration{
		-time.Second: 0, 0: 0, time.Second: time.Minute, time.Minute: time.Minute, time.Minute + 1: 2 * time.Minute,
	} {
		if got := Left(started.Add(left), started); got != want {
			t.Errorf("%v before the end, %v is left, want %v", left, got, want)
		}
	}
}
