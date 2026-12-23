package bar

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/compositor"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/shell/service/keytoggles"
)

func TestLockChangesReportsEachChangedKeyWithItsNewState(t *testing.T) {
	for _, c := range []struct {
		name       string
		prev, next wmipc.Locks
		want       []keytoggles.Event
	}{
		{"caps on", wmipc.Locks{}, wmipc.Locks{Caps: true}, []keytoggles.Event{{Key: keytoggles.CapsLock, Active: true}}},
		{"num off", wmipc.Locks{Num: true}, wmipc.Locks{}, []keytoggles.Event{{Key: keytoggles.NumLock}}},
		{"scroll on beside an unchanged num", wmipc.Locks{Num: true}, wmipc.Locks{Num: true, Scroll: true}, []keytoggles.Event{{Key: keytoggles.ScrollLock, Active: true}}},
		{"all three", wmipc.Locks{Caps: true}, wmipc.Locks{Num: true, Scroll: true}, []keytoggles.Event{
			{Key: keytoggles.CapsLock},
			{Key: keytoggles.NumLock, Active: true},
			{Key: keytoggles.ScrollLock, Active: true},
		}},
		{"unchanged", wmipc.Locks{Caps: true, Num: true}, wmipc.Locks{Caps: true, Num: true}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := lockChanges(c.prev, c.next); !slices.Equal(got, c.want) {
				t.Errorf("lockChanges(%+v, %+v) = %+v, want %+v", c.prev, c.next, got, c.want)
			}
		})
	}
}

func TestLockKeySourceIsLysWMsOnLysWM(t *testing.T) {
	f := newFakeLysWM(t)
	stop, err := lockKeySource(compositor.LysWM, f.Client())(func(keytoggles.Event) {})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	f.AwaitWatch(t)
}

func TestLockKeySourceIsEvdevElsewhere(t *testing.T) {
	if got := reflect.ValueOf(lockKeySource(compositor.Sway, wmclient.New(""))).Pointer(); got != reflect.ValueOf(evdevLockKeys).Pointer() {
		t.Error("off lys-wm the lock keys do not come from evdev")
	}
}

func startLysWMLockKeys(t *testing.T, wm *wmclient.Client) <-chan keytoggles.Event {
	t.Helper()
	events := make(chan keytoggles.Event, 8)
	stop, err := lysWMLockKeys(wm, func(e keytoggles.Event) { events <- e })
	if err != nil {
		t.Fatalf("lysWMLockKeys: %v", err)
	}
	t.Cleanup(stop)
	return events
}

func expectLockEvents(t *testing.T, events <-chan keytoggles.Event, want ...keytoggles.Event) {
	t.Helper()
	for _, w := range want {
		if got := waittest.For(t, events, fmt.Sprintf("the lock key %+v", w)); got != w {
			t.Errorf("lock key %+v, want %+v", got, w)
		}
	}
	select {
	case got := <-events:
		t.Errorf("lock key %+v, want nothing more", got)
	case <-time.After(quietWindow):
	}
}

func TestLysWMLockKeysShowChangesNotTheSeed(t *testing.T) {
	f := newFakeLysWM(t)
	f.Result(wmipc.KindLocks, `{"caps":false,"num":true,"scroll":false}`)
	events := startLysWMLockKeys(t, f.Client())
	f.AwaitWatch(t)
	expectLockEvents(t, events)
	f.Events <- `{"event":"locks","locks":{"caps":true,"num":true,"scroll":false}}`
	expectLockEvents(t, events, keytoggles.Event{Key: keytoggles.CapsLock, Active: true})
	f.Events <- `{"event":"locks","locks":{"caps":true,"num":false,"scroll":true}}`
	expectLockEvents(t, events,
		keytoggles.Event{Key: keytoggles.NumLock},
		keytoggles.Event{Key: keytoggles.ScrollLock, Active: true})
	if got := f.Requests(); !slices.Contains(got, `{"request":"locks"}`) {
		t.Errorf("requests = %q, want the locks seed", got)
	}
}

func TestLysWMLockKeysIgnoreOtherEvents(t *testing.T) {
	f := newFakeLysWM(t)
	events := startLysWMLockKeys(t, f.Client())
	f.AwaitWatch(t)
	f.Events <- `{"event":"layout","layout":{"index":1,"name":"German"}}`
	f.Events <- `{"event":"locks","locks":{"caps":false,"num":false,"scroll":false}}`
	expectLockEvents(t, events)
}

func TestLysWMLockKeysFailWithoutALocksSeed(t *testing.T) {
	for _, c := range []struct{ name, answer, want string }{
		{"refused", `{"version":2,"error":{"code":"unknown_request","message":"unknown request"}}`, "lys-wm: locks: unknown request"},
		{"empty", `{"version":2}`, "lys-wm: locks: the answer holds no result"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeLysWM(t)
			f.Answer(wmipc.KindLocks, c.answer)
			stop, err := lysWMLockKeys(f.Client(), func(keytoggles.Event) { t.Error("a failed source reported a lock key") })
			if err == nil {
				stop()
				t.Fatal("lysWMLockKeys succeeded without a locks seed")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
		})
	}
}
