package search

import (
	"context"
	"strings"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shlex"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
)

// appIcon is an entry's named icon or file.
func appIcon(raw, fallback string) launcher.Icon {
	switch {
	case raw == "":
		return launcher.IconName(fallback)
	case strings.HasPrefix(raw, "/"):
		return launcher.IconFile(raw)
	}
	return launcher.IconName(raw)
}

// appWeight lifts apps over an equal match elsewhere: most searches are
// for an app.
const appWeight = 12

// Apps offers the desktop entries, links included.
type Apps struct {
	env           Env
	dirs, locales []string
	// desktops are the current desktops, which decide the apps shown.
	desktops []string
	focus    FocusCheck
}

// NewApps searches dirs (desktopentry.ApplicationDirs), reading names
// for locales (lib/i18n.Locales at the edge), refusing to launch what
// focus says a Focus session blocks.
func NewApps(env Env, dirs, locales []string, focus FocusCheck) *Apps {
	return &Apps{env: env, dirs: dirs, locales: locales, desktops: desktopentry.CurrentDesktops(xdg.OS), focus: focus}
}

// refusal is what launching app says while a Focus session blocks it.
func (a *Apps) refusal(app *desktopentry.App) Outcome { return a.focus.refusal(app) }

// Spec implements Provider.
func (*Apps) Spec() Spec { return Spec{Section: SectionApps, Weight: appWeight} }

// appData is what a row launches: an app, or a Type=Link's URL.
type appData struct {
	app *desktopentry.App
	url string
}

// Whole implements Whole.
func (*Apps) Whole() {}

// Load implements Provider.
func (a *Apps) Load(_ context.Context, publish func([]Entry)) {
	installed := desktopentry.Installed(a.dirs, a.locales)
	apps, links := installed.Apps, installed.Links
	entries := make([]Entry, 0, len(apps)+len(links))
	for i := range apps {
		app := &apps[i]
		if !app.ShouldShow(a.desktops) {
			continue
		}
		id := rowid.AppEntry + app.ID
		subtitle := app.Comment()
		if subtitle == "" {
			subtitle = app.GenericName()
		}
		var exec string
		if argv, ok := shlex.Split(app.Exec()); ok && len(argv) > 0 {
			exec = argv[0][strings.LastIndexByte(argv[0], '/')+1:]
		}
		entries = append(entries, Entry{
			ID: id, Learn: id, Title: app.DisplayName(), Subtitle: subtitle,
			Keywords: strings.Join(append(app.Keywords(), app.GenericName(), exec), " "),
			Icon:     appIcon(app.Icon(), symbolic.NoApp),
			Data:     appData{app: app},
		})
	}
	for _, l := range links {
		id := "link:" + l.ID
		entries = append(entries, Entry{
			ID: id, Learn: id, Title: l.Name, Subtitle: l.URL, Icon: appIcon(l.Icon, symbolic.Link),
			Data: appData{url: l.URL},
		})
	}
	publish(entries)
}

// start runs app, in the env's terminal when it asks for one.
func (a *Apps) start(app *desktopentry.App) Outcome {
	if refused := a.refusal(app); refused != nil {
		return refused
	}
	if err := app.Launch(launcher.AppContext(a.env.Spawner, a.env.Terminal, "")); err != nil {
		return failed(app.DisplayName(), err)
	}
	return Close{}
}

// startInTerminal runs app, which does not ask for a terminal, in the
// env's terminal.
func (a *Apps) startInTerminal(app *desktopentry.App) Outcome {
	if refused := a.refusal(app); refused != nil {
		return refused
	}
	argv, err := app.ExpandExec(app.Exec())
	if err != nil {
		return failed(app.DisplayName(), err)
	}
	return a.env.inTerminal(app.DisplayName(), argv...)
}

// Actions implements Provider.
func (a *Apps) Actions(e Entry) []Action {
	d, _ := e.Data.(appData)
	if d.app == nil {
		return []Action{
			{Title: shelllocale.T("launcher-action-open"), Icon: symbolic.Open, Run: func(context.Context) Outcome {
				return a.env.open(shelllocale.T("launcher-action-open"), d.url)
			}},
			copyAction(shelllocale.T("launcher-action-copy-url"), d.url),
		}
	}
	app := d.app
	out := []Action{{Title: shelllocale.T("launcher-action-open"), Icon: symbolic.Open, Run: func(context.Context) Outcome {
		return a.start(app)
	}}}
	for _, action := range app.Actions() {
		out = append(out, Action{Title: app.ActionName(action), Icon: symbolic.Play, Run: func(context.Context) Outcome {
			if refused := a.refusal(app); refused != nil {
				return refused
			}
			if err := app.LaunchAction(action, launcher.AppContext(a.env.Spawner, a.env.Terminal, "")); err != nil {
				return failed(app.ActionName(action), err)
			}
			return Close{}
		}})
	}
	if !app.Terminal() {
		out = append(out, Action{Title: shelllocale.T("launcher-action-run-in-terminal"), Icon: symbolic.Terminal, Run: func(context.Context) Outcome {
			return a.startInTerminal(app)
		}})
	}
	return append(out, copyAction(shelllocale.T("launcher-action-copy-name"), app.DisplayName()))
}

// linkAction copies the address that opens a, in lys or from any program.
func linkAction(a link.Address) Action {
	return copyAction(shelllocale.T("launcher-action-copy-link"), a.String())
}

// copyAction copies text and closes.
func copyAction(title, text string) Action {
	return Action{Title: title, Icon: symbolic.Copy, Run: func(context.Context) Outcome { return Copy{Text: text} }}
}
