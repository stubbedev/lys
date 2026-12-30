package dbus_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const callGuard = 20 * time.Second

func TestACallWithoutAReplySaysWhetherItWasSent(t *testing.T) {
	bus := dbustest.Start(t)
	open, closed := bus.Conn(t), bus.Conn(t)
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	unwritable := func(err error) bool { return errors.As(err, new(dbus.InvalidMessageError)) }
	for name, tc := range map[string]struct {
		conn *dbus.Conn
		path dbus.ObjectPath
		want func(error) bool
	}{
		"sent":               {open, handPath, func(err error) bool { return err == nil }},
		"on a closed one":    {closed, handPath, func(err error) bool { return errors.Is(err, dbus.ErrClosed) }},
		"with no path in it": {open, "no path", unwritable},
	} {
		t.Run(name, func(t *testing.T) {
			done := make(chan error, 1)
			go func() {
				done <- tc.conn.Object(open.Names()[0], tc.path).Call(handIface+".Quick", dbus.FlagNoReplyExpected).Err
			}()
			select {
			case err := <-done:
				if !tc.want(err) {
					t.Errorf("the call ended with %v", err)
				}
			case <-time.After(callGuard):
				t.Fatal("the call is never done")
			}
		})
	}
}
