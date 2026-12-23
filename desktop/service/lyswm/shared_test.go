package lyswm_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
)

const watchRequest = `{"request":"watch"`

func streamsAsked(f *lyswmtest.WM) int {
	return len(slices.DeleteFunc(f.Requests(), func(r string) bool { return !strings.HasPrefix(r, watchRequest) }))
}

func TestTheWatchersOfOneClientShareAStream(t *testing.T) {
	f := lyswmtest.Start(t)
	wm := f.Client()
	var windows []*lyswm.WindowsWatcher
	for range 10 {
		w, err := lyswm.WatchWindows(t.Context(), wm, windowChanges...)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		windows = append(windows, w)
	}
	f.Open(t, wmipc.Window{ID: 7, AppID: "foot"})
	for _, w := range windows {
		awaitWindows(t, w, func(ws []wmipc.Window) bool { return len(ws) == 1 && ws[0].AppID == "foot" })
	}
	if n := streamsAsked(f); n != 1 {
		t.Errorf("ten watchers opened %d streams", n)
	}
}

func TestAWatcherThatJoinsLateStartsFromTheStateOfNow(t *testing.T) {
	f := lyswmtest.Start(t)
	wm := f.Client()
	first, err := lyswm.WatchState(t.Context(), wm, lyswm.SubmapState)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	f.Result(wmipc.KindSubmap, `"resize"`)
	f.Events <- `{"event":"submap","submap":"resize"}`
	awaitTick(t, first.Watcher)

	late, err := lyswm.WatchState(t.Context(), wm, lyswm.SubmapState)
	if err != nil {
		t.Fatal(err)
	}
	defer late.Close()
	if got := late.Value(); got != "resize" {
		t.Errorf("a late watcher starts at %q", got)
	}

	free := f.Hold(wmipc.KindSubmap)
	defer free()
	type watched struct {
		w   *lyswm.StateWatcher[string]
		err error
	}
	joined := make(chan watched, 1)
	go func() {
		w, err := lyswm.WatchState(t.Context(), wm, lyswm.SubmapState)
		joined <- watched{w, err}
	}()
	waittest.Until(t, func() bool { return len(f.Requests()) == 4 }, "the seed's request")
	f.Events <- `{"event":"submap","submap":"move"}`
	awaitTick(t, first.Watcher)
	free()
	during := waittest.For(t, joined, "the watcher to join")
	if during.err != nil {
		t.Fatal(during.err)
	}
	defer during.w.Close()
	if got := during.w.Value(); got != "move" {
		t.Errorf("an event during the seed left %q, want the event's over the older answer", got)
	}
	if n := streamsAsked(f); n != 1 {
		t.Errorf("late watchers opened %d streams more", n-1)
	}
}

func TestEveryWatcherIsRebuiltWhenTheStreamComesBack(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Result(wmipc.KindWindows, `[{"id":1,"app_id":"foot"},{"id":2,"app_id":"mpv"}]`)
	f.Result(wmipc.KindOutputs, `[{"name":"DP-1","primary":true}]`)
	f.Result(wmipc.KindSubmap, `"resize"`)
	wm := f.Client()
	windows, err := lyswm.WatchWindows(t.Context(), wm, windowChanges...)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.Close()
	outputs, err := lyswm.WatchOutputs(t.Context(), wm)
	if err != nil {
		t.Fatal(err)
	}
	defer outputs.Close()
	submap, err := lyswm.WatchState(t.Context(), wm, lyswm.SubmapState)
	if err != nil {
		t.Fatal(err)
	}
	defer submap.Close()
	workspaces, err := lyswm.Watch(t.Context(), wm, wmipc.EventWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	defer workspaces.Close()

	f.Result(wmipc.KindWindows, `[{"id":3,"app_id":"foot"}]`)
	f.Result(wmipc.KindOutputs, `[{"name":"eDP-1"}]`)
	f.Result(wmipc.KindSubmap, `""`)
	logged := logtest.Capture(t)
	f.HangUp(t)
	for _, w := range []*lyswm.Watcher{windows.Watcher, outputs.Watcher, submap.Watcher, workspaces} {
		awaitTick(t, w)
	}
	if got := windows.Windows(); len(got) != 1 || got[0].ID != 3 {
		t.Errorf("windows %+v, want only the one lys-wm has now", got)
	}
	if got := outputs.Primary(); got != "" {
		t.Errorf("primary %q, want none", got)
	}
	if got := submap.Value(); got != "" {
		t.Errorf("submap %q, want none", got)
	}
	f.Events <- `{"event":"workspace","output":"eDP-1","workspace":3}`
	awaitTick(t, workspaces)
	if n := streamsAsked(f); n != 2 {
		t.Errorf("the watchers asked for %d streams, want the first and one more", n)
	}
	if logged.String() != "" {
		t.Errorf("logged %q", logged.String())
	}
}

func TestAWatcherNoOneReadsHoldsUpNoOther(t *testing.T) {
	f := lyswmtest.Start(t)
	wm := f.Client()
	idle, err := lyswm.WatchOpened(t.Context(), wm)
	if err != nil {
		t.Fatal(err)
	}
	defer idle.Close()
	unread, err := lyswm.WatchState(t.Context(), wm, lyswm.SubmapState)
	if err != nil {
		t.Fatal(err)
	}
	defer unread.Close()
	layout, err := lyswm.WatchState(t.Context(), wm, lyswm.LayoutState)
	if err != nil {
		t.Fatal(err)
	}
	defer layout.Close()
	logged := logtest.Capture(t)
	const opened = 300
	for id := range wmipc.WindowID(opened) {
		f.Open(t, wmipc.Window{ID: id + 1})
		f.Events <- `{"event":"submap","submap":"resize"}`
	}
	f.Events <- `{"event":"layout","layout":{"index":1,"name":"German"}}`
	awaitTick(t, layout.Watcher)
	if got := unread.Value(); got != "resize" {
		t.Errorf("a watcher whose ticks nobody takes has %q", got)
	}
	var taken []wmipc.WindowID
	for w := range idle.Opened() {
		taken = append(taken, w.ID)
	}
	if len(taken) == 0 || len(taken) >= opened || !slices.IsSorted(taken) {
		t.Errorf("a watcher %d windows behind kept %d and stayed", opened, len(taken))
	}
	if !strings.Contains(logged.String(), "no one takes them") {
		t.Errorf("it ended without saying why: %q", logged.String())
	}
}
