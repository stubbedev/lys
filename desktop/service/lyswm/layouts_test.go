package lyswm_test

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"

	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
)

var twoTiles = wmipc.WorkspaceLayout{
	Workspace: 2, Output: "DP-1",
	Tiled: &wmipc.TreeGroup{Layout: "h", Children: []wmipc.TreeChild{
		{Ratio: 1, Window: 4},
		{Ratio: 1, Group: &wmipc.TreeGroup{Layout: "tab", Children: []wmipc.TreeChild{{Ratio: 1, Window: 5}}}},
	}},
	Floating: []wmipc.FloatingWindow{{Window: 6, Rect: wmipc.Rect{X: 1, Y: 2, Width: 30, Height: 40}}},
}

func TestWorkspaceLayoutsDecodeTheTreesAndFloatingWindows(t *testing.T) {
	f := lyswmtest.Start(t)
	if got, err := lyswm.WorkspaceLayouts(); err != nil || len(got) != 0 {
		t.Fatalf("with none: %+v, %v", got, err)
	}
	f.WorkspaceLayouts(t, []wmipc.WorkspaceLayout{twoTiles})
	got, err := lyswm.WorkspaceLayouts()
	if err != nil || !reflect.DeepEqual(got, []wmipc.WorkspaceLayout{twoTiles}) {
		t.Fatalf("WorkspaceLayouts = %+v, %v", got, err)
	}
}

func TestSetWorkspaceLayoutSendsTheLayout(t *testing.T) {
	f := lyswmtest.Start(t)
	if err := lyswm.SetWorkspaceLayout(twoTiles); err != nil {
		t.Fatal(err)
	}
	if got := f.ExpectWorkspaceLayout(t); !reflect.DeepEqual(got, twoTiles) {
		t.Fatalf("sent %+v, want %+v", got, twoTiles)
	}
}

func TestARefusedWorkspaceLayoutSaysWhy(t *testing.T) {
	f := lyswmtest.Start(t)
	for _, reason := range []error{wmipc.ErrLayoutStale, wmipc.ErrLayoutImpossible} {
		f.Reject(t, string(wmipc.KindSetWorkspaceLayout), fmt.Errorf("wm: setworkspacelayout 2: %w: window 7", reason))
		err := lyswm.SetWorkspaceLayout(twoTiles)
		var rejected *lyswm.RejectedError
		if !errors.Is(err, reason) || !errors.As(err, &rejected) {
			t.Errorf("refused for %v: %v", reason, err)
		}
	}
	f.Reject(t, string(wmipc.KindSetWorkspaceLayout), errors.New("ipc: bad request"))
	if err := lyswm.SetWorkspaceLayout(twoTiles); err == nil || errors.Is(err, wmipc.ErrLayoutStale) || errors.Is(err, wmipc.ErrLayoutImpossible) {
		t.Fatalf("another refusal: %v", err)
	}
}

func TestWatchOpenedDeliversEachOpenedWindowAndEndsWithTheStream(t *testing.T) {
	f := lyswmtest.Start(t)
	w, err := lyswm.WatchOpened()
	if err != nil {
		t.Fatal(err)
	}
	f.AwaitWatch(t)
	f.Events <- `{"event":"title","window":3,"title":"x"}`
	f.Open(t, wmipc.Window{ID: 7, AppID: "foot"})
	f.Open(t, wmipc.Window{ID: 8, AppID: "mpv"})
	for _, want := range []wmipc.Window{{ID: 7, AppID: "foot"}, {ID: 8, AppID: "mpv"}} {
		if got := waittest.For(t, w.Opened(), "an opened window"); got != want {
			t.Fatalf("opened %+v, want %+v", got, want)
		}
	}
	w.Close()
	if got, open := waittest.Receive(t, w.Opened(), "the opened windows to end"); open {
		t.Fatalf("opened %+v after Close", got)
	}
}

func TestClosingAWatchOfOpenedWindowsNoOneReadsEndsIt(t *testing.T) {
	f := lyswmtest.Start(t)
	w, err := lyswm.WatchOpened()
	if err != nil {
		t.Fatal(err)
	}
	f.AwaitWatch(t)
	f.Open(t, wmipc.Window{ID: 7, AppID: "foot"})
	f.Open(t, wmipc.Window{ID: 8, AppID: "foot"})
	w.Close()
	for range 3 {
		if _, open := waittest.Receive(t, w.Opened(), "the opened windows to end"); !open {
			return
		}
	}
	t.Fatal("the opened windows did not end after Close")
}
