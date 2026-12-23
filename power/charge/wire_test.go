package charge_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/powerbus"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type handler struct {
	mu         sync.Mutex
	refuse     bool
	limits     []charge.Limit
	full       int
	departures []time.Time
	callers    []charge.Caller
}

func (h *handler) heard(c charge.Caller) error {
	h.callers = append(h.callers, c)
	if h.refuse {
		return charge.Refusal{Reason: "polkit says no"}
	}
	return nil
}

func (h *handler) SetLimit(_ context.Context, c charge.Caller, limit charge.Limit) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.heard(c); err != nil {
		return err
	}
	h.limits = append(h.limits, limit)
	return nil
}

func (h *handler) ChargeFull(_ context.Context, c charge.Caller) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.heard(c); err != nil {
		return err
	}
	h.full++
	return nil
}

func (h *handler) SetDeparture(_ context.Context, c charge.Caller, at time.Time) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.heard(c); err != nil {
		return err
	}
	h.departures = append(h.departures, at)
	return nil
}

func (h *handler) snapshot() handler {
	h.mu.Lock()
	defer h.mu.Unlock()
	return handler{limits: h.limits, full: h.full, departures: h.departures, callers: h.callers}
}

func serve(t *testing.T, h charge.Handler, initial charge.State) (*dbustest.Bus, *charge.Server) {
	t.Helper()
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	server, unexport, err := charge.Export(conn, h, initial)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unexport)
	dbusxtest.Own(t, conn, powerbus.Name)
	return bus, server
}

func TestMethodsReachTheHandlerWithTheirCaller(t *testing.T) {
	h := &handler{}
	bus, _ := serve(t, h, charge.State{Limit: charge.DefaultLimit, Reason: charge.ReasonUnmanaged, Dock: charge.DockUnknown})
	client := charge.NewClient(bus.Conn(t))
	ctx := context.Background()

	if err := client.SetLimit(ctx, charge.Limit90); err != nil {
		t.Fatal(err)
	}
	if err := client.ChargeFull(ctx); err != nil {
		t.Fatal(err)
	}
	leave := time.Date(2026, 11, 23, 9, 0, 0, 0, time.UTC)
	if err := client.SetDeparture(ctx, leave); err != nil {
		t.Fatal(err)
	}
	if err := client.SetDeparture(ctx, time.Time{}); err != nil {
		t.Fatal(err)
	}

	got := h.snapshot()
	if len(got.limits) != 1 || got.limits[0] != charge.Limit90 || got.full != 1 {
		t.Errorf("limits %v, full %d", got.limits, got.full)
	}
	if len(got.departures) != 2 || !got.departures[0].Equal(leave) || !got.departures[1].IsZero() {
		t.Errorf("departures %v, want %v and none", got.departures, leave)
	}
	uid, pid := intconv.Must[uint32](os.Getuid()), intconv.Must[uint32](os.Getpid())
	for _, c := range got.callers {
		if c.UID != uid || c.PID != pid || c.Sender == "" {
			t.Errorf("caller %+v", c)
		}
	}
}

func TestBadArgumentsAreRefusedBeforeTheHandler(t *testing.T) {
	h := &handler{}
	bus, _ := serve(t, h, charge.State{Limit: charge.DefaultLimit, Reason: charge.ReasonUnmanaged, Dock: charge.DockUnknown})
	obj := bus.Conn(t).Object(powerbus.Name, charge.ServicePath)
	if err := obj.Call(charge.Interface+"."+charge.SetLimitMethod, 0, byte(87)).Err; dbusxtest.ErrorName(err) != dbusx.NameInvalidArgs {
		t.Errorf("a limit of 87: %v", err)
	}
	if err := obj.Call(charge.Interface+"."+charge.SetDepartureMethod, 0, int64(-1)).Err; dbusxtest.ErrorName(err) != dbusx.NameInvalidArgs {
		t.Errorf("a departure before the epoch: %v", err)
	}
	if heard := len(h.snapshot().callers); heard != 0 {
		t.Errorf("the handler heard %d refused calls", heard)
	}
}

func TestARefusalIsRefused(t *testing.T) {
	h := &handler{refuse: true}
	bus, _ := serve(t, h, charge.State{Limit: charge.DefaultLimit, Reason: charge.ReasonUnmanaged, Dock: charge.DockUnknown})
	err := charge.NewClient(bus.Conn(t)).SetLimit(context.Background(), charge.Limit95)
	if dbusxtest.ErrorName(err) != dbusx.NameRefused || !errors.Is(err, dbusx.ErrRefused) {
		t.Errorf("a refused limit: %v", err)
	}
}

func TestTheStateCrossesTheBusAndChangesAreAnnounced(t *testing.T) {
	initial := charge.State{Limit: charge.Limit85, Reason: charge.ReasonHolding, Dock: charge.DockDocked}
	bus, server := serve(t, &handler{}, initial)
	conn := bus.Conn(t)
	client := charge.NewClient(conn)
	got, err := client.State(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != initial {
		t.Errorf("state %+v, want %+v", got, initial)
	}

	states := dbusxtest.Following(t, client.Follow)
	if got := waittest.For(t, states, "the state now"); got != initial {
		t.Errorf("following starts with %+v, want %+v", got, initial)
	}

	full := time.Unix(time.Date(2026, 11, 23, 8, 30, 0, 0, time.UTC).Unix(), 0)
	next := charge.State{Limit: charge.Limit85, Reason: charge.ReasonUnplug, FullBy: full, Dock: charge.DockUndocked}
	server.Publish(next)
	if got := waittest.For(t, states, "the state announced"); got != next {
		t.Errorf("announced %+v, want %+v", got, next)
	}
	server.Publish(next)
	third := charge.State{Limit: charge.Limit85, Reason: charge.ReasonRequested, Dock: charge.DockUndocked}
	server.Publish(third)
	if got := waittest.For(t, states, "the state announced"); got != third {
		t.Errorf("announced %+v after an unchanged state, want only %+v", got, third)
	}
}

func TestTheHealthAndTheNextUnplugAreReadOncePublished(t *testing.T) {
	bus, server := serve(t, &handler{}, charge.State{Limit: charge.DefaultLimit, Reason: charge.ReasonUnmanaged, Dock: charge.DockUnknown})
	client, ctx := charge.NewClient(bus.Conn(t)), t.Context()
	if at, err := client.NextUnplug(ctx); err != nil || !at.IsZero() {
		t.Errorf("the next unplug before one is predicted = %s, %v; want none", at, err)
	}
	if h, err := client.Health(ctx); err != nil || h != (charge.Health{}) {
		t.Errorf("the health before it is known = %+v, %v; want none", h, err)
	}
	unplug := time.Unix(1797760800, 0)
	server.PublishNextUnplug(unplug)
	if at, err := client.NextUnplug(ctx); err != nil || !at.Equal(unplug) {
		t.Errorf("the next unplug = %s, %v; want %s", at, err, unplug)
	}
	for _, want := range []charge.Health{
		{Capacity: charge.Capacity{Full: 48670000, Design: 57000000, Unit: charge.UnitEnergy}, Cycles: 104},
		{Capacity: charge.Capacity{Full: 4200000, Design: 5000000, Unit: charge.UnitCharge}},
		{Cycles: 7},
	} {
		server.PublishHealth(want)
		if h, err := client.Health(ctx); err != nil || h != want {
			t.Errorf("the health = %+v, %v; want %+v", h, err, want)
		}
	}
	server.PublishHealth(charge.Health{Capacity: charge.Capacity{Full: 1, Unit: charge.UnitEnergy}})
	if h, err := client.Health(ctx); err == nil {
		t.Errorf("a design of 0 is read as %+v, want an error", h)
	}
}

func TestOnlyTheUnitsOfACapacityParse(t *testing.T) {
	for _, u := range []charge.CapacityUnit{charge.UnitNone, charge.UnitEnergy, charge.UnitCharge} {
		if got, err := charge.ParseCapacityUnit(u.String()); err != nil || got != u {
			t.Errorf("%s parsed to %v, %v", u, got, err)
		}
	}
	if u, err := charge.ParseCapacityUnit("volts"); err == nil {
		t.Errorf("volts parsed to %s, want an error", u)
	}
}

func TestLimits(t *testing.T) {
	for _, l := range charge.Limits() {
		got, err := charge.ParseLimit(uint64(l))
		if err != nil || got != l {
			t.Errorf("ParseLimit(%d) = %v, %v", l, got, err)
		}
		if l.Resume() != l.Percent()-charge.Gap {
			t.Errorf("%d resumes at %d", l, l.Resume())
		}
		if l.Holds() == (l == charge.Limit100) {
			t.Errorf("%d holds: %v", l, l.Holds())
		}
	}
	for _, bad := range []uint64{0, 50, 79, 81, 101, 255} {
		if _, err := charge.ParseLimit(bad); err == nil {
			t.Errorf("ParseLimit(%d) is no error", bad)
		}
	}
}
