package notifications

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/service/notifications/notifypolicy"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

// quietWindow is how long a test watches for an event that must not come.
const quietWindow = 50 * time.Millisecond

// collect waits for n events.
func collect(t *testing.T, feed <-chan Event, n int) []Event {
	t.Helper()
	out := make([]Event, 0, n)
	for len(out) < n {
		out = append(out, waittest.For(t, feed, fmt.Sprintf("event %d of %d", len(out)+1, n)))
	}
	return out
}

// newTestService is a service on a fake clock (advance drives it), its
// state in a temporary directory.
func newTestService(t *testing.T) *Service {
	t.Helper()
	s := newService(t)
	s.UseClock(fakeclock.New())
	return s
}

// testClock is a test service's fake clock.
func testClock(s *Service) *fakeclock.Clock {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.clock.(*fakeclock.Clock)
}

// advance moves a test service's fake clock d forward, running the
// countdowns and expiries that fall due.
func advance(s *Service, d time.Duration) { testClock(s).Advance(d) }

func TestNotifyStoresAndEmits(t *testing.T) {
	s := newTestService(t)
	feed, _ := s.Subscribe()
	id := s.Receive(Request{AppName: "mail", Summary: "New mail", Body: "hello"})
	if id == 0 {
		t.Fatal("ids start at one")
	}
	ev := collect(t, feed, 1)[0]
	if ev.Kind != EventAdd || ev.Notif.ID != id || ev.Notif.Summary != "New mail" {
		t.Fatalf("event = %+v", ev)
	}
	if got := s.Count(); got != 1 {
		t.Fatalf("count = %d", got)
	}
	// IDs increment without reuse.
	if id2 := s.Receive(Request{AppName: "mail", Summary: "Second"}); id2 != id+1 {
		t.Fatalf("second id = %d, want %d", id2, id+1)
	}
}

func TestReplacesID(t *testing.T) {
	s := newTestService(t)
	feed, _ := s.Subscribe()
	id := s.Receive(Request{AppName: "app", Summary: "First"})
	collect(t, feed, 1)
	again := s.Receive(Request{AppName: "app", ReplacesID: id, Summary: "Second"})
	if again != id {
		t.Fatalf("replaces returned %d, want %d", again, id)
	}
	<-feed
	if got := s.Count(); got != 1 {
		t.Fatalf("count = %d, want the replacement only", got)
	}
}

func TestBlocklistConsumes(t *testing.T) {
	s := newTestService(t)
	feed, _ := s.Subscribe()
	s.SetBlocklist([]string{"noisy*"})
	for _, r := range []Request{{AppName: "noisy-app"}, {AppName: "Laut", Hints: hint(fdnotify.DesktopEntryHint, "noisy.app")}} {
		if s.Receive(r) == 0 {
			t.Fatal("blocked notifications still return an id")
		}
	}
	select {
	case ev := <-feed:
		t.Fatalf("blocked notification leaked: %+v", ev)
	case <-time.After(quietWindow):
	}
	if got := s.Count(); got != 0 {
		t.Fatalf("count = %d, want 0", got)
	}
}

func TestDNDSuppressesPopups(t *testing.T) {
	s := newTestService(t)
	feed, _ := s.Subscribe()
	s.Receive(Request{AppName: "app", Summary: "ping"})
	<-feed
	if len(s.Popups()) != 1 {
		t.Fatal("no dnd: the notification should be a popup")
	}
	s.SetDND(true)
	settle(s)
	if !s.DND() {
		t.Fatal("dnd flag lost")
	}
	if ev := waittest.For(t, feed, "the dnd event"); ev.Kind != EventDnd {
		t.Fatalf("event = %+v, want the dnd event", ev)
	}
	// A popup already up stays; DND keeps new ones off the list while
	// the history still takes them.
	s.Receive(Request{AppName: "app", Summary: "quiet"})
	<-feed
	if got := len(s.Popups()); got != 1 {
		t.Fatalf("popups under dnd = %d, want only the one shown before", got)
	}
	if got := s.Count(); got != 2 {
		t.Fatalf("history under dnd = %d, want both", got)
	}
}

func TestExpiryRemoves(t *testing.T) {
	s := newTestService(t)
	feed, _ := s.Subscribe()
	s.Receive(Request{AppName: "app", Summary: "flash", ExpireTimeout: 30})
	<-feed
	advance(s, 29*time.Millisecond)
	if got := s.Count(); got != 1 {
		t.Fatalf("expired early, count = %d", got)
	}
	advance(s, time.Millisecond)
	if got := s.Count(); got != 0 {
		t.Fatalf("expired notification stayed, count = %d", got)
	}
	sawExpired := false
	for len(feed) > 0 {
		if ev := <-feed; ev.Kind == EventRemove && ev.Reason == Expired {
			sawExpired = true
		}
	}
	if !sawExpired {
		t.Fatal("no expired close event")
	}
}

func TestZeroTimeoutNeverExpires(t *testing.T) {
	s := newTestService(t)
	feed, _ := s.Subscribe()
	s.Receive(Request{AppName: "app", Summary: "sticky"})
	<-feed
	advance(s, 24*time.Hour)
	if got := s.Count(); got != 1 {
		t.Fatalf("expire_timeout 0 removed the notification")
	}
}

func TestDismissAll(t *testing.T) {
	s := newTestService(t)
	feed, _ := s.Subscribe()
	s.Receive(Request{AppName: "app", Summary: "one"})
	s.Receive(Request{AppName: "app", Summary: "two"})
	collect(t, feed, 2)
	s.DismissAll()
	settle(s)
	waittest.Until(t, func() bool { return s.Count() == 0 }, "dismiss all to empty the history")
}

// An action press's token goes out as ActivationToken right before
// ActionInvoked, as the spec orders them; without one only
// ActionInvoked does; an unknown id emits nothing.
func TestInvokeAction(t *testing.T) {
	s := newTestService(t)
	feed, _ := s.Subscribe()
	var signals []string
	s.SetEmitter(func(signal string, args ...any) { signals = append(signals, sprint(signal, args)) })
	id := s.Receive(Request{AppName: "app", Summary: "hi", Actions: []string{"reply", "Reply"}})
	<-feed
	s.InvokeAction(id, "reply", "tok-1")
	want := []string{
		sprint(fdnotify.Interface+".ActivationToken", []any{id, "tok-1"}),
		sprint(fdnotify.Interface+".ActionInvoked", []any{id, "reply"}),
	}
	if len(signals) < 2 || signals[0] != want[0] || signals[1] != want[1] {
		t.Fatalf("signals = %v, want %v first", signals, want)
	}
	signals = nil
	other := s.Receive(Request{AppName: "app", Summary: "again", Actions: []string{"reply", "Reply"}})
	<-feed
	s.InvokeAction(other, "reply", "")
	if len(signals) == 0 || signals[0] != sprint(fdnotify.Interface+".ActionInvoked", []any{other, "reply"}) {
		t.Fatalf("signals without a token = %v", signals)
	}
	signals = nil
	s.InvokeAction(9999, "nope", "tok-2")
	if len(signals) != 0 {
		t.Errorf("an unknown id emitted %v", signals)
	}
}

func sprint(signal string, args []any) string { return fmt.Sprint(signal, args) }

func TestGlobMatch(t *testing.T) {
	for _, tc := range []struct {
		pattern, name string
		want          bool
	}{
		{"*", "anything", true},
		{"noisy*", "noisy-app", true},
		{"noisy*", "quiet-app", false},
		{"*slack*", "Slack Desktop", true},
		{"exact", "exact", true},
		{"exact", "exactly", false},
	} {
		if got := globMatch(tc.pattern, tc.name); got != tc.want {
			t.Errorf("globMatch(%q, %q) = %v, want %v", tc.pattern, tc.name, got, tc.want)
		}
	}
}

func TestDNDPersistence(t *testing.T) {
	s := newService(t)
	if s.DND() {
		t.Fatal("a fresh state dir starts with dnd off")
	}
	s.SetDND(true)
	settle(s)
	restored := restartedService(t)
	if !restored.DND() {
		t.Fatal("the dnd flag did not survive a restart")
	}
	s.SetDND(false)
	settle(s)
	restored = restartedService(t)
	if restored.DND() {
		t.Fatal("dnd off did not persist")
	}
}

func TestDNDIsSavedWhereTheServiceReadIt(t *testing.T) {
	read := t.TempDir()
	t.Setenv(xdg.StateHomeEnv, read)
	s := restartedService(t)
	t.Setenv(xdg.StateHomeEnv, t.TempDir())
	s.SetDND(true)
	settle(s)
	t.Setenv(xdg.StateHomeEnv, read)
	if !restartedService(t).DND() {
		t.Fatal("dnd turned on after the state dir moved did not reach the dir the service read")
	}
}

// history is the first page of s's history, newest first.
func history(t *testing.T, s *Service) []*Notification {
	t.Helper()
	got, err := s.Page(nil, notificationsipc.MaxPage)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// A dismissal is one change to the shell however much it took: one
// event naming the ids, past the feed's buffer, and one closed signal
// for each app. The rest of the window keeps its order, and what the
// service does not hold announces nothing.
func TestDismissIsOneRemoval(t *testing.T) {
	s := newTestService(t)
	var ids, kept []uint32
	for i := range 80 {
		id := s.Receive(Request{AppName: "app", Summary: "n"})
		if i%2 == 0 {
			ids = append(ids, id)
		} else {
			kept = append(kept, id)
		}
	}
	feed, _ := s.Subscribe()
	closed := closedSignals(s)

	s.Dismiss(append(slices.Clone(ids), ids[0], 9999))
	ev := collect(t, feed, 1)[0]
	if ev.Kind != EventRemove || ev.Reason != Dismissed || !slices.Equal(ev.IDs, ids) {
		t.Errorf("event = %+v, want one removal of %v", ev, ids)
	}
	if len(feed) != 0 {
		t.Errorf("%d events past the one removal", len(feed))
	}
	if !slices.Equal(*closed, ids) {
		t.Errorf("closed signals = %v, want one each for %v", *closed, ids)
	}
	var left []uint32
	for _, n := range slices.Backward(history(t, s)) {
		left = append(left, n.ID)
	}
	if !slices.Equal(left, kept) || s.Count() != len(kept) || len(s.Popups()) != len(kept) {
		t.Errorf("left %v (count %d, popups %d), want %v", left, s.Count(), len(s.Popups()), kept)
	}

	s.Dismiss(ids)
	s.Dismiss([]uint32{9999})
	s.Dismiss(nil)
	if len(feed) != 0 || len(*closed) != len(ids) {
		t.Errorf("dismissing what is gone: %d events, closed %v", len(feed), *closed)
	}
}

// Dismissing popups stops their countdowns and only theirs.
func TestDismissStopsOnlyItsPopupTimers(t *testing.T) {
	s := newTestService(t)
	gone := s.Receive(Request{AppName: "app", Summary: "gone", ExpireTimeout: -1})
	stays := s.Receive(Request{AppName: "app", Summary: "stays", ExpireTimeout: -1})
	s.Dismiss([]uint32{gone})
	if _, armed := s.timers[gone]; armed {
		t.Error("a dismissed popup kept its countdown")
	}
	if got := s.Popups(); len(got) != 1 || got[0].ID != stays {
		t.Fatalf("popups = %v, want the other one", got)
	}
	advance(s, DefaultPopupDuration)
	if got := len(s.Popups()); got != 0 {
		t.Errorf("the other popup's countdown no longer runs: %d popups", got)
	}
}

// Clear all is one removal too, naming the in-memory window; with only
// disk left it still tells the shell, and an empty history tells nobody.
func TestDismissAllIsOneRemoval(t *testing.T) {
	st, _ := openTestStore(t)
	s := newStoredService(t, st)
	memory, err := notifypolicy.NewMemoryLimit(notifypolicy.MinHistoryMemory)
	if err != nil {
		t.Fatal(err)
	}
	s.SetHistoryLimits(memory, notifypolicy.DefaultStoredLimit())
	var ids []uint32
	for range 2 * notifypolicy.MinHistoryMemory {
		advance(s, time.Millisecond)
		ids = append(ids, s.Receive(Request{AppName: "app", Summary: "n"}))
	}
	window := ids[notifypolicy.MinHistoryMemory:]
	feed, _ := s.Subscribe()
	closed := closedSignals(s)

	s.DismissAll()
	settle(s)
	ev := collect(t, feed, 1)[0]
	if ev.Kind != EventRemove || !slices.Equal(ev.IDs, window) || len(feed) != 0 {
		t.Errorf("event = %+v with %d more, want one removal of %v", ev, len(feed), window)
	}
	if !slices.Equal(*closed, window) || s.Count() != 0 || len(stored(t, st)) != 0 {
		t.Errorf("closed %v, count %d, stored %d", *closed, s.Count(), len(stored(t, st)))
	}

	s.DismissAll()
	settle(s)
	if len(feed) != 0 || len(*closed) != len(window) {
		t.Errorf("clearing an empty history: %d events, closed %v", len(feed), *closed)
	}

	for range 2 * notifypolicy.MinHistoryMemory {
		advance(s, time.Millisecond)
		s.Receive(Request{AppName: "app", Summary: "n"})
	}
	collect(t, feed, 2*notifypolicy.MinHistoryMemory)
	inWindow := history(t, s)[:notifypolicy.MinHistoryMemory]
	shown := make([]uint32, 0, len(inWindow))
	for _, n := range inWindow {
		shown = append(shown, n.ID)
	}
	s.Dismiss(shown)
	settle(s)
	collect(t, feed, 1)
	*closed = nil

	s.DismissAll()
	settle(s)
	ev = collect(t, feed, 1)[0]
	if ev.Kind != EventRemove || len(ev.IDs) != 0 || len(*closed) != 0 || s.Count() != 0 {
		t.Errorf("clearing only disk: event %+v, closed %v, count %d", ev, *closed, s.Count())
	}
}

// The shell learns of a dismissal while the bus is still taking the
// signals, and the service stays usable meanwhile.
func TestClosedSignalsDoNotHoldTheService(t *testing.T) {
	s := newTestService(t)
	ids := []uint32{s.Receive(Request{AppName: "app", Summary: "a"}), s.Receive(Request{AppName: "app", Summary: "b"})}
	feed, _ := s.Subscribe()
	release := make(chan struct{})
	var sent []uint32
	s.SetEmitter(func(_ string, args ...any) {
		<-release
		sent = append(sent, args[0].(uint32))
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Dismiss(ids)
	}()

	ev := collect(t, feed, 1)[0]
	if ev.Kind != EventRemove || s.Count() != 0 || len(s.Popups()) != 0 {
		t.Errorf("while the bus blocks: event %+v, count %d, popups %d", ev, s.Count(), len(s.Popups()))
	}
	close(release)
	<-done
	if !slices.Equal(sent, ids) {
		t.Errorf("signals = %v, want %v", sent, ids)
	}
}

// A subscriber that rereads the history on HistoryChanges sees the last
// change even when the event feed is full and drops it; popup and DND
// changes leave the history alone and do not tick.
func TestHistoryChangesSurviveAFullFeed(t *testing.T) {
	s := newTestService(t)
	const popups = 40
	var ids []uint32
	for range popups {
		ids = append(ids, s.Receive(Request{AppName: "app", Summary: "n"}))
	}
	feed, _ := s.Subscribe()
	history, _ := s.HistoryChanges()
	for _, id := range ids {
		s.DismissPopup(id)
	}
	s.SetDND(false)
	settle(s)
	if len(history) != 0 {
		t.Fatal("a popup or DND change ticked the history")
	}

	s.Close(ids[0], Dismissed)
	s.Close(ids[1], Dismissed)
	if len(history) != 1 {
		t.Errorf("history ticks pending = %d, want the two closes as one", len(history))
	}
	for len(feed) > 0 {
		if ev := <-feed; ev.Kind == EventRemove {
			t.Fatal("the feed kept the removal, so this does not test a drop")
		}
	}
}

func BenchmarkDismiss(b *testing.B) {
	b.Setenv(xdg.StateHomeEnv, b.TempDir())
	for _, n := range []int{1000, 5000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			memory, err := notifypolicy.NewMemoryLimit(notifypolicy.MaxHistoryMemory)
			if err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				b.StopTimer()
				st, err := OpenStore(filepath.Join(b.TempDir(), "notifications.db"))
				if err != nil {
					b.Fatal(err)
				}
				s := restartedService(b)
				s.SetHistoryLimits(memory, notifypolicy.DefaultStoredLimit())
				if err := s.AttachStore(st); err != nil {
					b.Fatal(err)
				}
				ids := make([]uint32, 0, n)
				for range n {
					ids = append(ids, s.Receive(Request{AppName: "app", Summary: "n"}))
				}
				b.StartTimer()
				s.Dismiss(ids)
				settle(s)
				b.StopTimer()
				if err := st.Close(); err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
			}
		})
	}
}
