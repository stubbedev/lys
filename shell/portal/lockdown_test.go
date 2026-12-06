package portal

import (
	"bytes"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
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
	held := dbusxtest.Hold(exported.Properties[cameraLockdown])
	exported.Properties[cameraLockdown] = held.Get
	if _, err := dbusx.Export(server, ObjectPath, exported); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.watch(changes))
	wire := dbusxtest.DialWire(t, bus, server.Names()[0], ObjectPath, cameraLockdown)
	wire.RequireReadAnsweredFirst(t, held, LockdownIface,
		func() error { return cfg.SetByPath("portal.lockdown."+cameraLockdown, true) },
		func() bool { return cfg.Config().Portal.Lockdown.DisableCamera },
		false, true)
}
