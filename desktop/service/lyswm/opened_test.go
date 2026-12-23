package lyswm_test

import (
	"testing"

	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
)

func TestWatchOpenedDeliversEachOpenedWindowAndEndsWithTheStream(t *testing.T) {
	f := lyswmtest.Start(t)
	w, err := lyswm.WatchOpened(t.Context(), f.Client())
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
	w, err := lyswm.WatchOpened(t.Context(), f.Client())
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
