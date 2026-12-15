package groups

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/profile"
	"github.com/stubbedev/lys/power/sleep"
	"github.com/stubbedev/lys/shell/service/sessionctl"
)

type RealPower struct {
	system  *dbus.Conn
	profile *profile.Client
	charge  *charge.Client
	sleep   *sleep.Client
}

func NewRealPower(system *dbus.Conn) *RealPower {
	r := &RealPower{system: system}
	if system != nil {
		r.profile = profile.NewClient(system)
		r.charge = charge.NewClient(system)
		r.sleep = sleep.NewClient(system)
	}
	return r
}

func (r *RealPower) ActiveProfile(ctx context.Context) (string, error) {
	p, err := r.profile.Active(ctx)
	return string(p), err
}

func (r *RealPower) ListProfiles(ctx context.Context) ([]string, error) {
	all := profile.All()
	out := make([]string, len(all))
	for i, p := range all {
		out[i] = string(p)
	}
	return out, nil
}

func (r *RealPower) SetProfile(ctx context.Context, name string) error {
	p, err := profile.Parse(name)
	if err != nil {
		return err
	}
	return r.profile.SetActive(ctx, p)
}

func (r *RealPower) ChargeState(ctx context.Context) (charge.State, error) {
	return r.charge.State(ctx)
}

func (r *RealPower) SetChargeLimit(ctx context.Context, percent uint8) error {
	l, err := charge.ParseLimit(uint64(percent))
	if err != nil {
		return err
	}
	return r.charge.SetLimit(ctx, l)
}

func (r *RealPower) ChargeFull(ctx context.Context) error {
	return r.charge.ChargeFull(ctx)
}

func (r *RealPower) SleepReports(ctx context.Context) ([]sleep.Report, error) {
	return r.sleep.Sleeps(ctx)
}

func (r *RealPower) PowerAction(ctx context.Context, action string) error {
	system := sessionctl.On(r.system)
	switch action {
	case "lock":
		return sessionctl.Run(ctx, system, config.PowerBuiltinLock, config.SleepActionAuto)
	case "suspend":
		return sessionctl.Run(ctx, system, config.PowerBuiltinSuspend, config.SleepActionAuto)
	case "logout":
		return sessionctl.Logout(ctx, system)
	case "reboot":
		return sessionctl.Run(ctx, system, config.PowerBuiltinReboot, config.SleepActionAuto)
	case "shutdown":
		return sessionctl.Run(ctx, system, config.PowerBuiltinPowerOff, config.SleepActionAuto)
	}
	return fmt.Errorf("unknown power action %q", action)
}

var _ = logind.PowerOff
