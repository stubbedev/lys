package dbusx_test

import (
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

const changesProperty = "On"

type changesFixture struct {
	changes *dbusx.PropertyChanges
	client  *dbus.Conn
	server  string
	wire    *dbusxtest.Wire
	mu      sync.Mutex
	on      bool
}

func startChanges(t *testing.T, get func(f *changesFixture) func() any) *changesFixture {
	t.Helper()
	bus := dbustest.Start(t)
	server := bus.Conn(t)
	f := &changesFixture{changes: dbusx.OrderPropertyChanges(server), server: server.Names()[0]}
	if _, err := dbusx.Export(server, path, dbusx.Interface{Name: iface, Properties: dbusx.Getters{changesProperty: get(f)}}); err != nil {
		t.Fatal(err)
	}
	f.wire = dbusxtest.DialWire(t, bus, f.server, path, changesProperty)
	f.client = f.wire.Conn
	return f
}

func (f *changesFixture) value() any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.on
}

func (f *changesFixture) turnOn() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.on = true
	return map[string]any{changesProperty: true}
}

func (f *changesFixture) read() *dbus.Call {
	return f.client.Object(f.server, path).Go(dbusx.PropertiesInterface+".Get", 0, make(chan *dbus.Call, 1), iface, changesProperty)
}

func TestAReadOfTheOlderValueIsAnsweredBeforeTheChangeIsAnnounced(t *testing.T) {
	var held *dbusxtest.Held
	f := startChanges(t, func(f *changesFixture) func() any {
		held = dbusxtest.Hold(f.value)
		return held.Get
	})
	announce := func() error { return f.changes.Announce(path, iface, f.turnOn) }
	f.wire.RequireReadAnsweredFirst(t, held, iface, announce, func() bool { return f.value() == true }, false, true)
}

func TestAReadAfterAnAnnouncementHasTheNewerValue(t *testing.T) {
	f := startChanges(t, func(f *changesFixture) func() any { return f.value })
	if err := f.changes.Announce(path, iface, f.turnOn); err != nil {
		t.Fatalf("announce: %v", err)
	}
	if done := waittest.For(t, f.read().Done, "the read's reply"); done.Err != nil {
		t.Fatalf("read: %v", done.Err)
	}
	f.wire.Require(t, "signal true", "reply true")
}

func TestAnAnnouncementForAnInterfaceNotExportedFailsUnsent(t *testing.T) {
	f := startChanges(t, func(f *changesFixture) func() any { return f.value })
	err := f.changes.Announce(path, "dev.stubbe.lys.Missing1", f.turnOn)
	if !isDBusError(err, dbusx.ErrUnknownIface) {
		t.Fatalf("announce on a missing interface = %v, want UnknownInterface", err)
	}
	if err := f.changes.Announce(path, iface, f.turnOn); err != nil {
		t.Fatalf("announce: %v", err)
	}
	f.wire.Require(t, "signal true")
}

func TestAChangeThatChangedNothingIsNotAnnounced(t *testing.T) {
	f := startChanges(t, func(f *changesFixture) func() any { return f.value })
	if err := f.changes.Announce(path, "dev.stubbe.lys.Missing1", func() map[string]any { return nil }); err != nil {
		t.Fatalf("announcing no change read the interface back and sent: %v", err)
	}
	if err := f.changes.Announce(path, iface, f.turnOn); err != nil {
		t.Fatalf("announce: %v", err)
	}
	f.wire.Require(t, "signal true")
}
