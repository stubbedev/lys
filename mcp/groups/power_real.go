package groups

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/power/profile"
	"github.com/stubbedev/lys/power/sleep"
	"github.com/stubbedev/lys/shell/service/sessionctl"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

type RealPower struct {
	shell   *shellipc.Client
	session sessionctl.Session
	profile *profile.Client
	charge  *charge.Client
	sleep   *sleep.Client
}

func NewRealPower(session, system *dbus.Conn, wm *wmclient.Client) *RealPower {
	r := &RealPower{shell: shellipc.NewClient(session), session: sessionctl.Session{System: sessionctl.On(system), WM: wm}}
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

// Lock has the running shell lock the session, and returns once it is
// locked or with why it is not. Without a shell it fails: logind's Lock
// reaches whatever locker there is, but nobody could say that it locked.
func (r *RealPower) Lock(ctx context.Context) error {
	if err := r.shell.Lock(ctx); err != nil {
		return fmt.Errorf("the session is not locked: %w", err)
	}
	return nil
}

func (r *RealPower) Suspend(ctx context.Context) error {
	return r.session.Suspend(ctx, logind.AutoSleep)
}

func (r *RealPower) Logout(ctx context.Context) error { return r.session.Logout(ctx) }

func (r *RealPower) Reboot(ctx context.Context) error { return r.session.Reboot(ctx) }

func (r *RealPower) Shutdown(ctx context.Context) error { return r.session.PowerOff(ctx) }
