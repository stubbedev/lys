package logind_test

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/logind/logindtest"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestStatusFollowsTheSessionAcrossARestartOfLogind(t *testing.T) {
	t.Parallel()
	fake, m := manager(t, logindtest.Config{Own: own, Display: display})
	s := session(t, m, own)
	statuses, failures := make(chan logind.Status, 8), make(chan error, 8)
	w, err := s.FollowStatus(t.Context(), func(err error) { failures <- err }, func(s logind.Status) { statuses <- s })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Stop() })
	require := func(want logind.Status, when string) {
		t.Helper()
		if got := waittest.For(t, statuses, "the status "+when); got != want {
			t.Fatalf("%s the status is %+v, want %+v", when, got, want)
		}
		if got, err := s.Status(t.Context()); err != nil || got != want {
			t.Fatalf("%s Status = %+v, %v; want %+v", when, got, err, want)
		}
	}
	require(logind.Status{Active: true}, "at first")
	fake.SetLockedHint(t, display, true)
	fake.SetLockedHint(t, own, true)
	require(logind.Status{Active: true, Locked: true}, "once locked")
	if err := s.SetIdleHint(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	require(logind.Status{Active: true, Locked: true, Idle: true}, "once idle")
	fake.Leave(t)
	if err := waittest.For(t, failures, "logind to leave"); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("without logind: %v, want ErrNotRunning", err)
	}
	if got, err := s.Status(t.Context()); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("Status without logind = %+v, %v; want ErrNotRunning", got, err)
	}
	fake.ComeBack(t)
	require(logind.Status{Active: true, Locked: true, Idle: true}, "once logind is back")
	fake.SetActive(t, own, false)
	require(logind.Status{Locked: true, Idle: true}, "in the background")
}

func TestAStatusThatIsNoBooleanIsAFailure(t *testing.T) {
	t.Parallel()
	fake, m := manager(t, logindtest.Config{Own: own})
	statuses, failures := make(chan logind.Status, 8), make(chan error, 8)
	w, err := session(t, m, own).FollowStatus(t.Context(), func(err error) { failures <- err }, func(s logind.Status) { statuses <- s })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Stop() })
	waittest.For(t, statuses, "the first status")
	fake.AnnounceProperty(t, own, "IdleHint", "yes")
	waittest.For(t, failures, "the hint that is no boolean")
	select {
	case got := <-statuses:
		t.Errorf("a hint that is no boolean became %+v", got)
	default:
	}
}

func TestWatchSessionsTellsOfASessionThatBeginsOrIsGone(t *testing.T) {
	t.Parallel()
	fake, m := manager(t, logindtest.Config{Display: display})
	changes := make(chan struct{}, 8)
	w, err := m.WatchSessions(t.Context(), func(err error) { t.Errorf("failed: %v", err) }, func() { changes <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Stop() })
	fake.SetLockedHint(t, display, true)
	fake.OpenDisplay(t, own)
	waittest.For(t, changes, "the session that began")
	if got := session(t, m, logind.AutoSession).Path(); got != logind.SessionPath(own) {
		t.Errorf("the display session is %s, want the one that began", got)
	}
	fake.CloseSession(t, own)
	waittest.For(t, changes, "the session that is gone")
	if len(changes) != 0 {
		t.Errorf("told %d times more, want once a session", len(changes))
	}
	if _, err := m.GetSession(t.Context(), own); err == nil {
		t.Error("the session that is gone still resolves")
	}
}

func TestAZeroHandleHasNoStatusAndNoSessions(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	if _, err := (logind.Session{}).Status(ctx); err == nil {
		t.Error("Status of a zero Session succeeded")
	}
	if _, err := (logind.Session{}).FollowStatus(ctx, func(error) {}, func(logind.Status) {}); err == nil {
		t.Error("FollowStatus of a zero Session succeeded")
	}
	if _, err := (logind.Manager{}).WatchSessions(ctx, func(error) {}, func() {}); err == nil {
		t.Error("WatchSessions of a zero Manager succeeded")
	}
}
