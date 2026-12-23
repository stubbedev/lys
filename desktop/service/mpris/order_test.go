package mpris

import (
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/mpris2"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

// heldPlayer holds its answer to one read of its playback, the held'th.
type heldPlayer struct {
	held int

	mu      sync.Mutex
	status  string
	reads   int
	entered chan struct{}
	again   chan struct{}
	release chan struct{}
}

func (p *heldPlayer) setStatus(status string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status = status
}

func (p *heldPlayer) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	if iface != mpris2.PlayerInterface {
		return map[string]dbus.Variant{"Identity": dbus.MakeVariant("Held player")}, nil
	}
	p.mu.Lock()
	status := p.status
	p.reads++
	reads := p.reads
	p.mu.Unlock()
	switch reads {
	case p.held:
		close(p.entered)
		<-p.release
	case p.held + 1:
		close(p.again)
	}
	return map[string]dbus.Variant{"PlaybackStatus": dbus.MakeVariant(status)}, nil
}

func TestAChangeSentWhileAPlayerIsReadIsNotOvertakenByTheRead(t *testing.T) {
	const player = mpris2.BusNamePrefix + "held"
	t.Run("as it appears", func(t *testing.T) {
		requireChangeOutlastsRead(t, 1, func(*Service) {})
	})
	t.Run("after a control", func(t *testing.T) {
		requireChangeOutlastsRead(t, 2, func(svc *Service) {
			waittest.Until(t, func() bool { return len(svc.Players()) == 1 }, "the player to be tracked")
			var control sync.WaitGroup
			control.Go(func() { svc.reread(player) })
			t.Cleanup(control.Wait)
		})
	})
}

func requireChangeOutlastsRead(t *testing.T, read int, begin func(*Service)) {
	t.Helper()
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	svc, err := New(conn, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })

	held := &heldPlayer{held: read, status: "Paused", entered: make(chan struct{}), again: make(chan struct{}), release: make(chan struct{})}
	player := bus.Conn(t)
	if err := player.Export(held, mpris2.Path, dbusx.PropertiesInterface); err != nil {
		t.Fatal(err)
	}
	released := false
	release := func() {
		if !released {
			released = true
			close(held.release)
		}
	}
	t.Cleanup(release)
	const markerName = "org.example.Marker"
	for _, name := range []string{mpris2.BusNamePrefix + "held", markerName} {
		if reply, err := player.RequestName(name, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
			t.Fatalf("request %s: %v %v", name, reply, err)
		}
	}
	begin(svc)
	waittest.For(t, held.entered, "the service to read the player")

	ticked := make(chan struct{}, 1)
	marker, err := dbusx.WatchSignals(t.Context(), conn, dbusx.FromOwner(markerName), func(err error) { t.Errorf("the marker watch failed: %v", err) },
		dbusx.On(markerTick, "/", func(struct{}, dbus.Sequence) error {
			ticked <- struct{}{}
			return nil
		}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = marker.Stop() })
	held.setStatus("Playing")
	change := dbusx.ChangedProperties{Interface: mpris2.PlayerInterface, Changed: map[string]dbus.Variant{"PlaybackStatus": dbus.MakeVariant("Playing")}, Invalidated: []string{}}
	if err := dbusxtest.EmitPropertiesChanged(player, mpris2.Path, change); err != nil {
		t.Fatal(err)
	}
	if err := markerTick.Emit(player, "/", struct{}{}); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, ticked, "the Tick behind the change, by which the service's connection has read it")
	select {
	case <-held.again:
	case <-time.After(overtakeWindow):
	}
	release()

	waittest.Until(t, func() bool {
		p, ok := svc.Active()
		return ok && p.State == StatePlaying
	}, "the change sent during the read")
}
