package dbusx_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/waittest"
)

const changesProperty = "On"

type changesFixture struct {
	changes *dbusx.PropertyChanges
	bus     *dbustest.Bus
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
	f := &changesFixture{bus: bus, server: server.Names()[0], failed: make(chan error, 8)}
	f.changes = dbusx.OrderPropertyChanges(server, func(err error) { f.failed <- err })
	if _, err := dbusx.Export(server, path, dbusx.Interface{Name: iface, Properties: dbusx.Getters{changesProperty: get(f)}}); err != nil {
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
	f.changes.Announce(path, iface, f.set(false))
	f.changes.Announce(path, iface, f.set(true))
	sent := make(chan struct{})
	f.changes.Send(func() error { close(sent); return nil })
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
	f.wire.Require(t, "reply false", "signal true", "signal false", "signal true")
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
	if err := waittest.For(t, f.failed, "the failure"); !isDBusError(err, dbusx.ErrUnknownIface) {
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
	f.changes.Send(func() error { return refused })
	if err := waittest.For(t, f.failed, "the failure"); !errors.Is(err, refused) {
		t.Fatalf("the send failed with %v, want %v", err, refused)
	}
}
