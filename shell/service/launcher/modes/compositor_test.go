package modes

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/compositor"
	"github.com/stubbedev/lys/desktop/service/hyprland"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/desktop/service/niri"
	"github.com/stubbedev/lys/desktop/service/sway"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

func TestEachCompositorOffersWhatItsIPCCanDo(t *testing.T) {
	for _, tc := range []struct {
		kind                                compositor.Kind
		windows, workspaces, binds, actions bool
		moves, floats, minimizes, layouts   bool
		positions                           bool
	}{
		{compositor.LysWM, true, true, true, true, true, true, true, true, true},
		{compositor.Hyprland, true, true, true, false, true, true, false, true, false},
		{compositor.Sway, true, true, false, false, true, true, false, true, false},
		{compositor.Niri, true, true, false, false, true, true, false, true, false},
		{compositor.Mango, true, false, false, false, false, false, false, false, false},
		{compositor.Unknown, false, false, false, false, false, false, false, false, false},
	} {
		c := CompositorOn(tc.kind, wmclient.New(""))
		_, moves := c.Windows.(WindowWorkspaceMover)
		_, outputs := c.Windows.(WindowOutputMover)
		_, floats := c.Windows.(WindowFloatToggler)
		_, fullscreens := c.Windows.(WindowFullscreenToggler)
		_, minimizes := c.Windows.(WindowMinimizer)
		got := []bool{c.Windows != nil, c.Workspaces != nil, c.Keybindings != nil, c.Commands != nil, moves && outputs, floats && fullscreens, minimizes, c.Layouts != nil, c.Positions != nil}
		want := []bool{tc.windows, tc.workspaces, tc.binds, tc.actions, tc.moves, tc.floats, tc.minimizes, tc.layouts, tc.positions}
		if !slices.Equal(got, want) {
			t.Errorf("%v offers %v, want %v", tc.kind, got, want)
		}
	}
}

func TestWorkspaceLabelsAndIdentity(t *testing.T) {
	if got := (WorkspaceInfo{Number: 3}).Label(); got != "3" {
		t.Errorf("label %q", got)
	}
	if got := (WorkspaceInfo{Number: 3, Name: "web"}).Label(); got != "web" {
		t.Errorf("label %q", got)
	}
	if !(WorkspaceInfo{Number: 3, Output: "a"}).Same(WorkspaceInfo{Number: 3, Windows: 2}) {
		t.Error("the same number and name are the same workspace")
	}
	if (WorkspaceInfo{Number: 3}).Same(WorkspaceInfo{Number: 4}) {
		t.Error("another number is another workspace")
	}
	if (WorkspaceInfo{Number: 1, ID: "7"}).Same(WorkspaceInfo{Number: 1, ID: "8"}) {
		t.Error("niri's workspaces of one number on two outputs are two")
	}
}

func TestLysWMMovesAWindowAndGivesTheFocusBack(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Result(wmipc.KindActiveWindow, `{"id":2,"app_id":"foot","title":"~","workspace":1,"focused":true}`)
	b := lysWMBackend{wm: f.Client()}
	ctx := context.Background()
	if err := b.MoveToWorkspace(ctx, "7", WorkspaceInfo{Number: 3}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"focuswindow 7", "movetoworkspace 3", "focuswindow 2"} {
		f.ExpectDispatch(t, want)
	}
	if err := b.MoveToOutput(ctx, "7", "HDMI-A-1"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"focuswindow 7", "movetooutput HDMI-A-1", "focuswindow 2"} {
		f.ExpectDispatch(t, want)
	}
	f.Reject(wmipc.KindActiveWindow, wmipc.NotFound("no window has the focus"))
	if err := b.MoveToWorkspace(ctx, "7", WorkspaceInfo{Name: "web"}); err != nil {
		t.Fatal(err)
	}
	f.ExpectDispatch(t, "focuswindow 7")
	f.ExpectDispatch(t, "movetoworkspace web")
	f.ExpectNoDispatch(t)
}

func TestKeptFocusLeavesTheMovedWindowFocusedWhenItHadTheFocus(t *testing.T) {
	got := keptFocus("7", "togglefloating", wmipc.Window{ID: 7}, true)
	if want := []string{"focuswindow 7", "togglefloating"}; !slices.Equal(got, want) {
		t.Errorf("batch %q, want %q", got, want)
	}
}

func TestLysWMWindowActionsAndCommands(t *testing.T) {
	f := lyswmtest.Start(t)
	b := lysWMBackend{wm: f.Client()}
	ctx := context.Background()
	for _, tc := range []struct {
		run  func() error
		want []string
	}{
		{func() error { return b.ToggleFloating(ctx, "4") }, []string{"focuswindow 4", "togglefloating"}},
		{func() error { return b.ToggleFullscreen(ctx, "4") }, []string{"focuswindow 4", "fullscreen toggle"}},
		{func() error { return b.Minimize(ctx, "4") }, []string{"minimize 4"}},
		{func() error { return b.Restore(ctx, "4") }, []string{"restore 4"}},
		{func() error { return b.FocusWorkspace(ctx, WorkspaceInfo{Number: 5}) }, []string{"workspace 5"}},
		{func() error { return b.RunKeybinding(ctx, Keybinding{Chord: "SUPER + R", Action: "submap resize"}) }, []string{"submap resize"}},
		{func() error { return b.RunCommand(ctx, CommandOverviewApp) }, []string{"overview show app"}},
		{func() error { return b.RunCommand(ctx, CommandZoomReset) }, []string{"zoom reset"}},
	} {
		if err := tc.run(); err != nil {
			t.Fatal(err)
		}
		for _, want := range tc.want {
			f.ExpectDispatch(t, want)
		}
	}
	if err := b.RunCommand(ctx, CompositorCommand(200)); err == nil {
		t.Error("a command lys-wm does not have ran")
	}
	f.ExpectNoDispatch(t)
	if got := b.Commands(); len(got) != len(lysWMCommands) || got[0] != CommandOverview {
		t.Errorf("commands %v", got)
	}
}

func TestLysWMPlacesAFloatingWindowAndMovesATiledOneInItsLayout(t *testing.T) {
	f := lyswmtest.Start(t)
	b := lysWMBackend{wm: f.Client()}
	ctx := context.Background()
	for _, tc := range []struct {
		floating bool
		position WindowPosition
		want     string
	}{
		{true, PositionLeftHalf, "place left"},
		{false, PositionLeftHalf, "move left"},
		{true, PositionLeftThird, "place leftthird"},
		{false, PositionRightTwoThirds, "place righttwothirds"},
		{true, PositionAlmostMaximize, "place almostfill"},
		{false, PositionAlmostMaximize, "maximize on"},
		{false, PositionCenter, "center"},
		{true, PositionNextDisplay, "movetooutput next"},
		{false, PositionRestore, "place restore"},
	} {
		f.Result(wmipc.KindActiveWindow, fmt.Sprintf(`{"id":2,"app_id":"foot","floating":%t,"focused":true}`, tc.floating))
		if err := b.PlaceFocused(ctx, tc.position); err != nil {
			t.Fatal(err)
		}
		f.ExpectDispatch(t, tc.want)
	}
	if got := b.Positions(); len(got) != len(lysWMPositions) || got[0] != PositionLeftHalf {
		t.Errorf("positions %v", got)
	}
}

func TestLysWMPlacesNothingWithoutAFocusedWindowOrAKnownPosition(t *testing.T) {
	f := lyswmtest.Start(t)
	b := lysWMBackend{wm: f.Client()}
	ctx := context.Background()
	f.Reject(wmipc.KindActiveWindow, wmipc.NotFound("no window has the focus"))
	if err := b.PlaceFocused(ctx, PositionLeftHalf); !errors.Is(err, ErrNoFocusedWindow) {
		t.Errorf("placing with no window focused: %v, want ErrNoFocusedWindow", err)
	}
	if err := b.PlaceFocused(ctx, WindowPosition(200)); err == nil {
		t.Error("a position lys-wm does not offer was placed")
	}
	f.ExpectNoDispatch(t)
}

func TestLysWMListsWorkspacesBindsAndMinimizedWindows(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Result("workspaces", `[{"id":1,"output":"DP-1","windows":2,"visible":true,"focused":true},{"id":2,"name":"web","output":"DP-1","windows":0}]`)
	f.Result("binds", `[{"submap":"resize","chord":"Escape","action":"submap reset","description":"Leave","flags":[]}]`)
	f.Result("windows", `[{"id":3,"app_id":"mpv","title":"film","workspace":2,"minimized":true}]`)
	b := lysWMBackend{wm: f.Client()}
	ctx := context.Background()
	ws, err := b.Workspaces(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []WorkspaceInfo{{Number: 1, Output: "DP-1", Windows: 2, Focused: true}, {Number: 2, Name: "web", Output: "DP-1"}}
	if !slices.Equal(ws, want) {
		t.Errorf("workspaces %+v", ws)
	}
	binds, err := b.Keybindings(ctx)
	if err != nil || !slices.Equal(binds, []Keybinding{{Submap: "resize", Chord: "Escape", Action: "submap reset", Description: "Leave"}}) {
		t.Errorf("binds %+v, %v", binds, err)
	}
	windows, err := b.List(ctx)
	if err != nil || len(windows) != 1 || !windows[0].Minimized {
		t.Errorf("windows %+v, %v", windows, err)
	}
}

func TestLysWMNotRunningIsAnError(t *testing.T) {
	t.Setenv(wmipc.SocketEnv, "")
	b := lysWMBackend{wm: wmclient.New("")}
	if _, err := b.Keybindings(context.Background()); !errors.Is(err, wmclient.ErrNotRunning) {
		t.Errorf("binds without lys-wm: %v", err)
	}
	if _, err := b.Workspaces(context.Background()); !errors.Is(err, wmclient.ErrNotRunning) {
		t.Errorf("workspaces without lys-wm: %v", err)
	}
}

func TestHyprlandWorkspacesLeaveOutTheSpecialOnes(t *testing.T) {
	got := hyprlandWorkspaces([]hyprland.Workspace{
		{ID: 1, Name: "1", Monitor: "DP-1", Windows: 2},
		{ID: 3, Name: "code", Monitor: "DP-1"},
		{ID: -1337, Name: "chat", Monitor: "DP-2", Windows: 1},
		{ID: -98, Name: "special:scratch", Windows: 1},
	}, 1)
	want := []WorkspaceInfo{
		{Number: 1, Output: "DP-1", Windows: 2, Focused: true},
		{Number: 3, Name: "code", Output: "DP-1"},
		{Name: "chat", Output: "DP-2", Windows: 1},
	}
	if !slices.Equal(got, want) {
		t.Errorf("workspaces %+v, want %+v", got, want)
	}
}

func TestHyprlandMovesToTheWorkspaceAMonitorShows(t *testing.T) {
	monitors := []hyprland.Monitor{{Name: "DP-1"}, {Name: "DP-2"}}
	monitors[1].ActiveWS.ID = 4
	got, err := hyprlandMoveToMonitor(monitors, "0x1", "DP-2")
	if err != nil || !reflect.DeepEqual(got, hyprland.MoveWindowToMonitor("0x1", "DP-2", hyprland.WorkspaceNumbered(4))) {
		t.Errorf("action %+v, %v", got, err)
	}
	if _, err := hyprlandMoveToMonitor(monitors, "0x1", "HDMI-A-1"); err == nil {
		t.Error("a monitor that is gone moved the window")
	}
}

func TestHyprlandKeybindingsAreTheDispatchableBinds(t *testing.T) {
	got := hyprlandKeybindings([]hyprland.Bind{
		{Modmask: 64, Key: "Return", Dispatcher: "exec", Arg: "kitty", Description: "Terminal"},
		{Modmask: 64, Key: "mouse:272", Dispatcher: "movewindow", Mouse: true},
		{Modmask: 64, Key: "T", Dispatcher: "function: 0x1"},
		{Submap: "resize", Key: "Escape", Dispatcher: "submap", Arg: "reset"},
	})
	want := []Keybinding{
		{Chord: "SUPER + Return", Action: "exec kitty", Description: "Terminal"},
		{Submap: "resize", Chord: "Escape", Action: "submap reset"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("binds %+v, want %+v", got, want)
	}
}

func TestSwayWorkspacesCountTheirWindows(t *testing.T) {
	got := swayWorkspaces([]sway.Workspace{
		{ID: 10, Num: 1, Name: "1", Output: "DP-1", Focused: true},
		{ID: 11, Num: 2, Name: "2:web", Output: "DP-1"},
		{ID: 12, Num: -1, Name: "mail", Output: "DP-2"},
	}, []sway.Window{{WorkspaceID: 11, HasWorkspace: true}, {WorkspaceID: 11, HasWorkspace: true}, {WorkspaceID: 12}})
	want := []WorkspaceInfo{
		{Number: 1, Output: "DP-1", Focused: true},
		{Number: 2, Name: "2:web", Output: "DP-1", Windows: 2},
		{Name: "mail", Output: "DP-2"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("workspaces %+v, want %+v", got, want)
	}
	if got := sway.Target(swayWorkspace(want[2])); got != `"mail"` {
		t.Errorf("a named workspace is targeted as %s", got)
	}
	if got := sway.Target(swayWorkspace(WorkspaceInfo{Number: 7})); got != "number 7" {
		t.Errorf("a typed number is targeted as %s", got)
	}
}

func TestNiriWorkspacesKeepTheirIDs(t *testing.T) {
	name, out := "chat", "DP-1"
	ws := uint64(5)
	got := niriWorkspaceInfos([]niri.Workspace{{ID: 5, Idx: 1, Name: &name, Output: &out, IsFocused: true}, {ID: 6, Idx: 2, Output: &out}},
		[]niri.Window{{WorkspaceID: &ws}, {}})
	want := []WorkspaceInfo{{Number: 1, Name: "chat", ID: "5", Output: "DP-1", Windows: 1, Focused: true}, {Number: 2, ID: "6", Output: "DP-1"}}
	if !slices.Equal(got, want) {
		t.Errorf("workspaces %+v, want %+v", got, want)
	}
	for _, tc := range []struct {
		ws   WorkspaceInfo
		want map[string]any
	}{
		{want[0], map[string]any{"Id": uint64(5)}},
		{WorkspaceInfo{Number: 3}, map[string]any{"Index": 3}},
		{WorkspaceInfo{Name: "chat"}, map[string]any{"Name": "chat"}},
	} {
		ref, err := niriReference(tc.ws)
		if err != nil || len(ref) != 1 || ref[firstKey(tc.want)] != tc.want[firstKey(tc.want)] {
			t.Errorf("reference of %+v = %v, %v; want %v", tc.ws, ref, err, tc.want)
		}
	}
	if _, err := niriReference(WorkspaceInfo{ID: "x"}); err == nil {
		t.Error("an id niri never gave referenced a workspace")
	}
}

func firstKey(m map[string]any) string {
	for k := range m {
		return k
	}
	return ""
}

func TestLysWMListsItsKeyboardLayoutsAndSwitchesToOneByIndex(t *testing.T) {
	f := lyswmtest.Start(t)
	f.KeyboardLayouts(t, wmipc.KeyboardLayouts{Names: []string{"English (US)", "German"}, Active: 1})
	b := lysWMBackend{wm: f.Client()}
	ctx := context.Background()
	got, err := b.KeyboardLayouts(ctx)
	if err != nil || !reflect.DeepEqual(got, KeyboardLayouts{Names: []string{"English (US)", "German"}, Current: 1}) {
		t.Fatalf("layouts = %+v, %v", got, err)
	}
	if err := b.SwitchKeyboardLayout(ctx, 0); err != nil {
		t.Fatal(err)
	}
	f.ExpectDispatch(t, "switchlayout 0")
}

func TestLysWMSwitchesToNoLayoutOutsideItsIndexes(t *testing.T) {
	f := lyswmtest.Start(t)
	b := lysWMBackend{wm: f.Client()}
	ctx := context.Background()
	if err := b.SwitchKeyboardLayout(ctx, -1); err == nil {
		t.Error("a negative layout index was switched to")
	}
	f.ExpectNoDispatch(t)
	f.Reject(wmipc.KindDispatch, errors.New("compositor: switchlayout 2: xkb: no layout 2: the keymap has 2"))
	if err := b.SwitchKeyboardLayout(ctx, 2); !errors.Is(err, wmipc.ErrRefused) {
		t.Errorf("a layout past the last: %v, want lys-wm's rejection", err)
	}
	f.Reject(wmipc.KindKeyboardLayouts, wmipc.ErrUnknownRequest)
	if _, err := b.KeyboardLayouts(ctx); !errors.Is(err, wmipc.ErrUnknownRequest) {
		t.Errorf("layouts from a lys-wm without the query: %v, want the rejection", err)
	}
}

func TestHyprlandLayoutsAreTheMainKeyboardsWithNoneCurrent(t *testing.T) {
	got := hyprlandLayouts(hyprland.Devices{Keyboards: []hyprland.KeyboardDevice{
		{Name: "kbd", Main: true, ActiveKeymap: "German", Layout: "us,de"},
	}})
	if !reflect.DeepEqual(got, KeyboardLayouts{Names: []string{"us", "de"}, Current: -1}) {
		t.Errorf("layouts = %+v", got)
	}
	if got := hyprlandLayouts(hyprland.Devices{}); len(got.Names) != 0 {
		t.Errorf("no keyboard listed %+v", got)
	}
}

func TestSwayLayoutsMarkTheActiveIndex(t *testing.T) {
	one := 1
	got := swayLayouts([]sway.Input{{Type: "keyboard", XkbLayoutNames: []string{"English (US)", "German"}, XkbActiveLayoutIndex: &one}})
	if !reflect.DeepEqual(got, KeyboardLayouts{Names: []string{"English (US)", "German"}, Current: 1}) {
		t.Errorf("layouts = %+v", got)
	}
	if got := swayLayouts([]sway.Input{{Type: "pointer"}}); len(got.Names) != 0 || got.Current != -1 {
		t.Errorf("no keyboard listed %+v", got)
	}
}

func TestNiriSwitchesToALayoutByIndex(t *testing.T) {
	got := niriLayoutTarget(2)
	if !reflect.DeepEqual(got, map[string]any{"layout": map[string]int{"Index": 2}}) {
		t.Errorf("payload = %v", got)
	}
}
