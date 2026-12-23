package dbusxtest

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const followedBuffer = 16

// Following follows a property through follow, the Follow of a service's
// client, until t ends, and gives each value it is handed: the first is
// the one read as following started. t fails on what the client could
// not follow; a service that is not running is no failure.
func Following[T any](t testing.TB, follow func(context.Context, func(T), func(error)) (*dbusx.Watch, error)) <-chan T {
	t.Helper()
	values := make(chan T, followedBuffer)
	watch, err := follow(t.Context(), func(v T) { values <- v }, func(err error) {
		if !errors.Is(err, dbusx.ErrNotRunning) {
			t.Errorf("following: %v", err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := watch.Stop(); err != nil && !errors.Is(err, dbusx.ErrDisconnected) {
			t.Errorf("stop following: %v", err)
		}
	})
	return values
}

// ErrorName is the name of the error a call was answered with, "" for
// one that no peer answered.
func ErrorName(err error) string {
	reply, ok := errors.AsType[dbus.Error](err)
	if !ok {
		return ""
	}
	return reply.Name
}
