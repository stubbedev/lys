package powerprop_test

import (
	"context"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/shell/service/powerprop"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

var holding = charge.State{Limit: charge.Limit90, Reason: charge.ReasonHolding, Dock: charge.DockUnknown}

func serve(t *testing.T, conn *dbus.Conn) (stop func()) {
	t.Helper()
	_, unexport, err := charge.Export(conn, nil, holding)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unexport)
	return dbusxtest.Own(t, conn, powerbus.Name)
}

// Without the policy the property is of, lys-power running reads as
// lys-power gone: no value, and nothing to report.
func TestAPropertyHasNoValueWhileLysPowerRunsWithoutItsPolicy(t *testing.T) {
	bus := dbustest.Start(t)
	stop := serve(t, bus.Conn(t))
	client := charge.NewClient(bus.Conn(t))
	absences, arrivals := make(chan struct{}, 8), make(chan charge.State, 8)
	f := powerprop.Follow(powerprop.Stream[charge.State](client.Follow).Told(func(s charge.State) { arrivals <- s }, func(s charge.State) { t.Errorf("changed to %+v, want it to arrive", s) }),
		func(err error) { t.Errorf("following: %v", err) })
	ticks, unsubscribe := f.Subscribe()
	t.Cleanup(func() {
		unsubscribe()
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	})
	awaitRunning := func(what string, want bool) {
		t.Helper()
		for {
			if _, running := f.Value(); running == want {
				return
			}
			waittest.For(t, ticks, what)
		}
	}
	awaitRunning("the charge policy", true)
	if got := waittest.For(t, arrivals, "the charge policy's arrival"); got != holding {
		t.Errorf("arrived with %+v, want %+v", got, holding)
	}

	stop()
	awaitRunning("lys-power leaving", false)
	watch, err := client.Follow(context.WithoutCancel(t.Context()), func(s charge.State) { t.Errorf("a value %+v without the policy", s) }, func(err error) {
		if !powerbus.Absent(err) {
			t.Errorf("following without the policy: %v", err)
		}
		absences <- struct{}{}
	})
	if err != nil {
		t.Fatal(err)
	}
	waittest.For(t, absences, "lys-power gone")
	without := dbusxtest.Own(t, bus.Conn(t), powerbus.Name)
	waittest.For(t, absences, "the policy missing")
	if err := watch.Stop(); err != nil {
		t.Error(err)
	}
	if v, running := f.Value(); running {
		t.Errorf("lys-power without the policy has the value %+v", v)
	}

	without()
	serve(t, bus.Conn(t))
	awaitRunning("the charge policy back", true)
	if got := waittest.For(t, arrivals, "the charge policy's return"); got != holding {
		t.Errorf("came back with %+v, want %+v", got, holding)
	}
}
