package lyswm_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"

	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
)

const quietWindow = 200 * time.Millisecond

func received(w *lyswm.Watcher) <-chan bool {
	open := make(chan bool, 1)
	go func() {
		_, ok := <-w.Ticks()
		open <- ok
	}()
	return open
}

func awaitTick(t *testing.T, w *lyswm.Watcher) {
	t.Helper()
	if !waittest.For(t, received(w), "a tick") {
		t.Fatal("the stream ended")
	}
}

func awaitEnd(t *testing.T, w *lyswm.Watcher, why string) {
	t.Helper()
	if waittest.For(t, received(w), "the stream to end after "+why) {
		t.Fatalf("ticked after %s", why)
	}
}

func TestNotRunning(t *testing.T) {
	t.Setenv(wmipc.SocketEnv, "")
	if lyswm.IsRunning() {
		t.Fatal("an empty socket variable reads as running")
	}
	if _, err := lyswm.Workspaces(); !errors.Is(err, lyswm.ErrNotRunning) {
		t.Fatalf("Workspaces err = %v", err)
	}
	if err := lyswm.Dispatch("workspace 2"); !errors.Is(err, lyswm.ErrNotRunning) {
		t.Fatalf("Dispatch err = %v", err)
	}
	if _, err := lyswm.Watch(); !errors.Is(err, lyswm.ErrNotRunning) {
		t.Fatalf("Watch err = %v", err)
	}
}

func TestQueriesDecodeTheResults(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Result("workspaces", `[{"id":1,"output":"DP-1","windows":3,"visible":true,"focused":true},{"id":4,"output":"HDMI-A-1","windows":0,"visible":true,"focused":false}]`)
	f.Result("windows", `[{"id":7,"app_id":"foot","title":"~","pid":4242,"workspace":1,"output":"DP-1","rect":{"x":10,"y":20,"width":300,"height":400},"floating":true,"fullscreen":false,"minimized":true,"urgent":true,"unresponsive":false,"focused":true,"content_type":"none","icon":null}]`)
	f.Result("outputs", `[{"name":"DP-1","description":"LG","rect":{"x":0,"y":0,"width":2048,"height":1152},"scale":1.25,"mode":{"width":2560,"height":1440,"refresh_mhz":143912},"workspace":1,"focused":true,"powered":true}]`)
	workspaces, err := lyswm.Workspaces()
	if err != nil {
		t.Fatal(err)
	}
	want := []wmipc.Workspace{{ID: 1, Output: "DP-1", Windows: 3, Visible: true, Focused: true}, {ID: 4, Output: "HDMI-A-1", Visible: true}}
	if !slices.Equal(workspaces, want) {
		t.Fatalf("workspaces = %+v", workspaces)
	}
	windows, err := lyswm.Windows()
	if err != nil {
		t.Fatal(err)
	}
	wantWin := wmipc.Window{ID: 7, AppID: "foot", Title: "~", PID: 4242, Workspace: 1, Output: "DP-1", Rect: wmipc.Rect{X: 10, Y: 20, Width: 300, Height: 400}, Floating: true, Minimized: true, Urgent: true, Focused: true}
	if len(windows) != 1 || windows[0] != wantWin {
		t.Fatalf("windows = %+v", windows)
	}
	outputs, err := lyswm.Outputs()
	if err != nil {
		t.Fatal(err)
	}
	if len(outputs) != 1 || outputs[0].Name != "DP-1" || !outputs[0].Focused || outputs[0].Scale != 1.25 || outputs[0].Rect.Width != 2048 || outputs[0].Mode != (wmipc.Mode{Width: 2560, Height: 1440, RefreshMHz: 143912}) {
		t.Fatalf("outputs = %+v", outputs)
	}
	wantSent := []string{`{"request":"workspaces"}`, `{"request":"windows"}`, `{"request":"outputs"}`}
	if got := f.Requests(); !slices.Equal(got, wantSent) {
		t.Fatalf("requests = %q", got)
	}
}

func TestActiveWindowNullIsNoWindow(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Answer("activewindow", `{"version":1}`)
	if w, ok, err := lyswm.ActiveWindow(); err != nil || ok {
		t.Fatalf("ActiveWindow = %+v, %v, %v; want no window", w, ok, err)
	}
}

func TestActiveWindow(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Result("activewindow", `{"id":3,"app_id":"firefox","title":"Docs","focused":true}`)
	w, ok, err := lyswm.ActiveWindow()
	if err != nil || !ok || w.ID != 3 || w.AppID != "firefox" || w.Title != "Docs" {
		t.Fatalf("ActiveWindow = %+v, %v, %v", w, ok, err)
	}
}

func TestDispatchSendsTheAction(t *testing.T) {
	f := lyswmtest.Start(t)
	if err := lyswm.Dispatch("workspace e+1"); err != nil {
		t.Fatal(err)
	}
	f.ExpectDispatch(t, "workspace e+1")
	if got := f.Requests(); len(got) != 1 || got[0] != `{"request":"dispatch","action":"workspace e+1"}` {
		t.Fatalf("requests = %q", got)
	}
}

func TestDispatchRejected(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Answer("dispatch", `{"version":1,"error":"bad action: unknown action \"teleport\""}`)
	err := lyswm.Dispatch("teleport")
	var rejected *lyswm.RejectedError
	if !errors.As(err, &rejected) || rejected.Request != "dispatch" || !strings.Contains(rejected.Message, "teleport") {
		t.Fatalf("err = %v, want the rejection", err)
	}
}

func TestUnknownVersionIsRefused(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Answer("workspaces", `{"version":2,"result":[]}`)
	f.Answer("watch", `{"version":2}`)
	if _, err := lyswm.Workspaces(); err == nil || !strings.Contains(err.Error(), "version 2") {
		t.Fatalf("Workspaces err = %v, want a version refusal", err)
	}
	if _, err := lyswm.Watch(); err == nil || !strings.Contains(err.Error(), "version 2") {
		t.Fatalf("Watch err = %v, want a version refusal", err)
	}
}

func TestWatchSendsOnlyTheWatchRequest(t *testing.T) {
	f := lyswmtest.Start(t)
	w, err := lyswm.Watch()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if got, want := f.Requests(), []string{`{"request":"watch"}`}; !slices.Equal(got, want) {
		t.Errorf("requests = %q, want %q", got, want)
	}
}

func checkSeed[T comparable](t *testing.T, s lyswm.State[T], kind, seed string, want T) {
	t.Helper()
	f := lyswmtest.Start(t)
	f.Result(kind, seed)
	w, err := lyswm.WatchState(s)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if got := w.Value(); got != want {
		t.Errorf("seeded %s = %+v, want %+v", kind, got, want)
	}
	if got, want := f.Requests(), []string{`{"request":"watch"}`, `{"request":"` + kind + `"}`}; !slices.Equal(got, want) {
		t.Errorf("requests = %q, want %q", got, want)
	}
	select {
	case <-w.Ticks():
		t.Error("seeding ticked")
	case <-time.After(quietWindow):
	}
}

func TestWatchStateSeedsWithoutAnEvent(t *testing.T) {
	t.Run("submap", func(t *testing.T) { checkSeed(t, lyswm.SubmapState, "submap", `"resize"`, "resize") })
	t.Run("layout", func(t *testing.T) {
		checkSeed(t, lyswm.LayoutState, "layout", `{"index":1,"name":"German"}`, wmipc.Layout{Index: 1, Name: "German"})
	})
	t.Run("locks", func(t *testing.T) {
		checkSeed(t, lyswm.LocksState, "locks", `{"caps":false,"num":true,"scroll":false}`, wmipc.Locks{Num: true})
		checkSeed(t, lyswm.ReducedMotionState, "reducedmotion", `true`, true)
	})
}

func checkFollow[T comparable](t *testing.T, s lyswm.State[T], event string, want T) {
	t.Helper()
	f := lyswmtest.Start(t)
	w, err := lyswm.WatchState(s)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	seeded := w.Value()
	f.Events <- `{"event":"focus","window":null}`
	f.Events <- `{"event":"title","window":3,"title":"x"}`
	select {
	case <-w.Ticks():
		t.Fatal("ticked on an event of another kind")
	case <-time.After(quietWindow):
	}
	if got := w.Value(); got != seeded {
		t.Fatalf("another kind's event changed the value to %+v", got)
	}
	f.Events <- event
	awaitTick(t, w.Watcher)
	if got := w.Value(); got != want {
		t.Fatalf("value = %+v, want %+v", got, want)
	}
}

func TestWatchStateFollowsItsEvent(t *testing.T) {
	t.Run("submap", func(t *testing.T) {
		checkFollow(t, lyswm.SubmapState, `{"event":"submap","submap":"resize"}`, "resize")
	})
	t.Run("layout", func(t *testing.T) {
		checkFollow(t, lyswm.LayoutState, `{"event":"layout","layout":{"index":1,"name":"German"}}`, wmipc.Layout{Index: 1, Name: "German"})
	})
	t.Run("locks", func(t *testing.T) {
		checkFollow(t, lyswm.LocksState, `{"event":"locks","locks":{"caps":true,"num":true,"scroll":false}}`, wmipc.Locks{Caps: true, Num: true})
		checkFollow(t, lyswm.ReducedMotionState, `{"event":"reducedmotion","reduced_motion":true}`, true)
	})
}

func TestWatchStateEventAfterTheStreamOpensWinsOverTheSeed(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Events <- `{"event":"locks","locks":{"caps":true,"num":false,"scroll":true}}`
	w, err := lyswm.WatchState(lyswm.LocksState)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	awaitTick(t, w.Watcher)
	if l := w.Value(); l != (wmipc.Locks{Caps: true, Scroll: true}) {
		t.Errorf("locks = %+v, want the event's Caps and Scroll Lock over the seeded all off", l)
	}
}

func checkSeedFails[T any](t *testing.T, s lyswm.State[T], request, answer, want string) {
	t.Helper()
	f := lyswmtest.Start(t)
	f.Answer(request, answer)
	w, err := lyswm.WatchState(s)
	if err == nil {
		w.Close()
		t.Fatal("WatchState succeeded without a seed")
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("WatchState err = %v, want %q", err, want)
	}
}

func TestWatchStateFailsWhenTheSeedFails(t *testing.T) {
	rejected := `{"version":1,"error":"unknown request"}`
	t.Run("submap rejected", func(t *testing.T) {
		checkSeedFails(t, lyswm.SubmapState, "submap", rejected, "seed the submap: lys-wm rejected submap: unknown request")
	})
	t.Run("submap null", func(t *testing.T) {
		checkSeedFails(t, lyswm.SubmapState, "submap", `{"version":1,"result":null}`, "seed the submap: lys-wm: submap answered no result")
	})
	t.Run("layout rejected", func(t *testing.T) {
		checkSeedFails(t, lyswm.LayoutState, "layout", rejected, "seed the layout: lys-wm rejected layout: unknown request")
	})
	t.Run("layout missing", func(t *testing.T) {
		checkSeedFails(t, lyswm.LayoutState, "layout", `{"version":1}`, "seed the layout: lys-wm: layout answered no result")
	})
	t.Run("locks rejected", func(t *testing.T) {
		checkSeedFails(t, lyswm.LocksState, "locks", rejected, "seed the locks: lys-wm rejected locks: unknown request")
	})
	t.Run("locks null", func(t *testing.T) {
		checkSeedFails(t, lyswm.LocksState, "locks", `{"version":1,"result":null}`, "seed the locks: lys-wm: locks answered no result")
	})
}

func TestWatchTicksOnlyOnItsKinds(t *testing.T) {
	f := lyswmtest.Start(t)
	w, err := lyswm.Watch(wmipc.EventFocus)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	f.Events <- `{"event":"title","window":3,"title":"x"}`
	f.Events <- `{"event":"layout","layout":{"index":2,"name":"French"}}`
	select {
	case <-w.Ticks():
		t.Fatal("ticked on an event it does not follow")
	case <-time.After(quietWindow):
	}
	f.Events <- `{"event":"focus","window":null}`
	awaitTick(t, w)
}

func TestWatchEndsOnAMalformedLine(t *testing.T) {
	f := lyswmtest.Start(t)
	w, err := lyswm.Watch()
	if err != nil {
		t.Fatal(err)
	}
	logged := logtest.Capture(t)
	f.Events <- `not json`
	awaitEnd(t, w, "a malformed line")
	if !strings.Contains(logged.String(), "not json") {
		t.Errorf("the stream ended without saying why: %q", logged.String())
	}
}

// Closing a stream is not a failure to report.
func TestWatchClosedLogsNothing(t *testing.T) {
	lyswmtest.Start(t)
	w, err := lyswm.Watch()
	if err != nil {
		t.Fatal(err)
	}
	logged := logtest.Capture(t)
	w.Close()
	waittest.For(t, w.Ticks(), "the stream to end")
	if logged.String() != "" {
		t.Errorf("logged %q", logged.String())
	}
}

func TestWatchEndsWhenClosed(t *testing.T) {
	lyswmtest.Start(t)
	w, err := lyswm.Watch()
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	awaitEnd(t, w, "Close")
}

func TestFollowReducedMotionSeedsFollowsAndSaysWhenItEnds(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Result("reducedmotion", `true`)
	seen := make(chan bool, 4)
	gone := make(chan struct{})
	stop, err := lyswm.FollowReducedMotion(func(on bool) { seen <- on }, func() { close(gone) })
	if err != nil {
		t.Fatal(err)
	}
	expect := func(want bool) {
		t.Helper()
		if got := waittest.For(t, seen, "a call of set"); got != want {
			t.Fatalf("set(%v), want %v", got, want)
		}
	}
	expect(true)
	f.Events <- `{"event":"reducedmotion","reduced_motion":false}`
	expect(false)
	stop()
	waittest.For(t, gone, "gone to be called as the stream ended")
}

func TestWatchTitlesDropsHiddenWindows(t *testing.T) {
	f := lyswmtest.Start(t)
	announced := make(chan struct{}, 4)
	w, err := lyswm.WatchTitles(func(window uint64) bool { return window == 9 }, func() { announced <- struct{}{} }, wmipc.EventWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	f.AwaitWatch(t)
	announcedTick := func(what string) {
		t.Helper()
		if len(announced) != 1 {
			t.Errorf("%s: %d announcements ahead of its tick", what, len(announced))
		}
		<-announced
	}
	ticks := func(what string) {
		t.Helper()
		waittest.For(t, w.Ticks(), "a tick for "+what)
		announcedTick(what)
	}
	quiet := func(what string) {
		t.Helper()
		select {
		case <-w.Ticks():
			t.Errorf("%s ticked", what)
			announcedTick(what)
		case <-time.After(quietWindow):
		}
	}
	f.Events <- `{"event":"title","window":9,"title":"hidden"}`
	quiet("a hidden window's title")
	f.Events <- `{"event":"title","window":4,"title":"shown"}`
	ticks("a shown window's title")
	f.Events <- `{"event":"workspace","output":"DP-1","workspace":3}`
	ticks("a workspace")
	f.Events <- `{"event":"submap","submap":"resize"}`
	quiet("another kind")
}

func TestWatchSurvivesAnEventWithAWindowObject(t *testing.T) {
	f := lyswmtest.Start(t)
	w, err := lyswm.WatchState(lyswm.LayoutState)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	f.AwaitWatch(t)
	f.Events <- `{"event":"open","window":{"id":7,"app_id":"foot"}}`
	f.Events <- `{"event":"focus","window":null}`
	f.Events <- `{"event":"layout","layout":{"index":1,"name":"German"}}`
	awaitTick(t, w.Watcher)
	if got := w.Value(); got.Name != "German" {
		t.Errorf("the layout reads %q", got.Name)
	}
}

func TestWindowsReadTheirStackingOrder(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Result("windows", `[{"id":1,"output":"DP-1","stack":2},{"id":2,"output":"DP-1"},{"id":3,"output":"DP-2","stack":0},{"id":4,"output":"DP-1","stack":0},{"id":5,"output":"DP-1","stack":null}]`)
	windows, err := lyswm.Windows()
	if err != nil {
		t.Fatal(err)
	}
	if windows[0].Stack == nil || *windows[0].Stack != 2 {
		t.Errorf("window 1 stack = %v, want 2", windows[0].Stack)
	}
	if windows[1].Stack != nil || windows[4].Stack != nil {
		t.Error("a window no output shows read a stack index")
	}
	var ids []uint64
	for _, w := range lyswm.Stacked(windows) {
		ids = append(ids, w.ID)
	}
	if want := []uint64{3, 4, 1}; !slices.Equal(ids, want) {
		t.Errorf("stacked %v, want %v: the shown ones front to back, oldest first on a tie", ids, want)
	}
	if len(windows) != 5 {
		t.Errorf("Stacked changed the list it was given: %d windows", len(windows))
	}
}

func TestWatchTicksOnStackEvents(t *testing.T) {
	f := lyswmtest.Start(t)
	w, err := lyswm.Watch(wmipc.EventStack)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	f.Events <- `{"event":"focus","window":3}`
	select {
	case <-w.Ticks():
		t.Fatal("ticked on an event it does not follow")
	case <-time.After(quietWindow):
	}
	f.Events <- `{"event":"stack","window":3,"stack":null}`
	awaitTick(t, w)
}

func TestVirtualOutputsAreCreatedAndRemoved(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Result("createoutput", `{"name":"VIRT-1"}`)
	f.Answer("removeoutput", `{"version":1}`)
	name, err := lyswm.CreateOutput(wmipc.Mode{Width: 1920, Height: 1080, RefreshMHz: 60000}, 1)
	if err != nil || name != "VIRT-1" {
		t.Fatalf("CreateOutput = %q, %v", name, err)
	}
	if err := lyswm.RemoveOutput(name); err != nil {
		t.Fatal(err)
	}
	want := []string{`{"request":"createoutput","mode":{"width":1920,"height":1080,"refresh_mhz":60000},"scale":1}`, `{"request":"removeoutput","name":"VIRT-1"}`}
	if got := f.Requests(); !slices.Equal(got, want) {
		t.Fatalf("requests = %q", got)
	}
	f.Result("createoutput", `{}`)
	if _, err := lyswm.CreateOutput(wmipc.Mode{Width: 1, Height: 1, RefreshMHz: 1}, 0); err == nil {
		t.Fatal("an answer without a name gave an output")
	}
	f.Answer("removeoutput", `{"version":1,"error":"compositor: remove output DP-1: only virtual outputs can be removed"}`)
	var rejected *lyswm.RejectedError
	if err := lyswm.RemoveOutput("DP-1"); !errors.As(err, &rejected) || !strings.Contains(rejected.Message, "only virtual outputs") {
		t.Fatalf("removing a monitor: %v", err)
	}
}

func TestVirtualOutputsAreOfferedByALysWMThatKnowsThem(t *testing.T) {
	f := lyswmtest.Start(t)
	if offered, err := lyswm.OffersVirtualOutputs(); err != nil || offered {
		t.Fatalf("a lys-wm without createoutput offers virtual outputs: %v, %v", offered, err)
	}
	f.Answer("createoutput", `{"version":1,"error":"ipc: bad request: createoutput needs a mode with a width, a height and a refresh_mhz above 0"}`)
	if offered, err := lyswm.OffersVirtualOutputs(); err != nil || !offered {
		t.Fatalf("a lys-wm with createoutput does not offer virtual outputs: %v, %v", offered, err)
	}
	f.Result("createoutput", `{"name":"VIRT-1"}`)
	if _, err := lyswm.OffersVirtualOutputs(); err == nil {
		t.Fatal("a probe that made an output passed")
	}
	t.Setenv(wmipc.SocketEnv, "")
	if offered, err := lyswm.OffersVirtualOutputs(); !errors.Is(err, lyswm.ErrNotRunning) || offered {
		t.Fatalf("without lys-wm: %v, %v", offered, err)
	}
}

func TestDispatchBatchSendsTheActionsInOrder(t *testing.T) {
	f := lyswmtest.Start(t)
	if err := lyswm.DispatchBatch("focuswindow 7", "movetoworkspace 3"); err != nil {
		t.Fatal(err)
	}
	f.ExpectDispatch(t, "focuswindow 7")
	f.ExpectDispatch(t, "movetoworkspace 3")
	if got := f.Requests(); len(got) != 1 || got[0] != `{"request":"dispatch","actions":["focuswindow 7","movetoworkspace 3"]}` {
		t.Fatalf("requests = %q", got)
	}
}

func TestDispatchBatchWithoutActionsSendsNothing(t *testing.T) {
	f := lyswmtest.Start(t)
	if err := lyswm.DispatchBatch(); err == nil {
		t.Fatal("an empty batch succeeded")
	}
	if got := f.Requests(); len(got) != 0 {
		t.Fatalf("requests = %q, want none", got)
	}
}

func TestBindsAndNamedWorkspacesDecode(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Result("binds", `[{"submap":"","chord":"SUPER","action":"global shell:launcher","description":"Open the launcher","flags":["release"],"cooldown_ms":150},{"submap":"resize","chord":"Escape","action":"submap reset","description":"","flags":[]}]`)
	f.Result("workspaces", `[{"id":2,"name":"web","output":"DP-1","windows":1,"visible":false,"focused":false}]`)
	binds, err := lyswm.Binds()
	if err != nil {
		t.Fatal(err)
	}
	want := []wmipc.Bind{
		{Chord: "SUPER", Action: "global shell:launcher", Description: "Open the launcher"},
		{Submap: "resize", Chord: "Escape", Action: "submap reset"},
	}
	if !slices.Equal(binds, want) {
		t.Fatalf("binds = %+v", binds)
	}
	workspaces, err := lyswm.Workspaces()
	if err != nil || len(workspaces) != 1 || workspaces[0].Name != "web" {
		t.Fatalf("workspaces = %+v, %v", workspaces, err)
	}
}

func TestBindsWithoutLysWM(t *testing.T) {
	t.Setenv(wmipc.SocketEnv, "")
	if _, err := lyswm.Binds(); !errors.Is(err, lyswm.ErrNotRunning) {
		t.Fatalf("Binds err = %v", err)
	}
}

func TestKeyboardLayoutsDecodeAndSwitchLayoutDispatchesTheIndex(t *testing.T) {
	f := lyswmtest.Start(t)
	if got, err := lyswm.KeyboardLayouts(); err != nil || !slices.Equal(got.Names, []string{"English (US)"}) || got.Active != 0 {
		t.Fatalf("the fake's default keyboard layouts = %+v, %v", got, err)
	}
	f.KeyboardLayouts(t, wmipc.KeyboardLayouts{Names: []string{"English (US)", "German"}, Active: 1})
	got, err := lyswm.KeyboardLayouts()
	if err != nil || !slices.Equal(got.Names, []string{"English (US)", "German"}) || got.Active != 1 {
		t.Fatalf("KeyboardLayouts = %+v, %v", got, err)
	}
	w, err := lyswm.WatchState(lyswm.LayoutState)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Close)
	if layout := w.Value(); layout != (wmipc.Layout{Index: 1, Name: "German"}) {
		t.Fatalf("the layout beside them = %+v", layout)
	}
	if err := lyswm.SwitchLayout(1); err != nil {
		t.Fatal(err)
	}
	f.ExpectDispatch(t, "switchlayout 1")
}

func TestKeyboardLayoutsAndSwitchLayoutRefused(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Answer("keyboardlayouts", `{"version":1,"error":"unknown request"}`)
	f.Answer("dispatch", `{"version":1,"error":"compositor: switchlayout 2: xkb: no layout 2: the keymap has 2"}`)
	var rejected *lyswm.RejectedError
	if _, err := lyswm.KeyboardLayouts(); !errors.As(err, &rejected) || rejected.Request != "keyboardlayouts" {
		t.Fatalf("KeyboardLayouts from a lys-wm without the query: %v, want the rejection", err)
	}
	if err := lyswm.SwitchLayout(2); !errors.As(err, &rejected) || !strings.Contains(rejected.Message, "no layout 2") {
		t.Fatalf("SwitchLayout past the last: %v, want the rejection", err)
	}
	f.Answer("keyboardlayouts", `{"version":1}`)
	if _, err := lyswm.KeyboardLayouts(); err == nil || !strings.Contains(err.Error(), "keyboardlayouts answered no result") {
		t.Fatalf("KeyboardLayouts without a result: %v", err)
	}
}

func TestOutputRolesDispatchTheirActions(t *testing.T) {
	f := lyswmtest.Start(t)
	for _, tc := range []struct {
		call func() error
		want string
	}{
		{func() error { return lyswm.Mirror("HDMI-A-1", "eDP-1") }, "mirror HDMI-A-1 eDP-1"},
		{func() error { return lyswm.Unmirror("HDMI-A-1") }, "unmirror HDMI-A-1"},
		{func() error { return lyswm.SetPrimaryOutput("DP-1") }, "primaryoutput DP-1"},
		{lyswm.ClearPrimaryOutput, "clearprimaryoutput"},
	} {
		if err := tc.call(); err != nil {
			t.Fatalf("%s: %v", tc.want, err)
		}
		f.ExpectDispatch(t, tc.want)
	}
}

func TestOutputRoleRefusalsAreTold(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Reject(t, "dispatch", fmt.Errorf("compositor: mirror eDP-1 HDMI-A-1: %w", wmipc.ErrNoOutputLit))
	err := lyswm.Mirror("eDP-1", "HDMI-A-1")
	var rejected *lyswm.RejectedError
	if !errors.Is(err, wmipc.ErrNoOutputLit) || !errors.As(err, &rejected) {
		t.Fatalf("a mirror leaving no output lit: %v, want wmipc.ErrNoOutputLit over the rejection", err)
	}
	f.Reject(t, "dispatch", errors.New(`compositor: primaryoutput DP-9: no output "DP-9"`))
	err = lyswm.SetPrimaryOutput("DP-9")
	if errors.Is(err, wmipc.ErrNoOutputLit) || !errors.As(err, &rejected) || !strings.Contains(rejected.Message, `no output "DP-9"`) {
		t.Fatalf("a primary output that is not there: %v, want only the rejection", err)
	}
}

func TestOutputsDecodeMirrorsAndThePrimary(t *testing.T) {
	f := lyswmtest.Start(t)
	want := []wmipc.Output{{Name: "eDP-1", Primary: true}, {Name: "HDMI-A-1", MirrorOf: "eDP-1"}}
	f.Outputs(t, want)
	got, err := lyswm.Outputs()
	if err != nil || len(got) != 2 || got[0].Name != "eDP-1" || !got[0].Primary || got[1].MirrorOf != "eDP-1" || got[0].MirrorOf != "" {
		t.Fatalf("Outputs = %+v, %v, want %+v", got, err, want)
	}
}
