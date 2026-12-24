package search

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/pango"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
)

// System offers the session commands, running what the power menu's
// buttons run, and Switch User beside Lock. Those that end what you are
// doing ask first: a fuzzy search and an Enter should not be enough to
// reboot.
type System struct {
	env   Env
	power config.PowerConfig
	// switchUser hands the seat to the display manager's greeter,
	// leaving this session running, locked; nil offers no Switch User.
	switchUser func(ctx context.Context) error
}

// NewSystem builds it over the power configuration, switching users
// through switchUser (nil: none).
func NewSystem(env Env, power config.PowerConfig, switchUser func(ctx context.Context) error) *System {
	return &System{env: env, power: power, switchUser: switchUser}
}

// switchUserRow is Switch User's data.
type switchUserRow struct{}

// switchUserIconName leads Switch User.
const switchUserIconName = symbolic.CircleUserRound

// Spec implements Provider.
func (*System) Spec() Spec { return Spec{Section: SectionCommands, MinQuery: 2} }

type systemCommand struct {
	id, titleKey, keywords, icon string
	command                      config.PowerCommand
	shown                        bool
	confirm                      bool
}

func (s *System) commands() []systemCommand {
	p := s.power
	return []systemCommand{
		{rowid.SystemLock, "launcher-system-lock", "screen secure away", symbolic.Lock, p.LockCommand, p.ShowLock, false},
		{rowid.SystemSuspend, "launcher-system-suspend", "sleep standby", symbolic.Moon, p.SuspendCommand, p.ShowSuspend, false},
		{rowid.SystemLogout, "launcher-system-logout", "sign out exit session", symbolic.LogOut, p.LogoutCommand, p.ShowLogout, true},
		{rowid.SystemReboot, "launcher-system-reboot", "restart", symbolic.RotateCcw, p.RebootCommand, p.ShowReboot, true},
		{rowid.SystemShutdown, "launcher-system-shutdown", "power off poweroff halt", symbolic.Power, p.ShutdownCommand, p.ShowShutdown, true},
	}
}

// Load implements Provider.
func (s *System) Load(_ context.Context, publish func([]Entry)) {
	var entries []Entry
	for _, c := range s.commands() {
		if !c.shown || c.command.IsNone() {
			continue
		}
		entries = append(entries, Entry{
			ID: c.id, Learn: c.id, Title: shelllocale.T(c.titleKey), Keywords: c.keywords,
			Icon: launcher.IconName(c.icon), Data: c,
		})
	}
	if s.switchUser != nil {
		at := slices.IndexFunc(entries, func(e Entry) bool { return e.ID == rowid.SystemLock }) + 1
		entries = slices.Insert(entries, at, Entry{
			ID: rowid.SystemSwitchUser, Learn: rowid.SystemSwitchUser, Title: shelllocale.T("launcher-system-switch-user"),
			Keywords: "switch user account login other greeter", Icon: launcher.IconName(switchUserIconName), Data: switchUserRow{},
		})
	}
	publish(entries)
}

// Actions implements Provider.
func (s *System) Actions(e Entry) []Action {
	if _, ok := e.Data.(switchUserRow); ok {
		return []Action{{Title: e.Title, Icon: switchUserIconName, Run: func(ctx context.Context) Outcome {
			if err := s.switchUser(ctx); err != nil {
				return failed(e.Title, err)
			}
			return Close{}
		}}}
	}
	c, ok := e.Data.(systemCommand)
	if !ok {
		return nil
	}
	run := Action{Title: e.Title, Icon: c.icon, Run: func(ctx context.Context) Outcome {
		return s.run(ctx, e.Title, c.command)
	}}
	if !c.confirm {
		return []Action{run}
	}
	return []Action{confirmed(run)}
}

// errNoPowerRunner is a built-in asked of a launcher that has no way to
// run one.
var errNoPowerRunner = errors.New("no runner for the session's built-in actions")

// run runs cmd: a user's command line through the shell, a built-in in
// process, whose failure the panel says.
func (s *System) run(ctx context.Context, title string, cmd config.PowerCommand) Outcome {
	if line, ok := cmd.Shell(); ok {
		s.env.SpawnShell(line)
		return Close{}
	}
	b, ok := cmd.Builtin()
	if !ok {
		return Close{}
	}
	if s.env.RunPower == nil {
		return failed(title, errNoPowerRunner)
	}
	if err := s.env.RunPower(ctx, b); err != nil {
		return failed(title, err)
	}
	return Close{}
}

// confirmed is run behind a level that asks first.
func confirmed(run Action) Action {
	return Action{Title: run.Title, Icon: run.Icon, Run: func(context.Context) Outcome {
		return Push{Level: &Level{
			Title:     run.Title,
			Message:   pango.Escape(shelllocale.T("launcher-system-confirm", i18n.Str("what", run.Title))),
			Providers: []Provider{&fixedProvider{entries: []Entry{{ID: "confirm", Title: run.Title, Icon: launcher.IconName(run.Icon), Data: run}}}},
		}}
	}}
}

// fixedProvider offers rows whose Data is the Action to run: a flat list
// settled before it opens.
type fixedProvider struct{ entries []Entry }

func (*fixedProvider) Spec() Spec { return Spec{Section: SectionNone} }

func (*fixedProvider) Immediate() {}

func (p *fixedProvider) Load(_ context.Context, publish func([]Entry)) { publish(p.entries) }

func (*fixedProvider) Actions(e Entry) []Action {
	a, ok := e.Data.(Action)
	if !ok {
		return nil
	}
	return []Action{a}
}

// SettingsPages asks lys-settings for its pages for a session, and says
// once in it that lys-settings is missing, which every opening of the
// launcher would otherwise repeat.
type SettingsPages struct {
	list    func(context.Context) ([]settingspage.Page, error)
	missing sync.Once
}

// NewSettingsPages lists the session's pages through list.
func NewSettingsPages(list func(context.Context) ([]settingspage.Page, error)) *SettingsPages {
	return &SettingsPages{list: list}
}

// Settings offers lys-settings' pages.
type Settings struct {
	env   Env
	pages *SettingsPages
}

// NewSettings offers pages.
func NewSettings(env Env, pages *SettingsPages) *Settings {
	return &Settings{env: env, pages: pages}
}

// Spec implements Provider.
func (*Settings) Spec() Spec { return Spec{Section: SectionSettings, MinQuery: 2} }

// Whole implements Whole.
func (*Settings) Whole() {}

// Load implements Provider.
func (s *Settings) Load(ctx context.Context, publish func([]Entry)) {
	pages, err := s.pages.list(ctx)
	switch {
	case errors.Is(err, settingspage.ErrNotInstalled):
		s.pages.missing.Do(func() { log.Printf("launcher: no settings pages to offer: %v", err) })
		return
	case err != nil:
		log.Printf("launcher: no settings pages to offer: %v", err)
		return
	}
	count := len(pages)
	for _, p := range pages {
		count += len(p.Settings)
	}
	entries := make([]Entry, 0, count)
	pageSubtitle := shelllocale.T("launcher-settings-subtitle")
	for _, p := range pages {
		id := "settings:" + p.ID
		icon := launcher.IconName(p.Icon)
		entries = append(entries, Entry{ID: id, Learn: id, Title: p.Title, Subtitle: pageSubtitle, Keywords: p.ID, Icon: icon, Data: p})
		subtitle := shelllocale.T("launcher-setting-subtitle", i18n.Str("page", p.Title))
		for _, s := range p.Settings {
			id := "setting:" + s.Path
			entries = append(entries, Entry{ID: id, Learn: id, Title: s.Title, Subtitle: subtitle, Keywords: strings.Join(s.Keywords, " "), Icon: icon, Data: s})
		}
	}
	publish(entries)
}

// Actions implements Provider.
func (s *Settings) Actions(e Entry) []Action {
	var argv []string
	switch d := e.Data.(type) {
	case settingspage.Page:
		argv = d.Argv()
	case settingspage.Setting:
		argv = d.Argv()
	default:
		return nil
	}
	return []Action{{Title: shelllocale.T("launcher-action-open"), Icon: symbolic.Open, Run: func(context.Context) Outcome {
		s.env.Spawn(argv)
		return Close{}
	}}}
}
