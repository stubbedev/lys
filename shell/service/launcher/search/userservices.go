package search

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/userunits"
)

// UserUnits is the session's systemd user manager (*userunits.Client):
// a unit it no longer knows is userunits.ErrUnitGone.
type UserUnits interface {
	Units(ctx context.Context) ([]userunits.Unit, error)
	Start(ctx context.Context, name string) error
	Stop(ctx context.Context, name string) error
	Restart(ctx context.Context, name string) error
}

// failedServiceRank lifts a failed service above the others a query
// matches as well.
const failedServiceRank = 40

var (
	iconService       launcher.Icon = launcher.IconName(symbolic.Server)
	iconServiceFailed launcher.Icon = launcher.IconName(symbolic.Failed)
	iconServicePaused launcher.Icon = launcher.IconName(symbolic.CirclePause)
)

// UserServices offers the session's user services from two typed
// letters, failed ones first and marked, those lys-power paused on
// battery marked too: Restart, Stop or Start, and Show Log. It reads
// them once as the panel opens.
type UserServices struct {
	units UserUnits
	// paused names the user services paused on battery; nil marks none.
	paused func() []string
	env    Env
}

// NewUserServices offers units, marking those paused names, logs shown
// through env.
func NewUserServices(units UserUnits, paused func() []string, env Env) *UserServices {
	return &UserServices{units: units, paused: paused, env: env}
}

// Spec implements Provider.
func (*UserServices) Spec() Spec { return Spec{Section: SectionServices, MinQuery: 2} }

// userService is a service row's data: the unit, and whether lys-power
// paused it.
type userService struct {
	userunits.Unit
	paused bool
}

// Load implements Loader: no rows when the manager cannot be asked,
// which is logged.
func (u *UserServices) Load(ctx context.Context, publish func([]Entry)) {
	units, err := u.units.Units(ctx)
	if err != nil {
		logRead(ctx, "the user services", err)
		return
	}
	var paused []string
	if u.paused != nil {
		paused = u.paused()
	}
	entries := make([]Entry, len(units))
	for i, unit := range units {
		s := userService{Unit: unit, paused: slices.Contains(paused, unit.Name)}
		state, icon, rank := shelllocale.T("launcher-service-state", i18n.Str("active", unit.Active), i18n.Str("sub", unit.Sub)), iconService, 0
		switch {
		case unit.Failed():
			state, icon, rank = shelllocale.T("launcher-service-failed"), iconServiceFailed, failedServiceRank
		case s.paused:
			state, icon = shelllocale.T("launcher-service-paused"), iconServicePaused
		}
		id := "service:" + unit.Name
		entries[i] = Entry{
			ID: id, Learn: id, Title: strings.TrimSuffix(unit.Name, ".service"), Subtitle: i18n.Detail(state, unit.Description),
			Keywords: unit.Name + " service unit systemd daemon " + unit.Active, Icon: icon, Rank: rank, Data: s,
		}
	}
	publish(entries)
}

// Actions implements Provider: Restart and Stop on a running service,
// Start and Restart on one that is not, Restart first on a failed one;
// and Show Log, its journal in the terminal.
func (u *UserServices) Actions(e Entry) []Action {
	s, ok := e.Data.(userService)
	if !ok {
		return nil
	}
	job := func(titleKey, icon string, do func(ctx context.Context, name string) error) Action {
		title := shelllocale.T(titleKey)
		return Action{Title: title, Icon: icon, Run: func(ctx context.Context) Outcome {
			err := do(ctx, s.Name)
			if errors.Is(err, userunits.ErrUnitGone) {
				return Failed{Summary: shelllocale.T("launcher-service-gone", i18n.Str("service", s.Name)), Err: err}
			}
			if err != nil {
				return failed(title, err)
			}
			return Close{}
		}}
	}
	restart := job("launcher-action-restart-service", symbolic.RefreshCw, u.units.Restart)
	start := job("launcher-action-start-service", symbolic.Play, u.units.Start)
	var out []Action
	switch {
	case s.Running():
		out = []Action{restart, job("launcher-action-stop-service", symbolic.Square, u.units.Stop)}
	case s.Failed():
		out = []Action{restart, start}
	default:
		out = []Action{start, restart}
	}
	log := shelllocale.T("launcher-action-show-log")
	return append(out, Action{Title: log, Icon: symbolic.Terminal, Run: func(context.Context) Outcome {
		return u.env.inTerminal(log, journalArgv(s.Name)...)
	}})
}

// journalArgv follows the user unit name's journal, from its last lines.
func journalArgv(name string) []string {
	return []string{"journalctl", "--user", "--unit=" + name, "--lines=200", "--follow"}
}
