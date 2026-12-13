package main

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/stubbedev/lys/lib/threadprio/threadpriotest"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/session"
	"github.com/stubbedev/lys/wm/internal/testenv"
)

func dropJob(string, func() error) {}

type noDevices struct{}

func (noDevices) TakeDevice(path string) (session.TakenDevice, error) {
	return session.TakenDevice{}, fmt.Errorf("no device for %s in this test: %w", path, unix.EPERM)
}

func (noDevices) ReleaseDevice(session.Device) error { return nil }

func openInputThread(t *testing.T, bus string) (in *session.Libinput, tid int) {
	t.Helper()
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	path := session.LibinputPath(os.Getenv)
	in, err = session.OpenLibinput(l, session.LibinputOptions{Path: path, Opener: noDevices{}, Config: session.DefaultInputConfig(), Report: func(err error) { t.Errorf("reported: %v", err) }, Raise: func(hand func(string, func() error)) func() error {
		tid = unix.Gettid()
		return raise(inputThread, bus, hand).Restore
	}})
	testenv.Library(t, "libinput", path, err)
	return in, tid
}

func scheduleOf(t *testing.T, tid int) unix.SchedAttr {
	t.Helper()
	attr, err := threadpriotest.ScheduleOf(tid)
	if err != nil {
		t.Fatal(err)
	}
	return attr
}

func TestTheInputThreadRunsAtTheCompositorThreadsPriority(t *testing.T) {
	threadpriotest.RequireStandIn(t)
	threadpriotest.WithoutRTPrio(t)
	bus, _ := threadpriotest.RtkitStandingInWithBatch(t)
	type taken struct {
		s   unix.SchedAttr
		err error
	}
	compositor := threadpriotest.OnOwnThread(func() taken {
		r := raise(compositorThread, bus, dropJob)
		s, err := threadpriotest.ScheduleOf(unix.Gettid())
		return taken{s, errors.Join(err, r.Restore())}
	})
	if compositor.err != nil {
		t.Fatal(compositor.err)
	}
	in, tid := openInputThread(t, bus)
	defer func() {
		if err := in.Close(); err != nil {
			t.Error(err)
		}
	}()
	if got := scheduleOf(t, tid); got != compositor.s {
		t.Fatalf("the input thread runs at %+v, the compositor thread at %+v", got, compositor.s)
	}
}

func TestTheInputThreadIsGuardedByAThreadAboveIt(t *testing.T) {
	threadpriotest.RequireStandIn(t)
	threadpriotest.WithoutRTPrio(t)
	bus, asked := threadpriotest.RtkitStandingInWithBatch(t)
	in, tid := openInputThread(t, bus)
	defer func() {
		if err := in.Close(); err != nil {
			t.Error(err)
		}
	}()
	var watched, guard threadpriotest.Request
	select {
	case watched = <-asked:
	default:
		if got := scheduleOf(t, tid); got.Policy != unix.SCHED_RR {
			t.Fatalf("the input thread runs at %+v without having asked rtkit, want SCHED_RR", got)
		}
		t.Skip("the input thread took SCHED_RR without rtkit")
	}
	select {
	case guard = <-asked:
	default:
		t.Fatal("rtkit raised the input thread, but nothing asked it to raise a guard")
	}
	if watched.TID != tid || watched.Priority != threadpriotest.LoopRTPriority {
		t.Fatalf("rtkit was first asked for %+v, want the input thread %d at %d", watched, tid, threadpriotest.LoopRTPriority)
	}
	if guard.TID == tid || guard.Priority != threadpriotest.GuardRTPriority {
		t.Fatalf("rtkit was then asked for %+v, want another thread at %d", guard, threadpriotest.GuardRTPriority)
	}
}
