package dbusx_test

import (
	"sync"
	"sync/atomic"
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
	reading, release := make(chan struct{}), make(chan struct{})
	var held atomic.Bool
	f := startChanges(t, func(f *changesFixture) func() any {
		return func() any {
			v := f.value()
			if held.CompareAndSwap(false, true) {
				close(reading)
				<-release
			}
			return v
		}
	})
	read := f.read()
	waittest.For(t, reading, "the read to take the older value")
	applied := make(chan struct{})
	announced := make(chan error, 1)
	go func() {
		announced <- f.changes.Announce(path, iface, func() map[string]any {
			defer close(applied)
			return f.turnOn()
		})
	}()
	waittest.For(t, applied, "the change to be applied")
	close(release)
	if done := waittest.For(t, read.Done, "the read's reply"); done.Err != nil {
		t.Fatalf("read: %v", done.Err)
	}
	if err := waittest.For(t, announced, "the announcement"); err != nil {
		t.Fatalf("announce: %v", err)
	}
	f.wire.Require(t, "reply false", "signal true")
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
