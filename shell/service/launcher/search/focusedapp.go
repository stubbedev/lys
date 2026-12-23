package search

import (
	"context"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
	"github.com/stubbedev/lys/shell/service/sni"
)

// AppFinder is the installed app whose windows carry appID, false for
// none.
type AppFinder func(appID string) (desktopentry.App, bool)

// InstalledApps finds the entries under dirs (desktopentry.ApplicationDirs)
// by their desktop ids, their names read for locales.
func InstalledApps(dirs, locales []string) AppFinder {
	return func(appID string) (desktopentry.App, bool) {
		apps := desktopentry.FindApps(dirs, desktopentry.FileIDsOf(appID), locales)
		if len(apps) == 0 {
			return desktopentry.App{}, false
		}
		return apps[0], true
	}
}

// FocusedAppDeps is what the focused app's rows are read from: its
// window, its desktop entry, its tray menu (nil reads none) and how its
// actions launch.
type FocusedAppDeps struct {
	Windows modes.WindowBackend
	Find    AppFinder
	Tray    TrayMenus
	Env     Env
}

// FocusedApp offers what the app focused before the panel opened offers:
// its desktop entry's actions, its tray menu and its window's actions,
// suggested before anything is typed and found from two typed letters.
// Each row learns under the app's own key, so what is picked with an app
// in front ranks first the next time it is. The window, the entry and
// the menu are read once, as the panel opens.
type FocusedApp struct {
	d       FocusedAppDeps
	windows *Windows
	tray    *Tray
}

// NewFocusedApp reads the focused app through d.
func NewFocusedApp(d FocusedAppDeps) *FocusedApp {
	f := &FocusedApp{d: d, windows: NewWindows(d.Windows)}
	if d.Tray != nil {
		f.tray = NewTray(d.Tray)
	}
	return f
}

// Spec implements Provider.
func (*FocusedApp) Spec() Spec { return Spec{Section: SectionFocusedApp, MinQuery: 2} }

// Suggests implements Suggester: every row the focused app offers.
func (*FocusedApp) Suggests(*Entry) bool { return true }

// focusedAction is a row's data: the one action it runs.
type focusedAction struct{ action Action }

// focusedApp is the app in front: its id, the name and icon its rows
// carry, and its desktop entry when one is installed.
type focusedApp struct {
	id, name string
	icon     launcher.Icon
	entry    desktopentry.App
	found    bool
}

// Load implements Loader: no rows while no window has the focus or the
// windows cannot be read, which is logged.
func (f *FocusedApp) Load(ctx context.Context, publish func([]Entry)) {
	list, err := f.d.Windows.List(ctx)
	if err != nil {
		logRead(ctx, "the windows", err)
		return
	}
	var win modes.WindowInfo
	focused := false
	for _, w := range list {
		if w.Focused {
			win, focused = w, true
			break
		}
	}
	if !focused || win.Class == "" {
		return
	}
	app := focusedApp{id: win.Class, name: win.Class, icon: launcher.IconName(strings.ToLower(win.Class))}
	if entry, ok := f.d.Find(win.Class); ok {
		app.entry, app.found = entry, true
		app.name, app.icon = entry.DisplayName(), appIcon(entry.Icon(), symbolic.NoApp)
	}
	var entries []Entry
	entries = f.desktopRows(entries, app)
	entries = f.trayRows(ctx, entries, app)
	entries = f.windowRows(entries, app, win)
	publish(entries)
}

// focusedLearn is the frecency key of a row of app's: kind and key name
// it within the app.
func focusedLearn(app focusedApp, kind, key string) string {
	return "focused:" + strings.ToLower(app.id) + ":" + kind + ":" + key
}

// desktopRows appends a row for each action of app's desktop entry.
func (f *FocusedApp) desktopRows(out []Entry, app focusedApp) []Entry {
	if !app.found {
		return out
	}
	entry := app.entry
	for _, action := range entry.Actions() {
		name := entry.ActionName(action)
		run := Action{Title: name, Icon: symbolic.Play, Run: func(context.Context) Outcome {
			if err := entry.LaunchAction(action, launcher.AppContext(f.d.Env.Spawner, f.d.Env.Terminal, "")); err != nil {
				return failed(name, err)
			}
			return Close{}
		}}
		out = append(out, Entry{
			ID: "focused:desktop:" + action, Learn: focusedLearn(app, "desktop", action), Title: name, Subtitle: app.name,
			Icon: app.icon, Data: focusedAction{action: run},
		})
	}
	return out
}

// trayRows appends the entries of the menus of app's tray items, read
// as the tray's own rows are.
func (f *FocusedApp) trayRows(ctx context.Context, out []Entry, app focusedApp) []Entry {
	if f.tray == nil {
		return out
	}
	for _, it := range f.d.Tray.Items() {
		if it.MenuPath == "" || !trayItemOf(it, app) {
			continue
		}
		if err := f.d.Tray.MenuOpening(ctx, it); err != nil {
			logRead(ctx, "the tray menu of "+it.ID, err)
		}
		for _, row := range f.tray.menuRows(ctx, it) {
			row.ID = "focused:" + row.ID
			row.Learn = focusedLearn(app, "tray", row.Title)
			row.Subtitle = app.name
			out = append(out, row)
		}
	}
	return out
}

// trayItemOf reports whether it is app's: its id or its title names the
// app's id, its entry's or the name it goes by.
func trayItemOf(it sni.Item, app focusedApp) bool {
	names := []string{app.id, app.name}
	if app.found {
		names = append(names, app.entry.AppID())
	}
	for _, name := range names {
		if strings.EqualFold(it.ID, name) || strings.EqualFold(it.Title, name) {
			return true
		}
	}
	return false
}

// windowRows appends a row for each action win takes beyond switching
// to it, which it already has.
func (f *FocusedApp) windowRows(out []Entry, app focusedApp, win modes.WindowInfo) []Entry {
	for i, a := range f.windows.offered(win, windowManagement) {
		out = append(out, Entry{
			ID: "focused:window:" + strconv.Itoa(i), Learn: focusedLearn(app, "window", a.Title), Title: a.Title, Subtitle: app.name,
			Icon: launcher.IconName(a.Icon), Data: focusedAction{action: a},
		})
	}
	return out
}

// Actions implements Provider: the row's own action; a tray entry is
// invoked or toggled as the tray's rows are.
func (f *FocusedApp) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case focusedAction:
		return []Action{d.action}
	case trayEntryRow:
		if f.tray != nil {
			return f.tray.Actions(e)
		}
	}
	return nil
}
