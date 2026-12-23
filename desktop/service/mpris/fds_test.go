package mpris

import (
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/mpris2"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func changedWith(iface string, fd dbus.UnixFD) dbusx.ChangedProperties {
	return dbusx.ChangedProperties{Interface: iface, Changed: map[string]dbus.Variant{"Handle": dbus.MakeVariant(fd)}, Invalidated: []string{}}
}

func emitChanged(t *testing.T, conn *dbus.Conn, c dbusx.ChangedProperties) {
	t.Helper()
	if err := dbusxtest.EmitPropertiesChanged(conn, mpris2.Path, c); err != nil {
		t.Fatal(err)
	}
}

func TestTheDescriptorsOfEverySignalTheServiceReadsAreClosed(t *testing.T) {
	bus := dbustest.Start(t)
	vlc := startFakePlayer(t, bus, mpris2.BusNamePrefix+"vlc", "First", "Paused")
	svc, err := New(bus.Conn(t), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	pipe := dbustest.NewPipe(t)

	stranger := bus.Conn(t)
	emitChanged(t, stranger, changedWith(mpris2.PlayerInterface, pipe.Write))
	if err := stranger.BusObject().Call("org.freedesktop.DBus.GetId", 0).Err; err != nil {
		t.Fatal(err)
	}
	emitChanged(t, vlc.Conn, changedWith("org.example.Other", pipe.Write))
	emitChanged(t, vlc.Conn, changedWith(mpris2.PlayerInterface, pipe.Write))
	vlc.Set("PlaybackStatus", "Playing")
	waittest.Until(t, func() bool {
		p, _ := svc.Active()
		return p.State == StatePlaying
	}, "the change behind the descriptors")
	pipe.RequireEveryCopyClosed(t)
}

type stalledPlayer struct {
	entered chan struct{}
	release chan struct{}
}

func (p stalledPlayer) GetAll(string) (map[string]dbus.Variant, *dbus.Error) {
	select {
	case p.entered <- struct{}{}:
	default:
	}
	<-p.release
	return nil, dbusx.Failed("stalled")
}

var markerTick = dbusx.NewSignal[struct{}]("org.example.Marker", "Tick")

func TestCloseClosesTheDescriptorsOfTheSignalsItNeverRead(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	svc, err := New(conn, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	stalled := stalledPlayer{entered: make(chan struct{}, 1), release: make(chan struct{})}
	slow := bus.Conn(t)
	if err := slow.Export(stalled, mpris2.Path, dbusx.PropertiesInterface); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { close(stalled.release) })
	if reply, err := slow.RequestName(mpris2.BusNamePrefix+"stalled", dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("request the stalled player's name: %v %v", reply, err)
	}
	waittest.For(t, stalled.entered, "the service to read the stalled player")

	const markerName = "org.example.Marker"
	if reply, err := slow.RequestName(markerName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("request %s: %v %v", markerName, reply, err)
	}
	ticked := make(chan struct{}, 1)
	marker, err := dbusx.WatchSignals(t.Context(), conn, dbusx.FromOwner(markerName), func(err error) { t.Errorf("the marker watch failed: %v", err) },
		dbusx.On(markerTick, "/", func(struct{}, dbus.Sequence) error {
			ticked <- struct{}{}
			return nil
		}))
	if err != nil {
		t.Fatal(err)
	}
	pipe := dbustest.NewPipe(t)
	for range 8 {
		emitChanged(t, slow, changedWith(mpris2.PlayerInterface, pipe.Write))
	}
	if err := markerTick.Emit(slow, "/", struct{}{}); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, ticked, "the Tick behind the descriptors, by which the connection has handed the service all of them")

	if err := svc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := marker.Stop(); err != nil {
		t.Fatalf("stop the marker watch: %v", err)
	}
	pipe.RequireEveryCopyClosed(t)
}
