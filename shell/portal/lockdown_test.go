package portal

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const cameraLockdown = "disable-camera"

// A read that took the camera lockdown before it was turned on is
// answered before the change is announced, so the frontend never caches
// the older value after the newer one.
func TestALockdownReadOfTheOlderValueIsAnsweredBeforeItsChangeIsAnnounced(t *testing.T) {
	cfg := config.Load(t.TempDir(), config.DiscardDiagnostics)
	bus := dbustest.Start(t)
	l := newLockdown(cfg)
	wire, held := dbusxtest.ExportHolding(t, bus, bus.Conn(t), ObjectPath, l.iface(), cameraLockdown, func(conn *dbus.Conn, iface dbusx.Interface) (func(), error) {
		return dbusx.Export(conn, ObjectPath, iface)
	})
	t.Cleanup(l.watch())
	wire.RequireReadAnsweredFirst(t, held, LockdownIface,
		func() error { return cfg.SetByPath("portal.lockdown."+cameraLockdown, true) },
		func() bool { return cfg.Config().Portal.Lockdown.DisableCamera },
		false, true)
}
