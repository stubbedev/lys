package autobright

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/logind/logindtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestDisplaySessionsResolveTheUsersDisplaySession(t *testing.T) {
	fake := logindtest.Start(t, logindtest.Config{Display: "2"})
	s := displaySessions{manager: logind.NewManager(fake.Bus.Conn(t)), log: slog.New(slog.DiscardHandler)}
	for range 2 {
		session, err := s.Display(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if session.Path() != logind.SessionPath("2") {
			t.Fatalf("the display session is %s, want %s", session.Path(), logind.SessionPath("2"))
		}
	}
	if got := fake.CallsTo("Manager.GetSession"); len(got) != 2 {
		t.Errorf("GetSession calls %v, want one per resolve", got)
	}
}

func TestDisplaySessionsReportASessionThatIsGone(t *testing.T) {
	fake := logindtest.Start(t, logindtest.Config{})
	s := displaySessions{manager: logind.NewManager(fake.Bus.Conn(t)), log: slog.New(slog.DiscardHandler)}
	session, err := s.Display(context.Background())
	if derr, ok := errors.AsType[dbus.Error](err); !ok || derr.Name != logind.ErrNoSuchSession {
		t.Fatalf("Display with no session = %v, %v; want logind's %s", session, err, logind.ErrNoSuchSession)
	}
	if session != nil {
		t.Errorf("Display with no session returned %v", session)
	}
}

func TestDisplaySessionsTellOfASessionThatOpensOrCloses(t *testing.T) {
	fake := logindtest.Start(t, logindtest.Config{Display: "2"})
	s := displaySessions{manager: logind.NewManager(fake.Bus.Conn(t)), log: slog.New(slog.DiscardHandler)}
	changes, err := s.Changes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	fake.OpenDisplay(t, "5")
	waittest.For(t, changes, "the new session")
	if session, err := s.Display(t.Context()); err != nil || session.Path() != logind.SessionPath("5") {
		t.Fatalf("the display session is %v, %v; want 5", session, err)
	}
	fake.CloseSession(t, "5")
	waittest.For(t, changes, "the session to be gone")
	if session, err := s.Display(t.Context()); err == nil {
		t.Errorf("the display session is still %s", session.Path())
	}
}

func TestADisplaySessionIsAwayWhileLogindIsAndEndsWithWhatItCannotRead(t *testing.T) {
	fake := logindtest.Start(t, logindtest.Config{Display: "2"})
	s := displaySessions{manager: logind.NewManager(fake.Bus.Conn(t)), log: slog.New(slog.DiscardHandler)}
	session, err := s.Display(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	statuses, err := session.Follow(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	require := func(want logind.Status, when string) {
		t.Helper()
		if got := waittest.For(t, statuses, "the status "+when); got != want {
			t.Fatalf("%s the status is %+v, want %+v", when, got, want)
		}
	}
	require(logind.Status{Active: true}, "at first")
	fake.SetLockedHint(t, "2", true)
	require(logind.Status{Active: true, Locked: true}, "once locked")
	fake.Leave(t)
	require(logind.Status{}, "without logind")
	fake.ComeBack(t)
	require(logind.Status{Active: true, Locked: true}, "once logind is back")
	fake.AnnounceProperty(t, "2", "LockedHint", "no")
	if got, ok := waittest.Receive(t, statuses, "the end of the statuses"); ok {
		t.Errorf("after a hint that is no boolean came %+v, want the end", got)
	}
}
