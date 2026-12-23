package lyswm_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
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

func TestAWatchWithoutLysWMIsNotRunning(t *testing.T) {
	if _, err := lyswm.Watch(t.Context(), wmclient.New("")); !errors.Is(err, wmclient.ErrNotRunning) {
		t.Fatalf("Watch err = %v", err)
	}
	stop, err := lyswm.FollowReducedMotion(t.Context(), wmclient.New(""), func(bool) { t.Error("set was called") }, func() { t.Error("gone was called") })
	if err != nil {
		t.Fatal(err)
	}
	stop()
}

func TestAWatchOfAnotherProtocolVersionIsRefused(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Answer(wmipc.KindWatch, `{"version":1}`)
	_, err := lyswm.Watch(t.Context(), f.Client())
	if other, ok := errors.AsType[*wmclient.VersionError](err); !ok || other.Server != 1 {
		t.Fatalf("Watch err = %v, want a version refusal", err)
	}
}

func TestWatchSendsOnlyTheWatchRequest(t *testing.T) {
	f := lyswmtest.Start(t)
	w, err := lyswm.Watch(t.Context(), f.Client())
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if got, want := f.Requests(), []string{`{"request":"watch"}`}; !slices.Equal(got, want) {
		t.Errorf("requests = %q, want %q", got, want)
	}
}

func checkSeed[T comparable](t *testing.T, s lyswm.State[T], kind wmipc.Kind, seed string, want T) {
	t.Helper()
	f := lyswmtest.Start(t)
	f.Result(kind, seed)
	w, err := lyswm.WatchState(t.Context(), f.Client(), s)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if got := w.Value(); got != want {
		t.Errorf("seeded %s = %+v, want %+v", kind, got, want)
	}
	if got, want := f.Requests(), []string{`{"request":"watch","params":{"kinds":["` + string(kind) + `"]}}`, `{"request":"` + string(kind) + `"}`}; !slices.Equal(got, want) {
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
		checkSeed(t, lyswm.ReducedMotionState, "reduced_motion", `true`, true)
	})
}

func checkFollow[T comparable](t *testing.T, s lyswm.State[T], event string, want T) {
	t.Helper()
	f := lyswmtest.Start(t)
	w, err := lyswm.WatchState(t.Context(), f.Client(), s)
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
		checkFollow(t, lyswm.ReducedMotionState, `{"event":"reduced_motion","reduced_motion":true}`, true)
	})
}

func TestWatchStateEventAfterTheStreamOpensWinsOverTheSeed(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Events <- `{"event":"locks","locks":{"caps":true,"num":false,"scroll":true}}`
	w, err := lyswm.WatchState(t.Context(), f.Client(), lyswm.LocksState)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	awaitTick(t, w.Watcher)
	if l := w.Value(); l != (wmipc.Locks{Caps: true, Scroll: true}) {
		t.Errorf("locks = %+v, want the event's Caps and Scroll Lock over the seeded all off", l)
	}
}

func checkSeedFails[T any](t *testing.T, s lyswm.State[T], kind wmipc.Kind, answer, want string) {
	t.Helper()
	f := lyswmtest.Start(t)
	f.Answer(kind, answer)
	w, err := lyswm.WatchState(t.Context(), f.Client(), s)
	if err == nil {
		w.Close()
		t.Fatal("WatchState succeeded without a seed")
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("WatchState err = %v, want %q", err, want)
	}
}

func TestWatchStateFailsWhenTheSeedFails(t *testing.T) {
	rejected := `{"version":2,"error":{"code":"unknown_request","message":"unknown request"}}`
	t.Run("submap rejected", func(t *testing.T) {
		checkSeedFails(t, lyswm.SubmapState, "submap", rejected, "lys-wm: watch: lys-wm: submap: unknown request")
	})
	t.Run("submap null", func(t *testing.T) {
		checkSeedFails(t, lyswm.SubmapState, "submap", `{"version":2,"result":null}`, "lys-wm: watch: lys-wm: submap: the answer holds no result")
	})
	t.Run("layout rejected", func(t *testing.T) {
		checkSeedFails(t, lyswm.LayoutState, "layout", rejected, "lys-wm: watch: lys-wm: layout: unknown request")
	})
	t.Run("layout missing", func(t *testing.T) {
		checkSeedFails(t, lyswm.LayoutState, "layout", `{"version":2}`, "lys-wm: watch: lys-wm: layout: the answer holds no result")
	})
	t.Run("locks rejected", func(t *testing.T) {
		checkSeedFails(t, lyswm.LocksState, "locks", rejected, "lys-wm: watch: lys-wm: locks: unknown request")
	})
	t.Run("locks null", func(t *testing.T) {
		checkSeedFails(t, lyswm.LocksState, "locks", `{"version":2,"result":null}`, "lys-wm: watch: lys-wm: locks: the answer holds no result")
	})
}

func TestWatchTicksOnlyOnItsKinds(t *testing.T) {
	f := lyswmtest.Start(t)
	w, err := lyswm.Watch(t.Context(), f.Client(), wmipc.EventFocus)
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
	w, err := lyswm.Watch(t.Context(), f.Client())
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
	f := lyswmtest.Start(t)
	w, err := lyswm.Watch(t.Context(), f.Client())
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
	f := lyswmtest.Start(t)
	w, err := lyswm.Watch(t.Context(), f.Client())
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	awaitEnd(t, w, "Close")
}

func TestFollowReducedMotionSeedsFollowsAndSaysWhenItEnds(t *testing.T) {
	f := lyswmtest.Start(t)
	f.Result("reduced_motion", `true`)
	seen := make(chan bool, 4)
	gone := make(chan struct{})
	stop, err := lyswm.FollowReducedMotion(t.Context(), f.Client(), func(on bool) { seen <- on }, func() { close(gone) })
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
	f.Events <- `{"event":"reduced_motion","reduced_motion":false}`
	expect(false)
	stop()
	waittest.For(t, gone, "gone to be called as the stream ended")
}

func TestWatchTitlesDropsHiddenWindows(t *testing.T) {
	f := lyswmtest.Start(t)
	announced := make(chan struct{}, 4)
	w, err := lyswm.WatchTitles(t.Context(), f.Client(), func(window wmipc.WindowID) bool { return window == 9 }, func() { announced <- struct{}{} }, wmipc.EventWorkspace)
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
	w, err := lyswm.WatchState(t.Context(), f.Client(), lyswm.LayoutState)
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
	windows, err := f.Client().Windows(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if windows[0].Stack == nil || *windows[0].Stack != 2 {
		t.Errorf("window 1 stack = %v, want 2", windows[0].Stack)
	}
	if windows[1].Stack != nil || windows[4].Stack != nil {
		t.Error("a window no output shows read a stack index")
	}
	var ids []wmipc.WindowID
	for _, w := range lyswm.Stacked(windows) {
		ids = append(ids, w.ID)
	}
	if want := []wmipc.WindowID{3, 4, 1}; !slices.Equal(ids, want) {
		t.Errorf("stacked %v, want %v: the shown ones front to back, oldest first on a tie", ids, want)
	}
	if len(windows) != 5 {
		t.Errorf("Stacked changed the list it was given: %d windows", len(windows))
	}
}

func TestWatchTicksOnStackEvents(t *testing.T) {
	f := lyswmtest.Start(t)
	w, err := lyswm.Watch(t.Context(), f.Client(), wmipc.EventStack)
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
