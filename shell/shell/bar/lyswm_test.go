package bar

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/ui/widget"
)

func newFakeLysWM(t *testing.T) *lyswmtest.WM {
	t.Helper()
	clearCompositorEnv(t)
	return lyswmtest.Start(t)
}

const lysWMTwoOutputs = `[{"id":1,"output":"DP-1","windows":2,"visible":false,"focused":false},` +
	`{"id":2,"output":"DP-1","windows":0,"visible":true,"focused":true},` +
	`{"id":3,"output":"HDMI-A-1","windows":1,"visible":true,"focused":false}]`

const lysWMWindows = `[{"id":4,"app_id":"foot","title":"~","workspace":1,"output":"DP-1","urgent":false},` +
	`{"id":5,"app_id":"firefox","title":"Docs","workspace":1,"output":"DP-1","urgent":true},` +
	`{"id":9,"app_id":"","title":"","workspace":3,"output":"HDMI-A-1","urgent":false}]`

func TestLysWMModels(t *testing.T) {
	var replies []wmipc.Workspace
	var wins []wmipc.Window
	if err := json.Unmarshal([]byte(lysWMTwoOutputs), &replies); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(lysWMWindows), &wins); err != nil {
		t.Fatal(err)
	}
	workspaces, windows := lysWMModels(replies, wins)
	want := []barview.Workspace{
		{ID: 1, Num: 1, Output: "DP-1", HasOutput: true, Urgent: true, HasWindows: true},
		{ID: 2, Num: 2, Output: "DP-1", HasOutput: true, Active: true, Focused: true},
		{ID: 3, Num: 3, Output: "HDMI-A-1", HasOutput: true, Active: true, HasWindows: true},
	}
	if !reflect.DeepEqual(workspaces, want) {
		t.Errorf("workspaces =\n%+v\nwant\n%+v", workspaces, want)
	}
	if len(windows) != 3 || windows[1].id != 5 || windows[1].workspace != 1 || !windows[1].urgent || windows[1].app.AppID != "firefox" {
		t.Errorf("windows = %+v", windows)
	}
	if windows[2].app.HasAppID || windows[2].app.HasTitle {
		t.Errorf("an empty app id and title read as set: %+v", windows[2].app)
	}
}

func newTestLysWM(t *testing.T, cfg *config.Config, connector string) *cwsModule {
	t.Helper()
	ctx := newTestContext(t, cfg)
	ctx.Connector = connector
	module, err := createOnHeadlessLoop(config.ModuleWorkspaces, ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	m := module.(*cwsModule)
	t.Cleanup(m.Stop)
	return m
}

func TestLysWMWorkspacesShowTheBarOutputsNumbers(t *testing.T) {
	f := newFakeLysWM(t)
	f.Result(wmipc.KindWorkspaces, lysWMTwoOutputs)
	f.Result(wmipc.KindWindows, lysWMWindows)
	m := newTestLysWM(t, config.Defaults(), "DP-1")
	labels := make([]string, 0, len(m.models))
	for _, model := range m.models {
		labels = append(labels, model.Label)
	}
	if !reflect.DeepEqual(labels, []string{"1", "2"}) {
		t.Errorf("DP-1's bar shows %v, want its workspaces 1 and 2", labels)
	}

	cfg := config.Defaults()
	cfg.Workspaces.MonitorSpecific = false
	if got := len(newTestLysWM(t, cfg, "DP-1").models); got != 3 {
		t.Errorf("monitor-specific off shows %d workspaces, want all 3", got)
	}
}

func TestLysWMWorkspacesClicksDispatch(t *testing.T) {
	f := newFakeLysWM(t)
	f.Result(wmipc.KindWorkspaces, lysWMTwoOutputs)
	cfg := config.Defaults()
	cfg.Workspaces.MiddleClick = config.ParseWorkspaceClickAction("focus:last")
	m := newTestLysWM(t, cfg, "DP-1")
	first := m.strip.Segments().Segment(0)
	router, p := treetest.Pointer(m.strip.Segments(), first, 500, 40)
	router.Press(evdev.BTNLeft, p, 0, widget.NoInputTime)
	router.Release(evdev.BTNLeft, p, widget.NoInputTime)
	f.ExpectDispatch(t, "workspace 1")
	router.Axis(0, 1, 0)
	f.ExpectDispatch(t, "workspace e+1")
	router.Axis(0, -1, 0)
	f.ExpectDispatch(t, "workspace e-1")
	router.Press(evdev.BTNMiddle, p, 0, widget.NoInputTime)
	f.ExpectNoDispatch(t)
	if err := (lysWMBackend{}).focusLast(context.Background()); !errors.Is(err, errNoPreviousWorkspace) {
		t.Errorf("focus:last = %v, want the missing-action error", err)
	}
}

func TestLysWMWorkspacesFollowTheEventStream(t *testing.T) {
	f := newFakeLysWM(t)
	ticks, stop, err := lysWMBackend{wm: f.Client()}.subscribe(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	f.AwaitWatch(t)
	f.Events <- `{"event":"submap","submap":"resize"}`
	f.Events <- `{"event":"workspace","output":"DP-1","workspace":3}`
	waittest.For(t, ticks, "a workspace event's tick")
	select {
	case <-ticks:
		t.Error("the submap event ticked the workspaces too")
	case <-time.After(quietWindow):
	}
}

func TestWindowTitleFollowsLysWMFocus(t *testing.T) {
	f := newFakeLysWM(t)
	f.Result(wmipc.KindActiveWindow, `{"id":4,"app_id":"foot","title":"~"}`)
	cfg := config.Defaults()
	cfg.WindowTitle.Format = "{{ app }}: {{ title }}"
	ctx := newTestContext(t, cfg)
	module, err := createOnHeadlessLoop(config.ModuleWindowTitle, ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	label := findLabel(module.Root())
	waitForText(t, ctx.loop, label, "foot: ~")
	f.AwaitWatch(t)
	f.Result(wmipc.KindActiveWindow, `{"id":5,"app_id":"firefox","title":"Docs"}`)
	f.Events <- `{"event":"focus","window":5}`
	waitForText(t, ctx.loop, label, "firefox: Docs")
	f.Reject(wmipc.KindActiveWindow, wmipc.NotFound("no window has the focus"))
	f.Events <- `{"event":"focus","window":null}`
	waitForText(t, ctx.loop, label, windowTitleLabel(cfg.WindowTitle.Format, "", ""))
}

func TestKeyboardLayoutReadsLysWMsLayoutBeforeAnyEvent(t *testing.T) {
	f := newFakeLysWM(t)
	label, loop := newTestKeyboardLayout(t, config.Defaults())
	if got := onHeadlessLoop(loop, label.Text); got != "English (US)" {
		t.Errorf("before any layout event the label reads %q, want the layout request's English (US)", got)
	}
	f.AwaitWatch(t)
	f.Events <- `{"event":"layout","layout":{"index":1,"name":"German"}}`
	waitForText(t, loop, label, "German")
}

func TestKeyboardLayoutLysWMUnnamedLayoutIsAnError(t *testing.T) {
	f := newFakeLysWM(t)
	f.Result(wmipc.KindLayout, `{"index":2,"name":""}`)
	source, err := keyboardLayoutSource(newTestContext(t, config.Defaults()))
	if err != nil {
		t.Fatal(err)
	}
	defer source.close()
	name, err := source.read()
	if err == nil || !strings.Contains(err.Error(), "layout 2 has no name") {
		t.Errorf("read = %q, %v; want the unnamed-layout error", name, err)
	}
	label, loop := newTestKeyboardLayout(t, config.Defaults())
	if got := onHeadlessLoop(loop, label.Text); got != unknownLayout {
		t.Errorf("an unnamed layout reads %q, want %q", got, unknownLayout)
	}
}

func TestKeyboardLayoutLysWMWithoutALayoutAnswerFails(t *testing.T) {
	f := newFakeLysWM(t)
	f.Result(wmipc.KindLayout, `null`)
	ctx := newTestContext(t, config.Defaults())
	if _, err := keyboardLayoutSource(ctx); err == nil || !strings.Contains(err.Error(), "watch: lys-wm: layout") {
		t.Errorf("the source = %v, want the seed error", err)
	}
	m, err := createOnHeadlessLoop(config.ModuleKeyboardInput, ctx)
	if err != nil {
		t.Fatalf("Create decides nothing from the compositor's answer: %v", err)
	}
	if m.(*keyboardLayout).read {
		t.Error("a compositor without a layout revealed the module")
	}
}

func TestKeybindModeShowsLysWMsSubmapBeforeAnyEvent(t *testing.T) {
	f := newFakeLysWM(t)
	f.Result(wmipc.KindSubmap, `"resize"`)
	ctx := newTestContext(t, config.Defaults())
	module, err := createOnHeadlessLoop(config.ModuleKeybindMode, ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	waitForText(t, ctx.loop, findLabel(module.Root()), "resize")
}

func TestKeybindModeFollowsLysWMSubmaps(t *testing.T) {
	f := newFakeLysWM(t)
	ctx := newTestContext(t, config.Defaults())
	module, err := createOnHeadlessLoop(config.ModuleKeybindMode, ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	label := findLabel(module.Root())
	defaultLabel := keybindModeLabel(config.Defaults().KeybindMode.Format, "")
	waitForText(t, ctx.loop, label, defaultLabel)
	f.AwaitWatch(t)
	f.Events <- `{"event":"submap","submap":"resize"}`
	waitForText(t, ctx.loop, label, "resize")
	f.Events <- `{"event":"submap","submap":""}`
	waitForText(t, ctx.loop, label, defaultLabel)
	if strings.Contains(onHeadlessLoop(ctx.loop, label.Text), "resize") {
		t.Error("the default binds still read as resize")
	}
}

// A click on the keyboard layout asks lys-wm for the next layout, and the
// label follows lys-wm's event, not the click.
func TestKeyboardLayoutClickCyclesThroughLysWM(t *testing.T) {
	f := newFakeLysWM(t)
	ctx := newTestContext(t, config.Defaults())
	module, err := createOnHeadlessLoop(config.ModuleKeyboardInput, ctx)
	if err != nil {
		t.Fatal(err)
	}
	label := findLabel(module.Root())
	f.AwaitWatch(t)
	run := module.(interface{ RunAction(config.ClickAction) })
	run.RunAction(config.Defaults().KeyboardInput.Clicks().LeftClick)
	f.ExpectDispatch(t, "nextlayout")
	if got := onHeadlessLoop(ctx.loop, label.Text); got != "English (US)" {
		t.Errorf("the click moved the label to %q before the compositor said so", got)
	}
	f.Events <- `{"event":"layout","layout":{"index":1,"name":"German"}}`
	waitForText(t, ctx.loop, label, "German")
}

// Any other action on the module is not a layout switch.
func TestKeyboardLayoutOtherActionsDoNotCycle(t *testing.T) {
	f := newFakeLysWM(t)
	ctx := newTestContext(t, config.Defaults())
	module, err := createOnHeadlessLoop(config.ModuleKeyboardInput, ctx)
	if err != nil {
		t.Fatal(err)
	}
	f.AwaitWatch(t)
	run := module.(interface{ RunAction(config.ClickAction) })
	run.RunAction(config.ClickAction{})
	run.RunAction(config.OpenDropdown(config.DropdownAudio))
	f.ExpectNoDispatch(t)
}
