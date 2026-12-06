package portal

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/waittest"
)

const cameraLockdown = "disable-camera"

func TestALockdownChangeThatCannotBeAnnouncedIsReported(t *testing.T) {
	cfg := config.Load(t.TempDir(), config.DiscardDiagnostics)
	conn := dbustest.Start(t).Conn(t)
	failed := make(chan error, 1)
	stop := lockdown{cfg}.watch(dbusx.OrderPropertyChanges(conn, func(err error) { failed <- err }))
	t.Cleanup(stop)
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cfg.SetByPath("portal.lockdown."+cameraLockdown, true); err != nil {
		t.Fatal(err)
	}
	if err := waittest.For(t, failed, "the failed announcement"); !strings.Contains(err.Error(), LockdownIface) {
		t.Fatalf("the announcement failed with %v, want it to name %s", err, LockdownIface)
	}
}

// A read that took the camera lockdown before it was turned on is
// answered before the change is announced, so the frontend never caches
// the older value after the newer one.
func TestALockdownReadOfTheOlderValueIsAnsweredBeforeItsChangeIsAnnounced(t *testing.T) {
	cfg := config.Load(t.TempDir(), config.DiscardDiagnostics)
	bus := dbustest.Start(t)
	server := bus.Conn(t)
	changes := dbusx.OrderPropertyChanges(server, logutil.Logged("lockdown"))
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
