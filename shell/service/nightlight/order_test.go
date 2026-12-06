package nightlight

import (
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
)

func TestAnEnabledReadBeforeASwitchIsAnsweredBeforeTheSwitchIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	d := NewDaemon(func(bool) {}, func(int) {})
	wire, held := dbusxtest.ServeHolding(t, bus, conn, d.service(), EnabledProperty, d.serve)
	wire.RequireReadAnsweredFirst(t, held, ServiceName,
		func() error { d.Show(true); return nil },
		d.enabled,
		false, true)
}
