package search

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/layouts"
)

// fakeKeeper is a saved layout: stored and storedErr answer Stored,
// saved and saveErr Save, report and restoreErr Restore, which counts
// its calls.
type fakeKeeper struct {
	stored     bool
	storedErr  error
	saved      layouts.Saved
	saveErr    error
	report     layouts.Report
	restoreErr error
	restores   int
}

func (f *fakeKeeper) Save(context.Context) (layouts.Saved, error) { return f.saved, f.saveErr }

func (f *fakeKeeper) Stored() (bool, error) { return f.stored, f.storedErr }

func (f *fakeKeeper) Restore(context.Context) (layouts.Report, error) {
	f.restores++
	return f.report, f.restoreErr
}

// noApps finds no installed app.
func noApps(string) (desktopentry.App, bool) { return desktopentry.App{}, false }

func layoutTitles(t *testing.T, k *fakeKeeper) []string {
	t.Helper()
	return answerTitles(loaded(t, NewWorkspaceLayouts(k, noApps)))
}

func TestRestoreLayoutIsOfferedOnlyWhileALayoutIsSaved(t *testing.T) {
	save, restore := shelllocale.T("launcher-layout-save"), shelllocale.T("launcher-layout-restore")
	if got := layoutTitles(t, &fakeKeeper{stored: true}); !slices.Equal(got, []string{save, restore}) {
		t.Errorf("with a layout saved rows %q, want Save and Restore", got)
	}
	if got := layoutTitles(t, &fakeKeeper{}); !slices.Equal(got, []string{save}) {
		t.Errorf("with none saved rows %q, want Save alone", got)
	}
	if got := layoutTitles(t, &fakeKeeper{storedErr: errors.New("read the saved layout: not valid")}); !slices.Equal(got, []string{save}) {
		t.Errorf("with a saved layout that cannot be read rows %q, want Save alone", got)
	}
}

func runLayout(t *testing.T, k *fakeKeeper, row int) Outcome {
	t.Helper()
	k.stored = true
	chat := chatApp(t)
	p := NewWorkspaceLayouts(k, func(appID string) (desktopentry.App, bool) { return chat, appID == "chat" })
	return p.Actions(loaded(t, p)[row])[0].Run(context.Background())
}

func TestSaveLayoutSaysWhatItSaved(t *testing.T) {
	o, ok := runLayout(t, &fakeKeeper{saved: layouts.Saved{Workspaces: 2, Windows: 3}}, 0).(Stay)
	if want := shelllocale.T("launcher-layout-saved", i18n.Int("windows", 3), i18n.Int("workspaces", 2)); !ok || o.Message != want {
		t.Errorf("Save gave %#v, want it to say %q", o, want)
	}
	o, _ = runLayout(t, &fakeKeeper{saved: layouts.Saved{Workspaces: 1, Windows: 1, Unnamed: 2}}, 0).(Stay)
	if want := shelllocale.T("launcher-layout-unnamed", i18n.Int("windows", 2)); !strings.HasSuffix(o.Message, want) {
		t.Errorf("Save leaving windows out said %q, want it to end with %q", o.Message, want)
	}
}

func TestSaveLayoutSaysWhyNothingWasSaved(t *testing.T) {
	f, ok := runLayout(t, &fakeKeeper{saveErr: layouts.ErrNothingToSave}, 0).(Failed)
	if !ok || f.Summary != shelllocale.T("launcher-layout-nothing-to-save") || !errors.Is(f.Err, layouts.ErrNothingToSave) {
		t.Errorf("Save with nothing to save gave %#v", f)
	}
	gone := errors.New("dial lys-wm: connection refused")
	f, ok = runLayout(t, &fakeKeeper{saveErr: gone}, 0).(Failed)
	if !ok || strings.Contains(f.Summary, "connection refused") || !errors.Is(f.Err, gone) {
		t.Errorf("Save failing gave %#v, want a summary in the launcher's words and the error for the log", f)
	}
}

func TestRestoreLayoutSaysWhatItPlacedLaunchedAndMoved(t *testing.T) {
	k := &fakeKeeper{report: layouts.Report{
		Placed: 4, Launched: []string{"chat", "foot"},
		Moves: []layouts.OutputMove{{From: "DP-2", To: "eDP-1", Workspaces: []int{3, 4}}},
	}}
	o, ok := runLayout(t, k, 1).(Stay)
	want := i18n.Detail(
		shelllocale.T("launcher-layout-placed", i18n.Int("windows", 4)),
		shelllocale.T("launcher-layout-launched", i18n.Str("apps", "Chat, foot")),
		shelllocale.T("launcher-layout-moved", i18n.Int("workspaces", 2), i18n.Str("from", "DP-2"), i18n.Str("to", "eDP-1")),
	)
	if !ok || o.Message != want || k.restores != 1 {
		t.Errorf("Restore gave %#v after %d restores, want it to say %q", o, k.restores, want)
	}
	o, ok = runLayout(t, &fakeKeeper{}, 1).(Stay)
	if want := shelllocale.T("launcher-layout-placed", i18n.Int("windows", 0)); !ok || o.Message != want {
		t.Errorf("a restore with nothing to do gave %#v, want it to say %q", o, want)
	}
}

func TestRestoreLayoutSaysWhatItLeftOut(t *testing.T) {
	late := &layouts.AppError{AppID: "chat", Missing: 2, Err: layouts.ErrAppNeverOpened}
	missing := &layouts.AppError{AppID: "gone.app", Missing: 1, Err: fmt.Errorf("launch gone.app: %w for gone.app", layouts.ErrNoDesktopEntry)}
	refused := &layouts.WorkspaceError{Workspace: 5, Err: errors.New("lys-wm: no such window")}
	k := &fakeKeeper{report: layouts.Report{Placed: 1, Launched: []string{"chat"}, Apps: []*layouts.AppError{late, missing}, Workspaces: []*layouts.WorkspaceError{refused}}}
	f, ok := runLayout(t, k, 1).(Failed)
	want := i18n.Detail(
		shelllocale.T("launcher-layout-placed", i18n.Int("windows", 1)),
		shelllocale.T("launcher-layout-launched", i18n.Str("apps", "Chat")),
		shelllocale.T("launcher-layout-app-late", i18n.Str("app", "Chat"), i18n.Int("windows", 2)),
		shelllocale.T("launcher-layout-app-not-installed", i18n.Str("app", "gone.app")),
		shelllocale.T("launcher-layout-workspace-refused", i18n.Int("workspace", 5)),
	)
	if !ok || f.Summary != want {
		t.Fatalf("an incomplete restore gave %#v, want it to say %q", f, want)
	}
	if !errors.Is(f.Err, layouts.ErrAppNeverOpened) || !errors.Is(f.Err, layouts.ErrNoDesktopEntry) || !errors.Is(f.Err, refused.Err) {
		t.Errorf("the log gets %v, want every app and workspace left out", f.Err)
	}
	if strings.Contains(f.Summary, "no such window") {
		t.Errorf("the summary %q carries an error's text", f.Summary)
	}
}

func TestRestoreLayoutThatCannotRunSaysWhy(t *testing.T) {
	for err, want := range map[error]string{
		fmt.Errorf("%w: layout.json does not exist", layouts.ErrNoLayout):         shelllocale.T("launcher-layout-none"),
		fmt.Errorf("read the saved layout: %w: bad", layouts.ErrInvalidDocument):  shelllocale.T("launcher-layout-unreadable"),
		fmt.Errorf("read the saved layout: %w: 9", layouts.ErrUnsupportedVersion): shelllocale.T("launcher-layout-unreadable"),
		fmt.Errorf("restore the layout: %w", layouts.ErrNoOutput):                 shelllocale.T("launcher-layout-no-output"),
		errors.New("restore the layout: dial lys-wm: connection refused"):         shelllocale.T("launcher-failed", i18n.Str("what", shelllocale.T("launcher-layout-restore"))),
	} {
		f, ok := runLayout(t, &fakeKeeper{restoreErr: err}, 1).(Failed)
		if !ok || f.Summary != want || !errors.Is(f.Err, err) {
			t.Errorf("a restore failing with %v gave %#v, want %q", err, f, want)
		}
	}
	gone := fmt.Errorf("restore the layout: %w", layouts.ErrWMGone)
	k := &fakeKeeper{restoreErr: gone, report: layouts.Report{Placed: 2, Apps: []*layouts.AppError{{AppID: "foot", Missing: 1, Err: layouts.ErrWMGone}}}}
	f, _ := runLayout(t, k, 1).(Failed)
	want := i18n.Detail(
		shelllocale.T("launcher-layout-wm-gone"),
		shelllocale.T("launcher-layout-placed", i18n.Int("windows", 2)),
		shelllocale.T("launcher-layout-app-left-out", i18n.Str("app", "foot"), i18n.Int("windows", 1)),
	)
	if f.Summary != want {
		t.Errorf("a restore cut short said %q, want %q", f.Summary, want)
	}
}

func TestLayoutsAreOfferedOnlyWithAKeeperAndThePositionsSource(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchWindowPositions}
	if root := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: noEnv, Now: time.Now}, t.TempDir()); len(root.Providers) != 0 {
		t.Errorf("without a keeper %d providers", len(root.Providers))
	}
	with := Deps{Getenv: noEnv, Now: time.Now, LayoutKeeper: &fakeKeeper{}}
	root := NewRoot(cfg, config.DefaultsPower(), with, t.TempDir())
	if len(root.Providers) != 1 {
		t.Fatalf("with a keeper %d providers, want the layouts", len(root.Providers))
	}
	if _, ok := root.Providers[0].(*WorkspaceLayouts); !ok {
		t.Errorf("with a keeper the provider is %T", root.Providers[0])
	}
	cfg.Providers = []config.LauncherSearchProvider{config.SearchNotes}
	if root := NewRoot(cfg, config.DefaultsPower(), with, t.TempDir()); slices.ContainsFunc(root.Providers, func(p Provider) bool { _, ok := p.(*WorkspaceLayouts); return ok }) {
		t.Error("with the positions source left out the layouts were offered")
	}
}
