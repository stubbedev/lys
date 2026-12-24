package search

import (
	"context"
	"errors"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
	"github.com/stubbedev/lys/shell/service/layouts"
)

// LayoutKeeper saves the layout of lys-wm's workspaces and restores it
// (*layouts.Service).
type LayoutKeeper interface {
	Save(ctx context.Context) (layouts.Saved, error)
	Stored() (bool, error)
	Restore(ctx context.Context) (layouts.Report, error)
}

// layoutCommand is a layout row's data: what it does.
type layoutCommand uint8

const (
	layoutSave layoutCommand = iota
	layoutRestore
)

// layoutRows are how each layout command shows, its title's message, its
// subtitle's and its icon, and what it runs.
var layoutRows = [...]struct {
	title, subtitle, icon string
	run                   func(w *WorkspaceLayouts, ctx context.Context, title string) Outcome
}{
	layoutSave:    {"launcher-layout-save", "launcher-layout-save-subtitle", symbolic.Save, (*WorkspaceLayouts).save},
	layoutRestore: {"launcher-layout-restore", "launcher-layout-restore-subtitle", symbolic.LayoutDashboard, (*WorkspaceLayouts).restore},
}

// WorkspaceLayouts offers, from two typed letters, Save Layout and,
// while a layout is saved, Restore Layout: each says in the footer what
// it did, a restore what it placed, launched and moved and what it left
// out. Whether a layout is saved is read once as the panel opens.
type WorkspaceLayouts struct {
	keeper LayoutKeeper
	find   AppFinder
}

// NewWorkspaceLayouts saves and restores through keeper, naming the apps
// a restore launched or left out by the entries find finds.
func NewWorkspaceLayouts(keeper LayoutKeeper, find AppFinder) *WorkspaceLayouts {
	return &WorkspaceLayouts{keeper: keeper, find: find}
}

// Spec implements Provider.
func (*WorkspaceLayouts) Spec() Spec { return Spec{Section: SectionPositions, MinQuery: 2} }

// Load implements Loader: Save Layout, and Restore Layout while a layout
// is saved; a saved layout that cannot be read is logged and offers no
// restore.
func (w *WorkspaceLayouts) Load(ctx context.Context, publish func([]Entry)) {
	entries := []Entry{layoutEntry(layoutSave)}
	stored, err := w.keeper.Stored()
	if err != nil {
		logRead(ctx, "the saved layout", err)
	}
	if stored {
		entries = append(entries, layoutEntry(layoutRestore))
	}
	publish(entries)
}

func layoutEntry(c layoutCommand) Entry {
	row := layoutRows[c]
	key := "layout:" + row.title
	return Entry{
		ID: key, Learn: key, Title: shelllocale.T(row.title), Subtitle: shelllocale.T(row.subtitle), Keywords: shelllocale.T("launcher-layout-keywords"),
		Icon: launcher.IconName(row.icon), Data: c,
	}
}

// Actions implements Provider.
func (w *WorkspaceLayouts) Actions(e Entry) []Action {
	c, ok := e.Data.(layoutCommand)
	if !ok {
		return nil
	}
	row := layoutRows[c]
	return []Action{{Title: e.Title, Icon: row.icon, Run: func(ctx context.Context) Outcome { return row.run(w, ctx, e.Title) }}}
}

func (w *WorkspaceLayouts) save(ctx context.Context, title string) Outcome {
	saved, err := w.keeper.Save(ctx)
	if errors.Is(err, layouts.ErrNothingToSave) {
		return Failed{Summary: shelllocale.T("launcher-layout-nothing-to-save"), Err: err}
	}
	if err != nil {
		return failed(title, err)
	}
	parts := []string{shelllocale.T("launcher-layout-saved", i18n.Int("windows", int64(saved.Windows)), i18n.Int("workspaces", int64(saved.Workspaces)))}
	if saved.Unnamed > 0 {
		parts = append(parts, shelllocale.T("launcher-layout-unnamed", i18n.Int("windows", int64(saved.Unnamed))))
	}
	return Stay{Message: i18n.Detail(parts...)}
}

func (w *WorkspaceLayouts) restore(ctx context.Context, title string) Outcome {
	report, err := w.keeper.Restore(ctx)
	if err != nil {
		return Failed{Summary: i18n.Detail(append([]string{restoreFailure(title, err)}, w.reportParts(report)...)...), Err: err}
	}
	parts := w.reportParts(report)
	if len(parts) == 0 {
		parts = []string{shelllocale.T("launcher-layout-placed", i18n.Int("windows", 0))}
	}
	says := i18n.Detail(parts...)
	if !report.Complete() {
		return Failed{Summary: says, Err: reportErr(report)}
	}
	return Stay{Message: says}
}

// restoreFailure is what a restore that could not run says, in the
// launcher's words.
func restoreFailure(title string, err error) string {
	switch {
	case errors.Is(err, layouts.ErrNoLayout):
		return shelllocale.T("launcher-layout-none")
	case errors.Is(err, layouts.ErrInvalidDocument), errors.Is(err, layouts.ErrUnsupportedVersion):
		return shelllocale.T("launcher-layout-unreadable")
	case errors.Is(err, layouts.ErrNoOutput):
		return shelllocale.T("launcher-layout-no-output")
	case errors.Is(err, layouts.ErrWMGone):
		return shelllocale.T("launcher-layout-wm-gone")
	}
	return modes.RanFailed(title, err)
}

// reportParts says what a restore did, in order: the windows it placed,
// the apps it launched, the outputs whose workspaces it moved, and the
// apps and workspaces it left out; nothing for a restore that did
// nothing.
func (w *WorkspaceLayouts) reportParts(r layouts.Report) []string {
	var parts []string
	if r.Placed > 0 {
		parts = append(parts, shelllocale.T("launcher-layout-placed", i18n.Int("windows", int64(r.Placed))))
	}
	if len(r.Launched) > 0 {
		names := make([]string, len(r.Launched))
		for i, app := range r.Launched {
			names[i] = w.appName(app)
		}
		parts = append(parts, shelllocale.T("launcher-layout-launched", i18n.Str("apps", strings.Join(names, ", "))))
	}
	for _, m := range r.Moves {
		parts = append(parts, shelllocale.T("launcher-layout-moved", i18n.Int("workspaces", int64(len(m.Workspaces))), i18n.Str("from", m.From), i18n.Str("to", m.To)))
	}
	for _, a := range r.Apps {
		parts = append(parts, w.leftOut(a))
	}
	for _, ws := range r.Workspaces {
		parts = append(parts, shelllocale.T("launcher-layout-workspace-refused", i18n.Int("workspace", int64(ws.Workspace))))
	}
	return parts
}

// leftOut says why a restore left an app's windows out.
func (w *WorkspaceLayouts) leftOut(a *layouts.AppError) string {
	app, windows := i18n.Str("app", w.appName(a.AppID)), i18n.Int("windows", int64(a.Missing))
	switch {
	case errors.Is(a.Err, layouts.ErrNoDesktopEntry):
		return shelllocale.T("launcher-layout-app-not-installed", app)
	case errors.Is(a.Err, layouts.ErrAppNeverOpened):
		return shelllocale.T("launcher-layout-app-late", app, windows)
	}
	return shelllocale.T("launcher-layout-app-left-out", app, windows)
}

// appName is the name of the app appID names: its desktop entry's, else
// the app id itself, which is all lys-wm recorded of it.
func (w *WorkspaceLayouts) appName(appID string) string {
	if app, ok := w.find(appID); ok {
		return app.DisplayName()
	}
	return appID
}

// reportErr is what a restore left out, for the log.
func reportErr(r layouts.Report) error {
	errs := make([]error, 0, len(r.Apps)+len(r.Workspaces))
	for _, a := range r.Apps {
		errs = append(errs, a)
	}
	for _, ws := range r.Workspaces {
		errs = append(errs, ws)
	}
	return errors.Join(errs...)
}
