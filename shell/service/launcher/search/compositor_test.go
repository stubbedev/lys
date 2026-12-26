package search

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// fakeWM is a compositor that does everything the launcher asks of one,
// recording what it was asked and counting every request.
type fakeWM struct {
	mu         sync.Mutex
	windows    []modes.WindowInfo
	workspaces []modes.WorkspaceInfo
	outputs    []string
	binds      []modes.Keybinding
	err        error
	ran        []string
	requests   int
}

func (f *fakeWM) asked() error {
	f.requests++
	return f.err
}

func (f *fakeWM) did(what string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.asked(); err != nil {
		return err
	}
	f.ran = append(f.ran, what)
	return nil
}

func (f *fakeWM) List(context.Context) ([]modes.WindowInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.windows), f.asked()
}

func (f *fakeWM) Focus(_ context.Context, id string) error { return f.did("focus " + id) }
func (f *fakeWM) Close(_ context.Context, id string) error { return f.did("close " + id) }

func (f *fakeWM) Workspaces(context.Context) ([]modes.WorkspaceInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.workspaces), f.asked()
}

func (f *fakeWM) FocusWorkspace(_ context.Context, ws modes.WorkspaceInfo) error {
	return f.did("workspace " + ws.Label())
}

func (f *fakeWM) MoveToWorkspace(_ context.Context, id string, ws modes.WorkspaceInfo) error {
	return f.did("move " + id + " to workspace " + ws.Label())
}

func (f *fakeWM) Outputs(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.outputs), f.asked()
}

func (f *fakeWM) MoveToOutput(_ context.Context, id, output string) error {
	return f.did("move " + id + " to output " + output)
}

func (f *fakeWM) ToggleFloating(_ context.Context, id string) error {
	return f.did("float " + id)
}

func (f *fakeWM) ToggleFullscreen(_ context.Context, id string) error {
	return f.did("fullscreen " + id)
}
func (f *fakeWM) Minimize(_ context.Context, id string) error { return f.did("minimize " + id) }
func (f *fakeWM) Restore(_ context.Context, id string) error  { return f.did("restore " + id) }

func (f *fakeWM) Keybindings(context.Context) ([]modes.Keybinding, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.binds), f.asked()
}

func (f *fakeWM) RunKeybinding(_ context.Context, b modes.Keybinding) error {
	return f.did("run " + b.Action)
}

func (f *fakeWM) Commands() []modes.CompositorCommand {
	return []modes.CompositorCommand{modes.CommandOverview, modes.CommandOverviewOutput, modes.CommandOverviewApp, modes.CommandZoomIn, modes.CommandZoomOut, modes.CommandZoomReset}
}

func (f *fakeWM) RunCommand(_ context.Context, c modes.CompositorCommand) error {
	return f.did("command " + strconv.Itoa(int(c)))
}

func (f *fakeWM) record() ([]string, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.ran), f.requests
}

func (f *fakeWM) set(change func(f *fakeWM)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

func newFakeWM() *fakeWM {
	return &fakeWM{
		windows: []modes.WindowInfo{
			{ID: "1", Title: "here", Class: "foot", Workspace: "1", Focused: true},
			{ID: "2", Title: "docs", Class: "firefox", Workspace: "2"},
			{ID: "3", Title: "film", Class: "mpv", Workspace: "2", Minimized: true},
		},
		workspaces: []modes.WorkspaceInfo{
			{Number: 1, Output: "DP-1", Windows: 1, Focused: true},
			{Number: 2, Output: "DP-1", Windows: 2},
			{Number: 3, Output: "HDMI-A-1"},
			{Number: 4, Name: "chat", Output: "HDMI-A-1"},
		},
		outputs: []string{"DP-1", "HDMI-A-1"},
		binds: []modes.Keybinding{
			{Chord: "SUPER + Return", Action: "exec foot", Description: "Open a terminal"},
			{Submap: "resize", Chord: "Escape", Action: "submap reset"},
		},
	}
}

func actionTitles(actions []Action) []string {
	out := make([]string, len(actions))
	for i, a := range actions {
		out[i] = a.Title
	}
	return out
}

func windowRow(t *testing.T, w *Windows, id string) Entry {
	t.Helper()
	for _, e := range loaded(t, w) {
		if e.ID == "window:"+id {
			return e
		}
	}
	t.Fatalf("no row for window %s", id)
	return Entry{}
}

func TestWindowRowsOfferEveryActionTheCompositorCanDo(t *testing.T) {
	w := NewWindows(newFakeWM())
	got := actionTitles(w.Actions(windowRow(t, w, "2")))
	want := []string{
		shelllocale.T("launcher-action-switch-window"), shelllocale.T("launcher-action-move-to-workspace"), shelllocale.T("launcher-action-move-to-output"),
		shelllocale.T("launcher-action-toggle-floating"), shelllocale.T("launcher-action-toggle-fullscreen"), shelllocale.T("launcher-action-minimize-window"),
		shelllocale.T("launcher-action-close-window"), shelllocale.T("launcher-action-copy-title"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("actions %q, want %q", got, want)
	}
}

func TestACompositorThatCannotLeavesTheActionOut(t *testing.T) {
	w := NewWindows(&fakeWindows{list: []modes.WindowInfo{{ID: "2", Title: "docs", Class: "firefox", Minimized: true}}})
	got := actionTitles(w.Actions(windowRow(t, w, "2")))
	want := []string{shelllocale.T("launcher-action-switch-window"), shelllocale.T("launcher-action-close-window"), shelllocale.T("launcher-action-copy-title")}
	if !slices.Equal(got, want) {
		t.Errorf("actions %q, want only %q", got, want)
	}
}

func TestMinimizedWindowsAreListedAndRestored(t *testing.T) {
	wm := newFakeWM()
	w := NewWindows(wm)
	row := windowRow(t, w, "3")
	if want := shelllocale.T("launcher-window-minimized", i18n.Str("where", shelllocale.T("launcher-window-on-workspace", i18n.Str("class", "mpv"), i18n.Str("workspace", "2")))); row.Subtitle != want {
		t.Errorf("subtitle %q, want %q", row.Subtitle, want)
	}
	titles := actionTitles(w.Actions(row))
	if slices.Contains(titles, shelllocale.T("launcher-action-minimize-window")) {
		t.Errorf("a minimized window offers Minimize: %q", titles)
	}
	closes(t, actionTitled(t, w.Actions(row), shelllocale.T("launcher-action-restore-window")).Run(context.Background()))
	if ran, _ := wm.record(); !slices.Equal(ran, []string{"restore 3"}) {
		t.Errorf("ran %q", ran)
	}
	if titles := actionTitles(w.Actions(windowRow(t, w, "2"))); slices.Contains(titles, shelllocale.T("launcher-action-restore-window")) {
		t.Errorf("an open window offers Restore: %q", titles)
	}
}

func TestEachWindowActionReachesTheCompositor(t *testing.T) {
	for _, tc := range []struct {
		action, want string
	}{
		{"launcher-action-switch-window", "focus 2"},
		{"launcher-action-toggle-floating", "float 2"},
		{"launcher-action-toggle-fullscreen", "fullscreen 2"},
		{"launcher-action-minimize-window", "minimize 2"},
		{"launcher-action-close-window", "close 2"},
	} {
		wm := newFakeWM()
		w := NewWindows(wm)
		closes(t, actionTitled(t, w.Actions(windowRow(t, w, "2")), shelllocale.T(tc.action)).Run(context.Background()))
		if ran, _ := wm.record(); !slices.Equal(ran, []string{tc.want}) {
			t.Errorf("%s ran %q, want %q", tc.action, ran, tc.want)
		}
	}
}

func TestAWindowClosedSinceItWasListedSaysSo(t *testing.T) {
	wm := newFakeWM()
	w := NewWindows(wm)
	row := windowRow(t, w, "2")
	wm.set(func(f *fakeWM) { f.windows = f.windows[:1] })
	for _, a := range w.Actions(row) {
		if a.Title == shelllocale.T("launcher-action-copy-title") || a.Title == shelllocale.T("launcher-action-move-to-workspace") || a.Title == shelllocale.T("launcher-action-move-to-output") {
			continue
		}
		out, ok := a.Run(context.Background()).(Failed)
		if !ok || !errors.Is(out.Err, errWindowGone) || out.Summary != shelllocale.T("launcher-window-gone", i18n.Str("window", "docs")) {
			t.Errorf("%s on a closed window: %+v", a.Title, out)
		}
	}
	if ran, _ := wm.record(); len(ran) != 0 {
		t.Errorf("acted on a closed window: %q", ran)
	}
}

func TestACompositorThatFailsIsSaidInTheFooter(t *testing.T) {
	wm := newFakeWM()
	w := NewWindows(wm)
	row := windowRow(t, w, "2")
	wm.set(func(f *fakeWM) { f.err = errors.New("lys-wm went away") })
	if _, ok := w.Actions(row)[0].Run(context.Background()).(Failed); !ok {
		t.Error("a failing compositor closed the panel")
	}
}

func TestMoveToWorkspaceListsTheOtherWorkspacesAndTakesATypedNumber(t *testing.T) {
	wm := newFakeWM()
	w := NewWindows(wm)
	row := windowRow(t, w, "2")
	push, ok := actionTitled(t, w.Actions(row), shelllocale.T("launcher-action-move-to-workspace")).Run(context.Background()).(Push)
	if !ok {
		t.Fatal("Move to Workspace… enters no level")
	}
	targets := push.Level.Providers[0].(Loader)
	rows := loaded(t, targets)
	var titles []string
	for _, r := range rows {
		titles = append(titles, r.Title)
	}
	want := []string{
		shelllocale.T("launcher-workspace-title", i18n.Str("workspace", "1")),
		shelllocale.T("launcher-workspace-title", i18n.Str("workspace", "3")),
		shelllocale.T("launcher-workspace-title", i18n.Str("workspace", "chat")),
	}
	if !slices.Equal(titles, want) {
		t.Errorf("targets %q, want %q (the window's own left out)", titles, want)
	}
	closes(t, push.Level.Providers[0].Actions(rows[2])[0].Run(context.Background()))
	closes(t, push.Level.Submit(context.Background(), " 7 "))
	if ran, _ := wm.record(); !slices.Equal(ran, []string{"move 2 to workspace chat", "move 2 to workspace 7"}) {
		t.Errorf("ran %q", ran)
	}
	for _, typed := range []string{"chat", "0", "-2", "", "3a", "1234567890"} {
		if stay, ok := push.Level.Submit(context.Background(), typed).(Stay); !ok || stay.Message != shelllocale.T("launcher-workspace-number-expected") {
			t.Errorf("typed %q: %+v, want the number asked for", typed, stay)
		}
	}
	if ran, _ := wm.record(); len(ran) != 2 {
		t.Errorf("a typed text that is no number moved the window: %q", ran)
	}
}

func TestMoveToOutputListsTheOutputs(t *testing.T) {
	wm := newFakeWM()
	w := NewWindows(wm)
	push := actionTitled(t, w.Actions(windowRow(t, w, "2")), shelllocale.T("launcher-action-move-to-output")).Run(context.Background()).(Push)
	rows := loaded(t, push.Level.Providers[0].(Loader))
	if len(rows) != 2 || rows[1].Title != "HDMI-A-1" {
		t.Fatalf("outputs %+v", rows)
	}
	closes(t, push.Level.Providers[0].Actions(rows[1])[0].Run(context.Background()))
	if ran, _ := wm.record(); !slices.Equal(ran, []string{"move 2 to output HDMI-A-1"}) {
		t.Errorf("ran %q", ran)
	}
	wm.set(func(f *fakeWM) { f.windows = f.windows[:1] })
	if out, ok := push.Level.Providers[0].Actions(rows[0])[0].Run(context.Background()).(Failed); !ok || !errors.Is(out.Err, errWindowGone) {
		t.Errorf("moving a closed window: %+v", out)
	}
}

func TestWorkspacesListTheOpenOnesButTheFocusedAndUnnamedEmpty(t *testing.T) {
	p := NewWorkspaces(newFakeWM())
	rows := loaded(t, p)
	var titles []string
	for _, r := range rows {
		titles = append(titles, r.Title)
	}
	want := []string{shelllocale.T("launcher-workspace-title", i18n.Str("workspace", "2")), shelllocale.T("launcher-workspace-title", i18n.Str("workspace", "chat"))}
	if !slices.Equal(titles, want) {
		t.Errorf("rows %q, want %q", titles, want)
	}
	if want := shelllocale.T("launcher-workspace-subtitle", i18n.Str("output", "DP-1"), i18n.Int("windows", 2)); rows[0].Subtitle != want {
		t.Errorf("subtitle %q, want %q", rows[0].Subtitle, want)
	}
}

func TestWorkspacesAreFoundByNameAndByWS(t *testing.T) {
	s := &sink{}
	e := start(t, s, nil, NewWorkspaces(newFakeWM()))
	title := func(label string) string {
		return shelllocale.T("launcher-workspace-title", i18n.Str("workspace", label))
	}
	head := "#" + SectionWorkspaces.Title()
	e.SetQuery("chat", 1)
	until(t, s, head, title("chat"))
	e.SetQuery("ws 2", 2)
	until(t, s, head, title("2"))
	e.SetQuery("ws 9", 3)
	until(t, s, head, title("9"))
	e.SetQuery("ws 3", 4)
	until(t, s, head, title("3"))
	e.SetQuery("ws x", 5)
	until(t, s)
}

func TestWSOfAWorkspaceTheListShowsAddsNoSecondRow(t *testing.T) {
	p := NewWorkspaces(newFakeWM())
	loaded(t, p)
	for _, q := range []string{"ws 2", "ws 1", "WS 4"} {
		if got := p.Answer(q); got != nil {
			t.Errorf("%q answered %+v", q, got)
		}
	}
	if got := p.Answer("ws 12"); len(got) != 1 || got[0].Subtitle != shelllocale.T("launcher-workspace-typed") {
		t.Errorf("ws 12 answered %+v", got)
	}
}

func TestGoingToAWorkspace(t *testing.T) {
	wm := newFakeWM()
	p := NewWorkspaces(wm)
	rows := loaded(t, p)
	closes(t, p.Actions(rows[1])[0].Run(context.Background()))
	closes(t, p.Actions(p.Answer("ws 9")[0])[0].Run(context.Background()))
	if ran, _ := wm.record(); !slices.Equal(ran, []string{"workspace chat", "workspace 9"}) {
		t.Errorf("ran %q", ran)
	}
	wm.set(func(f *fakeWM) { f.workspaces = f.workspaces[:3] })
	if out, ok := p.Actions(rows[1])[0].Run(context.Background()).(Failed); !ok || !errors.Is(out.Err, errWorkspaceGone) {
		t.Errorf("a workspace gone since it was listed: %+v", out)
	}
	if ran, _ := wm.record(); len(ran) != 2 {
		t.Errorf("went to a workspace that is gone: %q", ran)
	}
}

func TestKeybindingsAreFoundByChordOrActionAndShowTheirSubmap(t *testing.T) {
	wm := newFakeWM()
	k := NewKeybindings(wm)
	rows := loaded(t, k)
	if rows[0].Title != "Open a terminal" || rows[0].Subtitle != "exec foot" || rows[0].Hint != "SUPER + Return" {
		t.Errorf("row %+v", rows[0])
	}
	if rows[1].Title != "submap reset" || rows[1].Subtitle != shelllocale.T("launcher-keybinding-in-submap", i18n.Str("submap", "resize")) {
		t.Errorf("row %+v", rows[1])
	}
	described := keybindingEntry(modes.Keybinding{Submap: "resize", Chord: "Right", Action: "resizeactive 20 0", Description: "Wider"})
	if want := i18n.Detail("resizeactive 20 0", shelllocale.T("launcher-keybinding-in-submap", i18n.Str("submap", "resize"))); described.Subtitle != want {
		t.Errorf("subtitle %q, want %q", described.Subtitle, want)
	}
	s := &sink{}
	e := start(t, s, nil, k)
	head := "#" + SectionKeybindings.Title()
	e.SetQuery("e", 1)
	until(t, s)
	e.SetQuery("super return", 2)
	until(t, s, head, "Open a terminal")
	e.SetQuery("exec foot", 3)
	until(t, s, head, "Open a terminal")
	e.SetQuery("escape", 4)
	until(t, s, head, "submap reset")
}

func TestEnterRunsTheBoundActionAndCopyChordCopiesIt(t *testing.T) {
	wm := newFakeWM()
	k := NewKeybindings(wm)
	rows := loaded(t, k)
	actions := k.Actions(rows[0])
	if got := actionTitles(actions); !slices.Equal(got, []string{shelllocale.T("launcher-action-run-keybinding"), shelllocale.T("launcher-action-copy-chord")}) {
		t.Fatalf("actions %q", got)
	}
	closes(t, actions[0].Run(context.Background()))
	if o := actions[1].Run(context.Background()); o != (Copy{Text: "SUPER + Return"}) {
		t.Errorf("Copy Chord: %+v", o)
	}
	if ran, _ := wm.record(); !slices.Equal(ran, []string{"run exec foot"}) {
		t.Errorf("ran %q", ran)
	}
	wm.set(func(f *fakeWM) { f.binds = f.binds[1:] })
	if out, ok := actions[0].Run(context.Background()).(Failed); !ok || !errors.Is(out.Err, errKeybindingGone) || out.Summary != shelllocale.T("launcher-keybinding-gone", i18n.Str("chord", "SUPER + Return")) {
		t.Errorf("a bind a reload took away: %+v", out)
	}
	if ran, _ := wm.record(); len(ran) != 1 {
		t.Errorf("ran a bind no longer bound: %q", ran)
	}
}

func TestCompositorCommandsAreRowsThatRun(t *testing.T) {
	wm := newFakeWM()
	c := NewCompositorCommands(wm)
	rows := loaded(t, c)
	if len(rows) != len(wm.Commands()) {
		t.Fatalf("%d rows for %d commands: a command without a row", len(rows), len(wm.Commands()))
	}
	if rows[0].Title != shelllocale.T("launcher-command-overview") || rows[3].Title != shelllocale.T("launcher-command-zoom-in") {
		t.Errorf("rows %+v", rows)
	}
	closes(t, c.Actions(rows[3])[0].Run(context.Background()))
	if ran, _ := wm.record(); !slices.Equal(ran, []string{"command " + strconv.Itoa(int(modes.CommandZoomIn))}) {
		t.Errorf("ran %q", ran)
	}
	wm.set(func(f *fakeWM) { f.err = errors.New("lys-wm went away") })
	if _, ok := c.Actions(rows[0])[0].Run(context.Background()).(Failed); !ok {
		t.Error("a command lys-wm refused closed the panel")
	}
}

func TestACompositorWithoutTheseOffersNoRowsAndNoError(t *testing.T) {
	for _, p := range []Loader{NewWorkspaces(nil), NewKeybindings(nil), NewCompositorCommands(nil), NewWindows(nil)} {
		if rows := loaded(t, p); rows != nil {
			t.Errorf("%T without a compositor: %+v", p, rows)
		}
	}
	if NewWorkspaces(nil).Answer("ws 3") != nil {
		t.Error("ws 3 answered without a compositor")
	}
	wm := newFakeWM()
	wm.err = errors.New("lys-wm: LYS_WM_SOCKET is not set")
	for _, p := range []Loader{NewWorkspaces(wm), NewKeybindings(wm), NewWindows(wm)} {
		if rows := loaded(t, p); rows != nil {
			t.Errorf("%T with the compositor gone: %+v", p, rows)
		}
	}
}

func TestTypingAsksTheCompositorNothing(t *testing.T) {
	wm := newFakeWM()
	s := &sink{}
	e := start(t, s, nil, NewWindows(wm), NewWorkspaces(wm), NewKeybindings(wm), NewCompositorCommands(wm))
	e.SetQuery("docs", 1)
	until(t, s, "#"+SectionWindows.Title(), "docs")
	_, before := wm.record()
	for i, q := range []string{"d", "zo", "zoom", "ws", "ws 1", "ws 12", "super", "nothing at all"} {
		e.SetQuery(q, uint64(i+2))
		untilQuery(t, s, q)
	}
	if _, after := wm.record(); after != before {
		t.Errorf("typing asked the compositor %d more times", after-before)
	}
}

func TestAWSQueryThatIsNotOneAllocatesNothing(t *testing.T) {
	p := NewWorkspaces(newFakeWM())
	loaded(t, p)
	for _, q := range []string{"firefox", "ws", "ws x", "w", "wsx 3", "ws 2", "ws 1234567890"} {
		if got := testbuild.AllocsPerRun(20, func() { p.Answer(q) }); got != 0 {
			t.Errorf("%q: %v allocations per keystroke", q, got)
		}
	}
}

func closes(t *testing.T, o Outcome) {
	t.Helper()
	if _, ok := o.(Close); !ok {
		t.Fatalf("outcome %#v, want the panel closed", o)
	}
}
