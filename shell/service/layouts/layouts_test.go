package layouts

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
)

func TestMain(m *testing.M) { testhome.Run(m) }

const wait = 7 * time.Second

var (
	dp1 = wmipc.Output{Name: "DP-1", Rect: wmipc.Rect{Width: 1920, Height: 1080}, Primary: true}
	dp2 = wmipc.Output{Name: "DP-2", Rect: wmipc.Rect{X: 1920, Width: 1280, Height: 1024}}
)

func tile(id wmipc.WindowID) wmipc.TreeChild { return wmipc.TreeChild{Ratio: 1, Window: id} }

func split(layout wmipc.GroupLayout, children ...wmipc.TreeChild) *wmipc.TreeGroup {
	return &wmipc.TreeGroup{Layout: layout, Children: children}
}

func win(id wmipc.WindowID, app string, workspace int) wmipc.Window {
	return wmipc.Window{ID: id, AppID: app, Workspace: workspace}
}

var (
	recordedLayouts = []wmipc.WorkspaceLayout{
		{Workspace: 1, Output: "DP-1", Tiled: split("h", tile(1), wmipc.TreeChild{Ratio: 2, Group: split("v", tile(2), tile(3))})},
		{Workspace: 2, Output: "DP-2", Floating: []wmipc.FloatingWindow{{Window: 4, Rect: wmipc.Rect{X: 2020, Y: 100, Width: 400, Height: 300}}}},
	}
	recordedWindows = []wmipc.Window{win(1, "foot", 1), win(2, "firefox", 1), win(3, "foot", 1), win(4, "mpv", 2)}
)

func recorded(t *testing.T) Layout {
	t.Helper()
	l, saved, err := Snapshot(recordedLayouts, recordedWindows, []wmipc.Output{dp1, dp2})
	if err != nil {
		t.Fatal(err)
	}
	if saved != (Saved{Workspaces: 2, Windows: 4}) {
		t.Fatalf("saved %+v", saved)
	}
	return l
}

type fakeOpened struct {
	opened chan wmipc.Window
	closed chan struct{}
	once   sync.Once
}

func (o *fakeOpened) Opened() <-chan wmipc.Window { return o.opened }
func (o *fakeOpened) Close()                      { o.once.Do(func() { close(o.closed) }) }

type fakeWM struct {
	outputs []wmipc.Output
	windows []wmipc.Window
	layouts []wmipc.WorkspaceLayout
	refuse  map[int]error
	watch   *fakeOpened
	mu      sync.Mutex
	set     []wmipc.WorkspaceLayout
}

func newFakeWM(outputs []wmipc.Output, windows ...wmipc.Window) *fakeWM {
	return &fakeWM{outputs: outputs, windows: windows, refuse: map[int]error{}, watch: &fakeOpened{opened: make(chan wmipc.Window), closed: make(chan struct{})}}
}

func (f *fakeWM) Outputs(context.Context) ([]wmipc.Output, error) { return f.outputs, nil }
func (f *fakeWM) Windows(context.Context) ([]wmipc.Window, error) { return f.windows, nil }
func (f *fakeWM) WorkspaceLayouts(context.Context) ([]wmipc.WorkspaceLayout, error) {
	return f.layouts, nil
}
func (f *fakeWM) WatchOpened(context.Context) (Opened, error) { return f.watch, nil }

func (f *fakeWM) SetWorkspaceLayout(_ context.Context, l wmipc.WorkspaceLayout) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.refuse[l.Workspace]; err != nil {
		return err
	}
	f.set = append(f.set, l)
	return nil
}

func (f *fakeWM) sets() []wmipc.WorkspaceLayout {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.set)
}

type fakeLauncher struct {
	launched chan string
	refuse   map[string]error
}

func newFakeLauncher() *fakeLauncher {
	return &fakeLauncher{launched: make(chan string, 16), refuse: map[string]error{}}
}

func (l *fakeLauncher) Launch(app string) error {
	if err := l.refuse[app]; err != nil {
		return err
	}
	l.launched <- app
	return nil
}

type fakeTimers struct{ armed chan armedTimer }

type armedTimer struct {
	d    time.Duration
	fire func()
}

func (f *fakeTimers) AfterFunc(d time.Duration, fn func()) func() bool {
	f.armed <- armedTimer{d: d, fire: fn}
	return func() bool { return true }
}

type memoryStore struct {
	layout Layout
	err    error
}

func (m *memoryStore) Load() (Layout, error) { return m.layout, m.err }
func (m *memoryStore) Save(l Layout) error {
	m.layout, m.err = l, nil
	return nil
}

type rig struct {
	wm       *fakeWM
	launcher *fakeLauncher
	timers   *fakeTimers
	service  *Service
}

func newRig(t *testing.T, wm *fakeWM) rig {
	t.Helper()
	r := rig{wm: wm, launcher: newFakeLauncher(), timers: &fakeTimers{armed: make(chan armedTimer, 16)}}
	r.service = New(wm, &memoryStore{layout: recorded(t)}, r.launcher, r.timers, wait)
	return r
}

type outcome struct {
	report Report
	err    error
}

func (r rig) restore(ctx context.Context) <-chan outcome {
	done := make(chan outcome, 1)
	go func() {
		report, err := r.service.Restore(ctx)
		done <- outcome{report, err}
	}()
	return done
}

func TestWithEveryAppRunningEachWorkspaceIsLaidOutAtOnce(t *testing.T) {
	wm := newFakeWM([]wmipc.Output{dp1, dp2}, win(11, "foot", 1), win(12, "firefox", 3), win(13, "foot", 1), win(14, "mpv", 1))
	r := newRig(t, wm)
	got := waittest.For(t, r.restore(context.Background()), "the restore")
	if got.err != nil || !got.report.Complete() || got.report.Placed != 4 || len(got.report.Launched) != 0 || len(got.report.Moves) != 0 {
		t.Fatalf("restore: %+v, %v", got.report, got.err)
	}
	want := []wmipc.WorkspaceLayout{
		{Workspace: 1, Output: "DP-1", Tiled: split("h", tile(11), wmipc.TreeChild{Ratio: 2, Group: split("v", tile(12), tile(13))})},
		{Workspace: 2, Output: "DP-2", Floating: []wmipc.FloatingWindow{{Window: 14, Rect: wmipc.Rect{X: 2020, Y: 100, Width: 400, Height: 300}}}},
	}
	if sets := wm.sets(); !reflect.DeepEqual(sets, want) {
		t.Fatalf("laid out %+v, want %+v", sets, want)
	}
}

func TestARunningWindowOnItsRecordedWorkspaceIsPreferred(t *testing.T) {
	wm := newFakeWM([]wmipc.Output{dp1, dp2}, win(11, "foot", 5), win(12, "firefox", 1), win(13, "foot", 1), win(14, "mpv", 2))
	r := newRig(t, wm)
	if got := waittest.For(t, r.restore(context.Background()), "the restore"); got.err != nil || !got.report.Complete() {
		t.Fatalf("restore: %+v, %v", got.report, got.err)
	}
	if first := wm.sets()[0].Windows(); !slices.Equal(first, []wmipc.WindowID{13, 12, 11}) {
		t.Fatalf("workspace 1 got %v, want foot 13, already there, in the first foot's place", first)
	}
}

func TestAMissingAppIsLaunchedAndItsWindowPlacedWhenItOpens(t *testing.T) {
	wm := newFakeWM([]wmipc.Output{dp1, dp2}, win(11, "foot", 1), win(13, "foot", 1), win(14, "mpv", 2))
	r := newRig(t, wm)
	done := r.restore(context.Background())
	if app := waittest.For(t, r.launcher.launched, "the launch"); app != "firefox" {
		t.Fatalf("launched %s, want firefox", app)
	}
	if armed := waittest.For(t, r.timers.armed, "the wait for firefox"); armed.d != wait {
		t.Fatalf("waits %v for firefox, want %v", armed.d, wait)
	}
	if sets := wm.sets(); len(sets) != 2 || !slices.Equal(sets[0].Windows(), []wmipc.WindowID{11, 13}) {
		t.Fatalf("before firefox opened, laid out %+v", sets)
	}
	wm.watch.opened <- win(20, "mpv", 1)
	wm.watch.opened <- win(21, "firefox", 1)
	got := waittest.For(t, done, "the restore")
	if got.err != nil || !got.report.Complete() || got.report.Placed != 4 || !slices.Equal(got.report.Launched, []string{"firefox"}) {
		t.Fatalf("restore: %+v, %v", got.report, got.err)
	}
	sets := wm.sets()
	want := wmipc.WorkspaceLayout{Workspace: 1, Output: "DP-1", Tiled: split("h", tile(11), wmipc.TreeChild{Ratio: 2, Group: split("v", tile(21), tile(13))})}
	if len(sets) != 3 || !reflect.DeepEqual(sets[2], want) {
		t.Fatalf("after firefox opened, laid out %+v, want %+v last", sets, want)
	}
	waittest.For(t, wm.watch.closed, "the watch to close")
}

func TestTwoMissingWindowsOfAnAppLaunchItTwice(t *testing.T) {
	wm := newFakeWM([]wmipc.Output{dp1, dp2}, win(12, "firefox", 1), win(14, "mpv", 2))
	r := newRig(t, wm)
	done := r.restore(context.Background())
	for range 2 {
		if app := waittest.For(t, r.launcher.launched, "a launch"); app != "foot" {
			t.Fatalf("launched %s", app)
		}
	}
	waittest.For(t, r.timers.armed, "the wait for foot")
	wm.watch.opened <- win(30, "foot", 1)
	wm.watch.opened <- win(31, "foot", 1)
	if got := waittest.For(t, done, "the restore"); got.err != nil || !got.report.Complete() || got.report.Placed != 4 {
		t.Fatalf("restore: %+v, %v", got.report, got.err)
	}
	if last := wm.sets()[len(wm.sets())-1]; !slices.Equal(last.Windows(), []wmipc.WindowID{30, 12, 31}) {
		t.Fatalf("workspace 1 ends as %v", last.Windows())
	}
}

func TestAnAppThatNeverOpensAWindowIsLeftOutWhenItsWaitEnds(t *testing.T) {
	wm := newFakeWM([]wmipc.Output{dp1, dp2}, win(11, "foot", 1), win(13, "foot", 1))
	r := newRig(t, wm)
	done := r.restore(context.Background())
	var firefox, mpv armedTimer
	for range 2 {
		app := waittest.For(t, r.launcher.launched, "a launch")
		armed := waittest.For(t, r.timers.armed, "a wait")
		if app == "firefox" {
			firefox = armed
		} else {
			mpv = armed
		}
	}
	wm.watch.opened <- win(24, "mpv", 1)
	firefox.fire()
	got := waittest.For(t, done, "the restore")
	if got.err != nil || got.report.Complete() || got.report.Placed != 3 || len(got.report.Apps) != 1 {
		t.Fatalf("restore: %+v, %v", got.report, got.err)
	}
	if e := got.report.Apps[0]; e.AppID != "firefox" || e.Missing != 1 || !errors.Is(e, ErrAppNeverOpened) {
		t.Fatalf("left out %v", e)
	}
	mpv.fire()
}

func TestAFailedLaunchLeavesItsAppOutWithTheLaunchError(t *testing.T) {
	wm := newFakeWM([]wmipc.Output{dp1, dp2}, win(11, "foot", 1), win(13, "foot", 1), win(14, "mpv", 2))
	r := newRig(t, wm)
	refusal := errors.New("no such program")
	r.launcher.refuse["firefox"] = refusal
	got := waittest.For(t, r.restore(context.Background()), "the restore")
	if got.err != nil || len(got.report.Apps) != 1 || !errors.Is(got.report.Apps[0], refusal) || len(got.report.Launched) != 0 {
		t.Fatalf("restore: %+v, %v", got.report, got.err)
	}
}

func TestAGoneOutputsWorkspacesGoToTheRemainingOneAndSaySo(t *testing.T) {
	wm := newFakeWM([]wmipc.Output{dp1}, win(11, "foot", 1), win(12, "firefox", 1), win(13, "foot", 1), win(14, "mpv", 1))
	r := newRig(t, wm)
	got := waittest.For(t, r.restore(context.Background()), "the restore")
	if got.err != nil || !got.report.Complete() {
		t.Fatalf("restore: %+v, %v", got.report, got.err)
	}
	if want := []OutputMove{{From: "DP-2", To: "DP-1", Workspaces: []int{2}}}; !reflect.DeepEqual(got.report.Moves, want) {
		t.Fatalf("moves %+v, want %+v", got.report.Moves, want)
	}
	second := wm.sets()[1]
	want := wmipc.WorkspaceLayout{Workspace: 2, Output: "DP-1", Floating: []wmipc.FloatingWindow{{Window: 14, Rect: wmipc.Rect{X: 100, Y: 100, Width: 400, Height: 300}}}}
	if !reflect.DeepEqual(second, want) {
		t.Fatalf("workspace 2 laid out as %+v, want %+v", second, want)
	}
}

func TestAFloatingRectStaysInsideASmallerOutput(t *testing.T) {
	got := translate(wmipc.Rect{X: 1900, Y: 900, Width: 3000, Height: 400}, dp1.Rect, wmipc.Rect{X: 100, Y: 0, Width: 800, Height: 600})
	if want := (wmipc.Rect{X: 100, Y: 200, Width: 800, Height: 400}); got != want {
		t.Fatalf("translated to %+v, want %+v", got, want)
	}
}

func TestWithNoOutputTheRestoreDoesNotRun(t *testing.T) {
	wm := newFakeWM([]wmipc.Output{{Name: "DP-3", MirrorOf: "DP-1"}})
	r := newRig(t, wm)
	if got := waittest.For(t, r.restore(context.Background()), "the restore"); !errors.Is(got.err, ErrNoOutput) || len(wm.sets()) != 0 {
		t.Fatalf("restore: %+v, %v", got.report, got.err)
	}
}

func TestARefusedWorkspaceIsReportedAndTheOthersLaidOut(t *testing.T) {
	wm := newFakeWM([]wmipc.Output{dp1, dp2}, recordedWindows...)
	wm.refuse[1] = wmipc.ErrLayoutStale
	r := newRig(t, wm)
	got := waittest.For(t, r.restore(context.Background()), "the restore")
	if got.err != nil || len(got.report.Workspaces) != 1 || got.report.Workspaces[0].Workspace != 1 || !errors.Is(got.report.Workspaces[0], wmipc.ErrLayoutStale) || got.report.Placed != 1 {
		t.Fatalf("restore: %+v, %v", got.report, got.err)
	}
}

func TestACancelledRestoreLeavesTheWaitingAppsOut(t *testing.T) {
	wm := newFakeWM([]wmipc.Output{dp1, dp2}, win(11, "foot", 1), win(13, "foot", 1), win(14, "mpv", 2))
	r := newRig(t, wm)
	ctx, cancel := context.WithCancel(context.Background())
	done := r.restore(ctx)
	waittest.For(t, r.timers.armed, "the wait for firefox")
	cancel()
	got := waittest.For(t, done, "the restore")
	if !errors.Is(got.err, context.Canceled) || len(got.report.Apps) != 1 || !errors.Is(got.report.Apps[0], context.Canceled) {
		t.Fatalf("restore: %+v, %v", got.report, got.err)
	}
}

func TestLysWMGoingAwayEndsTheRestore(t *testing.T) {
	wm := newFakeWM([]wmipc.Output{dp1, dp2}, win(11, "foot", 1), win(13, "foot", 1), win(14, "mpv", 2))
	r := newRig(t, wm)
	done := r.restore(context.Background())
	waittest.For(t, r.timers.armed, "the wait for firefox")
	close(wm.watch.opened)
	if got := waittest.For(t, done, "the restore"); !errors.Is(got.err, ErrWMGone) || len(got.report.Apps) != 1 {
		t.Fatalf("restore: %+v, %v", got.report, got.err)
	}
}

func TestSaveRecordsTheLayoutInTheStore(t *testing.T) {
	wm := newFakeWM([]wmipc.Output{dp1, dp2}, append(slices.Clone(recordedWindows), win(5, "", 1))...)
	wm.layouts = slices.Clone(recordedLayouts)
	wm.layouts[0].Floating = []wmipc.FloatingWindow{{Window: 5, Rect: wmipc.Rect{Width: 5, Height: 5}}}
	store := &memoryStore{err: ErrNoLayout}
	s := New(wm, store, newFakeLauncher(), &fakeTimers{}, wait)
	if ok, err := s.Stored(); ok || err != nil {
		t.Fatalf("before a save, stored %v, %v", ok, err)
	}
	saved, err := s.Save(t.Context())
	if err != nil || saved != (Saved{Workspaces: 2, Windows: 4, Unnamed: 1}) {
		t.Fatalf("save: %+v, %v", saved, err)
	}
	if ok, err := s.Stored(); !ok || err != nil {
		t.Fatalf("after a save, stored %v, %v", ok, err)
	}
	if !reflect.DeepEqual(store.layout, recorded(t)) {
		t.Fatalf("stored %+v", store.layout)
	}
}

func TestNothingToSaveIsRefused(t *testing.T) {
	wm := newFakeWM([]wmipc.Output{dp1}, win(5, "", 1))
	wm.layouts = []wmipc.WorkspaceLayout{{Workspace: 1, Output: "DP-1", Tiled: split("h", tile(5))}}
	store := &memoryStore{err: ErrNoLayout}
	if _, err := New(wm, store, newFakeLauncher(), &fakeTimers{}, wait).Save(t.Context()); !errors.Is(err, ErrNothingToSave) || !errors.Is(store.err, ErrNoLayout) {
		t.Fatalf("save: %v, stored %v", err, store.err)
	}
}

func TestADocumentRoundTripsThroughTheFile(t *testing.T) {
	state := t.TempDir()
	path, err := StatePath(xdg.Env(func(name string) string {
		if name == xdg.StateHomeEnv {
			return state
		}
		return ""
	}))
	if err != nil {
		t.Fatal(err)
	}
	store := NewFileStore(path)
	if _, err := store.Load(); !errors.Is(err, ErrNoLayout) {
		t.Fatalf("load before a save: %v", err)
	}
	if err := store.Save(recorded(t)); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil || !reflect.DeepEqual(got, recorded(t)) {
		t.Fatalf("loaded %+v, %v", got, err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 || filepath.Base(filepath.Dir(path)) != identity.Name {
		t.Fatalf("the file %s: %v, %v", path, info, err)
	}
}

func TestADocumentOfAnotherVersionIsRefused(t *testing.T) {
	data, err := recorded(t).Encode()
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{`"version": 2`, `"version": 0`} {
		stale := strings.Replace(string(data), `"version": 1`, version, 1)
		if _, err := Parse([]byte(stale)); !errors.Is(err, ErrUnsupportedVersion) {
			t.Errorf("%s: %v", version, err)
		}
	}
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), `"version": 1`, `"version": 2`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	wm := newFakeWM([]wmipc.Output{dp1, dp2}, recordedWindows...)
	s := New(wm, NewFileStore(path), newFakeLauncher(), &fakeTimers{}, wait)
	if _, err := s.Restore(context.Background()); !errors.Is(err, ErrUnsupportedVersion) || len(wm.sets()) != 0 {
		t.Fatalf("restore of a stale document: %v, laid out %+v", err, wm.sets())
	}
	if ok, err := s.Stored(); ok || !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("stored %v, %v", ok, err)
	}
}

func TestAnInvalidDocumentIsRefused(t *testing.T) {
	data, err := recorded(t).Encode()
	if err != nil {
		t.Fatal(err)
	}
	good := string(data)
	for name, doc := range map[string]string{
		"not json":            `{`,
		"an unknown field":    strings.Replace(good, `"version": 1,`, `"version": 1, "extra": 1,`, 1),
		"an unrecorded app":   strings.Replace(good, `"app_id": "mpv"`, `"app_id": ""`, 1),
		"an unknown output":   strings.Replace(good, `"output": "DP-2"`, `"output": "DP-9"`, 1),
		"a zero ratio":        strings.Replace(good, `"ratio": 2`, `"ratio": 0`, 1),
		"a workspace 0":       strings.Replace(good, `"workspace": 2`, `"workspace": 0`, 1),
		"a twice-named":       strings.Replace(good, `"window": 4,`, `"window": 1,`, 1),
		"an unnamed recorded": strings.Replace(good, `"window": 4,`, `"window": 9,`, 1),
		"an empty rect":       strings.Replace(good, `"width": 400`, `"width": 0`, 1),
	} {
		if doc == good {
			t.Fatalf("%s: the replacement did not apply", name)
		}
		if _, err := Parse([]byte(doc)); !errors.Is(err, ErrInvalidDocument) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Parse(data); err != nil {
		t.Fatalf("the valid document: %v", err)
	}
}
