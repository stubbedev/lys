package chargestate_test

import (
	"context"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/shell/service/chargestate"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type handler struct {
	departures chan time.Time
	full       chan struct{}
	limits     chan charge.Limit
}

func (h *handler) SetLimit(_ context.Context, _ charge.Caller, l charge.Limit) error {
	if h.limits != nil {
		h.limits <- l
	}
	return nil
}

func (h *handler) ChargeFull(context.Context, charge.Caller) error {
	h.full <- struct{}{}
	return nil
}

func (h *handler) SetDeparture(_ context.Context, _ charge.Caller, at time.Time) error {
	h.departures <- at
	return nil
}

var held = charge.State{Limit: charge.Limit80, Reason: charge.ReasonHolding, Dock: charge.DockDocked}

func next(t *testing.T, h *handler) time.Time {
	t.Helper()
	select {
	case at := <-h.departures:
		return at
	case <-time.After(10 * time.Second):
		t.Fatal("no departure passed")
		return time.Time{}
	}
}

// serve is lys-power on conn, off the bus again at release.
func serve(t *testing.T, conn *dbus.Conn, h charge.Handler) (server *charge.Server, release func()) {
	t.Helper()
	server, unexport, err := charge.Export(conn, h, held)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unexport)
	return server, dbusxtest.Own(t, conn, powerbus.Name)
}

func TestDeparturesArePassedOnceEachAndAgainWhenLysPowerReturns(t *testing.T) {
	bus := dbustest.Start(t)
	h := &handler{departures: make(chan time.Time, 8), full: make(chan struct{}, 1)}
	server, release := serve(t, bus.Conn(t), h)
	m := chargestate.Follow(bus.Conn(t), func(err error) { t.Errorf("following: %v", err) })
	t.Cleanup(func() { _ = m.Close() })

	start := time.Date(2026, 11, 23, 7, 0, 0, 0, time.UTC)
	meeting, flight := start.Add(time.Hour), start.Add(3*time.Hour)
	clk := fakeclock.At(start)
	changes := make(chan struct{}, 1)
	life, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.PassDepartures(life, chargestate.DepartureDeps{
			Clock: clk,
			Next: func(now time.Time) time.Time {
				switch {
				case now.Before(meeting):
					return meeting
				case now.Before(flight):
					return flight
				}
				return time.Time{}
			},
			Changes: changes,
			Failed:  func(err error) { t.Errorf("passing: %v", err) },
		})
	}()
	stop := func() { cancel(); <-done }
	t.Cleanup(stop)

	if got := next(t, h); !got.Equal(meeting) {
		t.Fatalf("passed %v, want the meeting %v", got, meeting)
	}
	changes <- struct{}{}
	server.Publish(charge.State{Limit: charge.Limit80, Reason: charge.ReasonEvent, FullBy: meeting, Dock: charge.DockDocked})
	clk.Advance(time.Hour)
	if got := next(t, h); !got.Equal(flight) {
		t.Fatalf("passed %v after the meeting began, want the flight %v; an unchanged departure was passed again", got, flight)
	}

	release()
	serve(t, bus.Conn(t), h)
	t.Cleanup(stop)
	if got := next(t, h); !got.Equal(flight) {
		t.Fatalf("passed %v when lys-power came back, want the flight %v", got, flight)
	}

	clk.Advance(2 * time.Hour)
	if got := next(t, h); !got.IsZero() {
		t.Fatalf("passed %v with nothing ahead, want none", got)
	}

	if err := m.ChargeFull(context.Background()); err != nil {
		t.Fatal(err)
	}
	<-h.full
}

func TestSetLimitAsksLysPowerForTheLimit(t *testing.T) {
	bus := dbustest.Start(t)
	h := &handler{departures: make(chan time.Time, 1), full: make(chan struct{}, 1), limits: make(chan charge.Limit, 1)}
	serve(t, bus.Conn(t), h)
	m := chargestate.Follow(bus.Conn(t), func(error) {})
	t.Cleanup(func() { _ = m.Close() })
	if err := m.SetLimit(context.Background(), charge.Limit90); err != nil {
		t.Fatal(err)
	}
	if got := <-h.limits; got != charge.Limit90 {
		t.Errorf("lys-power was asked for %d%%, want 90%%", got)
	}
}

func TestSetLimitWithoutLysPowerFails(t *testing.T) {
	bus := dbustest.Start(t)
	m := chargestate.Follow(bus.Conn(t), func(error) {})
	t.Cleanup(func() { _ = m.Close() })
	if err := m.SetLimit(context.Background(), charge.Limit90); err == nil {
		t.Error("a limit set with no lys-power on the bus succeeded")
	}
}
