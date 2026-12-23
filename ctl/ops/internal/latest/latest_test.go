package latest

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

type following = func(context.Context, func(int), func(error)) (*dbusx.Watch, error)

// started is a follow that runs begin on its watch's goroutine or before
// it returns, and what its watch became.
func started(conn *dbus.Conn, watch **dbusx.Watch, begin func(handle func(int), failed func(error))) following {
	return func(ctx context.Context, handle func(int), failed func(error)) (*dbusx.Watch, error) {
		w, err := dbusx.WatchSignals(ctx, conn, dbusx.FromBus(), failed, dbusx.OnNameLost(func(string, dbus.Sequence) error { return nil }))
		*watch = w
		begin(handle, failed)
		return w, err
	}
}

func requireStopped(t *testing.T, watch *dbusx.Watch) {
	t.Helper()
	select {
	case <-watch.Done():
	default:
		t.Error("the watch goes on after its reader left")
	}
}

func TestAReplacedValueIsLeftOutAndTheFailureComesAfterTheLast(t *testing.T) {
	refused := errors.New("refused")
	var watch *dbusx.Watch
	var got []int
	var ended error
	for v, err := range Of(t.Context(), started(dbustest.Start(t).Conn(t), &watch, func(handle func(int), failed func(error)) {
		for i := range 1000 {
			handle(i)
		}
		failed(refused)
		failed(errors.New("another"))
	})) {
		if err != nil {
			ended = err
			continue
		}
		got = append(got, v)
	}
	if len(got) != 1 || got[0] != 999 || !errors.Is(ended, refused) {
		t.Errorf("read %v, then %v; want the last value alone, then the first failure", got, ended)
	}
	requireStopped(t, watch)
}

func TestAReaderThatLeavesStopsTheWatch(t *testing.T) {
	var watch *dbusx.Watch
	for v, err := range Of(t.Context(), started(dbustest.Start(t).Conn(t), &watch, func(handle func(int), _ func(error)) { handle(1) })) {
		if v != 1 || err != nil {
			t.Errorf("read %d, %v", v, err)
		}
		break
	}
	requireStopped(t, watch)
}

func TestAConnectionThatClosesIsAFailure(t *testing.T) {
	conn := dbustest.Start(t).Conn(t)
	var watch *dbusx.Watch
	var ended error
	for _, err := range Of(t.Context(), started(conn, &watch, func(func(int), func(error)) { _ = conn.Close() })) {
		ended = err
	}
	if !errors.Is(ended, dbusx.ErrDisconnected) {
		t.Errorf("ended with %v, want ErrDisconnected", ended)
	}
}

func TestAContextThatEndsIsNoFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	var watch *dbusx.Watch
	for v, err := range Of(ctx, started(dbustest.Start(t).Conn(t), &watch, func(func(int), func(error)) { cancel() })) {
		t.Errorf("read %d, %v after the context ended", v, err)
	}
	requireStopped(t, watch)
}

func TestAFollowThatCannotStartIsItsFailure(t *testing.T) {
	refused := errors.New("refused")
	var ended error
	for _, err := range Of(t.Context(), func(context.Context, func(int), func(error)) (*dbusx.Watch, error) { return nil, refused }) {
		ended = err
	}
	if !errors.Is(ended, refused) {
		t.Errorf("ended with %v, want %v", ended, refused)
	}
}
