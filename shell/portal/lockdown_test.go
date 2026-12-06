package portal

import (
	"bytes"
	"log"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

const cameraLockdown = "disable-camera"

func TestALockdownChangeThatCannotBeAnnouncedIsLogged(t *testing.T) {
	cfg := config.Load(t.TempDir(), config.DiscardDiagnostics)
	conn := dbustest.Start(t).Conn(t)
	stop := lockdown{cfg}.watch(dbusx.OrderPropertyChanges(conn))
	t.Cleanup(stop)
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	if err := cfg.SetByPath("portal.lockdown."+cameraLockdown, true); err != nil {
		t.Fatal(err)
	}
	if got := logged.String(); !strings.Contains(got, "lockdown: announce [disable-camera]") {
		t.Fatalf("logged %q, want the failed announcement", got)
	}
}

// A read that took the camera lockdown before it was turned on is
// answered before the change is announced, so the frontend never caches
// the older value after the newer one.
func TestALockdownReadOfTheOlderValueIsAnsweredBeforeItsChangeIsAnnounced(t *testing.T) {
	cfg := config.Load(t.TempDir(), config.DiscardDiagnostics)
	bus := dbustest.Start(t)
	server := bus.Conn(t)
	changes := dbusx.OrderPropertyChanges(server)
	l := lockdown{cfg}
	exported := l.iface()
	camera := exported.Properties[cameraLockdown]
	reading, release := make(chan struct{}), make(chan struct{})
	var held atomic.Bool
	exported.Properties[cameraLockdown] = func() any {
		v := camera()
		if held.CompareAndSwap(false, true) {
			close(reading)
			<-release
		}
		return v
	}
	if _, err := dbusx.Export(server, ObjectPath, exported); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.watch(changes))
	wire := dbusxtest.DialWire(t, bus, server.Names()[0], ObjectPath, cameraLockdown)
	read := wire.Conn.Object(server.Names()[0], ObjectPath).Go(dbusx.PropertiesInterface+".Get", 0, make(chan *dbus.Call, 1), LockdownIface, cameraLockdown)
	waittest.For(t, reading, "the read to take the older value")
	set := make(chan error, 1)
	go func() { set <- cfg.SetByPath("portal.lockdown."+cameraLockdown, true) }()
	waittest.Until(t, func() bool { return cfg.Config().Portal.Lockdown.DisableCamera }, "the camera lockdown to turn on")
	close(release)
	if done := waittest.For(t, read.Done, "the read's reply"); done.Err != nil {
		t.Fatalf("read: %v", done.Err)
	}
	if err := waittest.For(t, set, "the config change"); err != nil {
		t.Fatal(err)
	}
	wire.Require(t, "reply false", "signal true")
}
