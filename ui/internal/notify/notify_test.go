package notify

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

var started = time.Date(2026, 3, 4, 5, 6, 7, 8, time.FixedZone("UTC+9", 9*60*60))

func TestNotificationIDsAreStampedInUTCAndCounted(t *testing.T) {
	n := NewWithDial(func() (Bus, error) { return nil, errors.New("no bus") }, started)
	defer n.Shutdown()
	first, second := n.Notify(Notification{Title: "a"}), n.Notify(Notification{Title: "b"})
	if want := "lys-ui-20260303T200607.000000008-1"; first != want {
		t.Errorf("first id %q, want %q", first, want)
	}
	if want := "lys-ui-20260303T200607.000000008-2"; second != want {
		t.Errorf("second id %q, want %q", second, want)
	}
}

func TestNotifiersStartedApartShareNoID(t *testing.T) {
	noBus := func() (Bus, error) { return nil, errors.New("no bus") }
	a, b := NewWithDial(noBus, started), NewWithDial(noBus, started.Add(time.Nanosecond))
	defer a.Shutdown()
	defer b.Shutdown()
	if idA, idB := a.Notify(Notification{Title: "t"}), b.Notify(Notification{Title: "t"}); idA == idB {
		t.Errorf("notifiers started apart both issued %q", idA)
	}
}

func goroutine() string {
	buf := make([]byte, 64)
	return strings.Fields(string(buf[:runtime.Stack(buf, false)]))[1]
}

type fakeBus struct {
	owned   string
	caller  string
	release chan struct{}
	classic uint32

	mu      sync.Mutex
	onCall  int
	methods []string
	closed  bool
	routes  []dbusx.Route
}

func (f *fakeBus) HasOwner(_ context.Context, name string) (bool, error) {
	f.called("HasOwner")
	return name == f.owned, nil
}

func (f *fakeBus) called(method string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if goroutine() == f.caller {
		f.onCall++
	}
	f.methods = append(f.methods, method)
}

func (f *fakeBus) Call(ctx context.Context, _ string, _ dbus.ObjectPath, method string, _ dbus.Flags, ret any, _ ...any) error {
	f.called(method)
	if f.release != nil {
		select {
		case <-f.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if p, ok := ret.(*uint32); ok {
		*p = f.classic
	}
	return nil
}

func (f *fakeBus) Watch(_ context.Context, _ dbusx.Sender, _ func(error), routes ...dbusx.Route) (func() error, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes = routes
	return func() error { return nil }, nil
}

func (f *fakeBus) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}

func (f *fakeBus) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.methods...)
}

func awaitMethod(t *testing.T, f *fakeBus, method string) {
	t.Helper()
	waittest.Until(t, func() bool { return slices.Contains(f.seen(), method) }, method+" to reach the bus")
}

func TestNotifyMakesNoBusCallOnTheCaller(t *testing.T) {
	f := &fakeBus{owned: fdnotify.Interface, caller: goroutine(), release: make(chan struct{}), classic: 7}
	dials := 0
	n := NewWithDial(func() (Bus, error) {
		dials++
		return f, nil
	}, started)
	defer n.Shutdown()
	id := n.Notify(Notification{Title: "t", Body: "b"})
	if id == "" {
		t.Fatal("no id")
	}
	second := n.Notify(Notification{Title: "t2"})
	if second == id {
		t.Fatal("two notifications shared an id")
	}
	n.Close(id)
	awaitMethod(t, f, fdnotify.NotifyMethod)
	close(f.release)
	awaitMethod(t, f, fdnotify.CloseMethod)
	f.mu.Lock()
	onCall := f.onCall
	f.mu.Unlock()
	if onCall != 0 {
		t.Errorf("%d bus calls on the caller, want none", onCall)
	}
	if dials != 1 {
		t.Errorf("%d dials, want one", dials)
	}
}

func TestCloseFollowsItsNotify(t *testing.T) {
	f := &fakeBus{owned: fdnotify.Interface, classic: 42}
	n := NewWithDial(func() (Bus, error) { return f, nil }, started)
	defer n.Shutdown()
	id := n.Notify(Notification{Title: "t"})
	n.Close(id)
	awaitMethod(t, f, fdnotify.CloseMethod)
	if got := n.classicID(42); got != id {
		t.Errorf("classic 42 maps to %q, want %q", got, id)
	}
}

func TestStuckDaemonDropsPastTheQueue(t *testing.T) {
	f := &fakeBus{owned: portalrequest.Name, release: make(chan struct{})}
	n := NewWithDial(func() (Bus, error) { return f, nil }, started)
	for range 2 * queueDepth {
		n.Notify(Notification{Title: "t"})
	}
	close(f.release)
	n.Shutdown()
	sends := 0
	for _, m := range f.seen() {
		if m == portalAdd {
			sends++
		}
	}
	if sends == 0 || sends > queueDepth+1 {
		t.Errorf("%d sends, want at most the queue and the one running (%d)", sends, queueDepth+1)
	}
}

func TestShutdownSendsWhatIsQueued(t *testing.T) {
	f := &fakeBus{owned: portalrequest.Name}
	n := NewWithDial(func() (Bus, error) { return f, nil }, started)
	n.Notify(Notification{Title: "t"})
	n.Shutdown()
	if got := f.seen(); len(got) == 0 || got[len(got)-1] != portalAdd {
		t.Errorf("calls = %v, want the queued send last", got)
	}
	f.mu.Lock()
	closed := f.closed
	f.mu.Unlock()
	if !closed {
		t.Error("the connection stayed open")
	}
	before := len(f.seen())
	n.Notify(Notification{Title: "late"})
	if len(f.seen()) != before {
		t.Error("a notification after Shutdown reached the bus")
	}
}

func TestNoBusIsInert(t *testing.T) {
	dials := 0
	n := NewWithDial(func() (Bus, error) {
		dials++
		return nil, errors.New("no bus")
	}, started)
	if n.Notify(Notification{Title: "t"}) == "" {
		t.Error("no id without a bus")
	}
	n.Notify(Notification{Title: "t2"})
	n.Shutdown()
	if dials != 1 {
		t.Errorf("%d dials, want one verdict", dials)
	}
}

func TestNeitherNameOwnedIsInert(t *testing.T) {
	f := &fakeBus{}
	n := NewWithDial(func() (Bus, error) { return f, nil }, started)
	n.Notify(Notification{Title: "t"})
	n.Shutdown()
	if got := f.seen(); len(got) != 2 {
		t.Errorf("calls = %v, want the two probes alone", got)
	}
	f.mu.Lock()
	closed := f.closed
	f.mu.Unlock()
	if !closed {
		t.Error("the unused connection stayed open")
	}
}
