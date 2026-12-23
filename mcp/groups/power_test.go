package groups

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/logind/logindtest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

func TestThePowerToolsSayLysPowerOrItsPolicyIsMissing(t *testing.T) {
	bus := dbustest.Start(t)
	power := NewRealPower(nil, bus.Conn(t), nil)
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

// lockScreen answers a lock with err.
type lockScreen struct {
	shellipc.Shell

	err error
}

func (l lockScreen) Lock(context.Context) error { return l.err }

// power.lock answers that the session is locked only when lys-shell says so,
// and never through logind's Lock, whose signal nobody may answer.
func TestPowerLockAnswersWhatTheShellSays(t *testing.T) {
	refusal := dbusx.ErrRefused.Errorf("locking is disabled")
	for name, tc := range map[string]struct {
		shell shellipc.Shell
		want  error
		says  string
	}{
		"locked":          {shell: lockScreen{}},
		"refused":         {shell: lockScreen{err: refusal}, want: dbusx.ErrRefused, says: "locking is disabled"},
		"without a shell": {want: dbusx.ErrNotRunning, says: "the session is not locked"},
	} {
		t.Run(name, func(t *testing.T) {
			system := logindtest.Start(t, logindtest.Config{Display: "2"})
			session := dbustest.Start(t)
			if tc.shell != nil {
				shellbustest.Serve(t, session.Conn(t), shellipc.NewDaemon(tc.shell).Export)
			}
			reg := mcp.NewRegistry([]mcp.Group{NewPowerGroup(NewRealPower(session.Conn(t), system.Bus.Conn(t), wmclient.New("")))}, mcp.DefaultSettings(), nil, nil)
			_, _, err := reg.Call(mcp.WithPolicy(t.Context(), mcp.Policy{Settings: mcp.DefaultSettings()}), "power.lock", nil)
			if !errors.Is(err, tc.want) || (err != nil && !strings.Contains(err.Error(), tc.says)) {
				t.Errorf("power.lock = %v, want %v saying %q", err, tc.want, tc.says)
			}
			if got := system.Events.Load(); len(got) != 0 {
				t.Errorf("logind was asked for %v", got)
			}
		})
	}
}
