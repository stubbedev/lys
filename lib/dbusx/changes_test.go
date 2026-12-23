package dbusx_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

const (
	changesProperty = "On"
	secondIface     = "dev.stubbe.lys.Second1"
)

type changesFixture struct {
	changes *dbusx.PropertyChanges
	bus     *dbustest.Bus
	conn    *dbus.Conn
	server  string
	wire    *dbusxtest.Wire
	failed  chan error
	mu      sync.Mutex
	on      bool
}

func startChanges(t *testing.T, get func(f *changesFixture) func() any) *changesFixture {
	t.Helper()
	bus := dbustest.Start(t)
	server := bus.Conn(t)
	f := &changesFixture{bus: bus, conn: server, server: server.Names()[0], failed: make(chan error, 8)}
	f.changes = dbusx.OrderPropertyChanges(server, func(err error) { f.failed <- err })
	if _, err := dbusx.Export(server, path,
		dbusx.Interface{Name: iface, Properties: dbusx.Getters{changesProperty: get(f)}},
		dbusx.Interface{Name: secondIface, Properties: dbusx.Getters{changesProperty: func() any { return "second" }}},
	); err != nil {
		t.Fatal(err)
	}
	f.wire = dbusxtest.DialWire(t, bus, f.server, path, changesProperty)
	return f
}

func startHeld(t *testing.T) (*changesFixture, *dbusxtest.Held) {
	t.Helper()
	var held *dbusxtest.Held
	f := startChanges(t, func(f *changesFixture) func() any {
		held = dbusxtest.Hold(f.value)
		return held.Get
	})
	return f, held
}

func (f *changesFixture) value() any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.on
}

func (f *changesFixture) set(on bool) func() map[string]any {
	return func() map[string]any {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.on = on
		return map[string]any{changesProperty: on}
	}
}

func (f *changesFixture) turnOn() map[string]any { return f.set(true)() }

func second(v string) func() map[string]any {
	return func() map[string]any { return map[string]any{changesProperty: v} }
}

// hold queues a send that runs until the returned release, so that what
// is queued after it waits.
func (f *changesFixture) hold(t *testing.T) (release func()) {
	t.Helper()
	running, gate := make(chan struct{}), make(chan struct{})
	if err := f.changes.Send(func() error { close(running); <-gate; return nil }); err != nil {
		t.Fatalf("queue the holding send: %v", err)
	}
	waittest.For(t, running, "the holding send to run")
	return func() { close(gate) }
}

// emit queues a PropertiesChanged of secondIface carrying v, sent by the
// test rather than announced.
func (f *changesFixture) emit(t *testing.T, v string) {
	t.Helper()
	if err := f.changes.Send(func() error {
		return f.conn.Emit(path, dbusx.PropertiesInterface+".PropertiesChanged", secondIface, map[string]dbus.Variant{changesProperty: dbus.MakeVariant(v)}, []string{})
	}); err != nil {
		t.Fatalf("queue the signal %q: %v", v, err)
	}
}

func (f *changesFixture) requireNoFailure(t *testing.T) {
	t.Helper()
	select {
	case err := <-f.failed:
		t.Fatalf("an announcement failed: %v", err)
	default:
	}
}

func TestAReadOfTheOlderValueIsAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	f, held := startHeld(t)
	announce := func() error { f.changes.Announce(path, iface, f.turnOn); return nil }
	f.wire.RequireReadAnsweredFirst(t, held, iface, announce, func() bool { return f.value() == true }, false, true)
}

func TestAnnouncementsReturnWhileTheBusHoldsTheirReadAndGoOutInOrder(t *testing.T) {
	f, held := startHeld(t)
	read := f.wire.ReadHeld(t, held, iface)
	f.changes.Announce(path, iface, f.set(true))
	f.changes.Announce(path, secondIface, second("second"))
	sent := make(chan struct{})
	if err := f.changes.Send(func() error { close(sent); return nil }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sent:
		t.Fatal("what followed the announcements ran while the older read was held")
	default:
	}
	held.Release()
	if done := waittest.For(t, read.Done, "the read's reply"); done.Err != nil {
		t.Fatalf("read: %v", done.Err)
	}
	waittest.For(t, sent, "what followed the announcements")
	f.wire.Require(t, "reply false", "signal true", `signal "second"`)
	f.requireNoFailure(t)
}

func TestChangesQueuedToOnePropertyGoOutAsOneSignalOfTheLastValue(t *testing.T) {
	f := startChanges(t, func(f *changesFixture) func() any { return f.value })
	release := f.hold(t)
	for i := range 1000 {
		f.changes.Announce(path, iface, f.set(i%2 == 1))
	}
	f.changes.Announce(path, secondIface, second("after"))
	release()
	f.wire.Require(t, "signal true", `signal "after"`)
	f.requireNoFailure(t)
}

func TestAQueuedChangeKeepsItsPlaceAmongInterfaces(t *testing.T) {
	f := startChanges(t, func(f *changesFixture) func() any { return f.value })
	release := f.hold(t)
	f.changes.Announce(path, iface, f.set(true))
	f.changes.Announce(path, secondIface, second("second"))
	f.changes.Announce(path, iface, f.set(false))
	release()
	f.wire.Require(t, "signal false", `signal "second"`)
	f.requireNoFailure(t)
}

func TestAChangeAfterASendGoesOutAfterIt(t *testing.T) {
	f := startChanges(t, func(f *changesFixture) func() any { return f.value })
	release := f.hold(t)
	f.changes.Announce(path, iface, f.set(true))
	f.emit(t, "sent")
	f.changes.Announce(path, iface, f.set(false))
	release()
	f.wire.Require(t, "signal true", `signal "sent"`, "signal false")
	f.requireNoFailure(t)
}

func TestSendsBeyondTheQueueAreRefusedAndTheQueuedOnesStillRun(t *testing.T) {
	f := startChanges(t, func(f *changesFixture) func() any { return f.value })
	release := f.hold(t)
	ran := make(chan struct{}, 1024)
	queued := 0
	for ; queued < cap(ran); queued++ {
		err := f.changes.Send(func() error { ran <- struct{}{}; return nil })
		if errors.Is(err, dbusx.ErrSendsQueued) {
			break
		}
		if err != nil {
			t.Fatalf("send %d failed with %v, want nil or ErrSendsQueued", queued, err)
		}
	}
	if queued == 0 || queued == cap(ran) {
		t.Fatalf("%d sends were queued before one was refused", queued)
	}
	release()
	for i := range queued {
		waittest.For(t, ran, fmt.Sprintf("queued send %d", i))
	}
	f.emit(t, "after")
	f.wire.Require(t, `signal "after"`)
	if len(ran) != 0 {
		t.Errorf("%d refused sends ran", len(ran))
	}
	f.requireNoFailure(t)
}

func TestAReadAfterAnAnnouncementHasTheNewerValue(t *testing.T) {
	f := startChanges(t, func(f *changesFixture) func() any { return f.value })
	f.changes.Announce(path, iface, f.turnOn)
	on, err := dbusx.Get[bool](t.Context(), f.bus.Conn(t).Object(f.server, path), iface, changesProperty)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !on {
		t.Error("a read after the announcement returned the older value")
	}
	f.wire.Require(t, "signal true")
	f.requireNoFailure(t)
}

func TestAnAnnouncementForAnInterfaceNotExportedFailsUnsent(t *testing.T) {
	f := startChanges(t, func(f *changesFixture) func() any { return f.value })
	f.changes.Announce(path, "dev.stubbe.lys.Missing1", f.turnOn)
	if err := waittest.For(t, f.failed, "the failure"); !isDBusError(err, dbusx.NameUnknownInterface) {
		t.Fatalf("announce on a missing interface failed with %v, want UnknownInterface", err)
	}
	f.changes.Announce(path, iface, f.set(false))
	f.wire.Require(t, "signal false")
	f.requireNoFailure(t)
}

func TestAChangeThatChangedNothingIsNotAnnounced(t *testing.T) {
	f := startChanges(t, func(f *changesFixture) func() any { return f.value })
	f.changes.Announce(path, "dev.stubbe.lys.Missing1", func() map[string]any { return nil })
	f.changes.Announce(path, iface, f.turnOn)
	f.wire.Require(t, "signal true")
	f.requireNoFailure(t)
}

func TestWhatFollowsAnnouncementsReportsItsFailure(t *testing.T) {
	f := startChanges(t, func(f *changesFixture) func() any { return f.value })
	refused := errors.New("refused")
	if err := f.changes.Send(func() error { return refused }); err != nil {
		t.Fatal(err)
	}
	if err := waittest.For(t, f.failed, "the failure"); !errors.Is(err, refused) {
		t.Fatalf("the send failed with %v, want %v", err, refused)
	}
}
