package groups

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/power/powerbus"
)

func TestThePowerToolsSayLysPowerOrItsPolicyIsMissing(t *testing.T) {
	bus := dbustest.Start(t)
	power := NewRealPower(bus.Conn(t), nil)
	ctx := t.Context()
	calls := map[string]func() error{
		"ActiveProfile":  func() error { _, err := power.ActiveProfile(ctx); return err },
		"SetProfile":     func() error { return power.SetProfile(ctx, "balanced") },
		"ChargeState":    func() error { _, err := power.ChargeState(ctx); return err },
		"SetChargeLimit": func() error { return power.SetChargeLimit(ctx, 90) },
		"ChargeFull":     func() error { return power.ChargeFull(ctx) },
		"SleepReports":   func() error { _, err := power.SleepReports(ctx); return err },
	}
	fail := func(want error) {
		t.Helper()
		for name, call := range calls {
			if err := call(); !errors.Is(err, want) {
				t.Errorf("%s = %v, want %v", name, err, want)
			}
		}
	}
	fail(dbusx.ErrNotRunning)
	dbusxtest.Own(t, bus.Conn(t), powerbus.Name)
	fail(dbusx.ErrUnavailable)
}
