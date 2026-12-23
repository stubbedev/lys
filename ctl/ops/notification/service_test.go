package notification

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/fdnotify/fdnotifytest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

// shell is a history and a do-not-disturb as lys-shell serves them.
type shell struct {
	mu               sync.Mutex
	entries          []notificationsipc.Entry
	focus            notificationsipc.Focus
	history, changed feed.Tick
	// listed is told of every List.
	listed feed.Tick
}

// arrive puts notifications into the history, each a millisecond after the
// one before, and announces them as one change.
func (s *shell) arrive(ids ...uint32) {
	s.mu.Lock()
	for _, id := range ids {
		s.entries = slices.Insert(s.entries, 0, notificationsipc.Entry{
			ID: id, Arrived: time.UnixMilli(int64(1000 + len(s.entries))), App: "app", Summary: fmt.Sprint("number ", id),
			Actions: []fdnotify.Action{{Key: "default", Label: "Open"}},
		})
	}
	s.mu.Unlock()
	feed.Notify(&s.history)
}

func (s *shell) List(before notificationsipc.Key, limit int) ([]notificationsipc.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer feed.Notify(&s.listed)
	older := slices.Clone(s.entries)
	if before != (notificationsipc.Key{}) {
		older = slices.DeleteFunc(older, func(e notificationsipc.Entry) bool { return e.Key().Compare(before) >= 0 })
	}
	return older[:min(limit, len(older))], nil
}

func (s *shell) Status() notificationsipc.Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return notificationsipc.Status{Count: uint32(len(s.entries)), Focus: s.focus}
}

func (s *shell) Dismiss(id uint32) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.entries, func(e notificationsipc.Entry) bool { return e.ID == id })
	if i < 0 {
		return fmt.Errorf("no notification %d: %w", id, dbusx.ErrNotFound)
	}
	s.entries = slices.Delete(s.entries, i, i+1)
	return nil
}

func (s *shell) Clear() {
	s.mu.Lock()
	s.entries = nil
	s.mu.Unlock()
	feed.Notify(&s.history)
}

func (s *shell) Invoke(_ context.Context, id uint32, action string) error {
	if action != "default" {
		return fmt.Errorf("notification %d offers no action %q: %w", id, action, dbusx.ErrNotFound)
	}
	return nil
}

func (s *shell) set(focus notificationsipc.Focus) {
	s.mu.Lock()
	s.focus = focus
	s.mu.Unlock()
	feed.Notify(&s.changed)
}

func (s *shell) SetDND(on bool) {
	s.set(notificationsipc.Focus{On: on, Reason: notificationsipc.FocusManual})
}

func (s *shell) ToggleDND() bool {
	on := !s.Status().Focus.On
	s.SetDND(on)
	return on
}

func (s *shell) SetDNDUntil(until time.Time) error {
	s.set(notificationsipc.Focus{On: true, Reason: notificationsipc.FocusUntil, Until: until})
	return nil
}

func (s *shell) HistoryChanges() (<-chan struct{}, func()) { return s.history.Subscribe() }
func (s *shell) StatusChanges() (<-chan struct{}, func())  { return s.changed.Subscribe() }

func serve(t *testing.T) (*shell, *dbus.Conn) {
	t.Helper()
	conn := dbustest.SessionConn(t)
	s := &shell{}
	shellbustest.Serve(t, conn, notificationsipc.NewDaemon(s).Export)
	return s, conn
}

func connect(t *testing.T) *dial.Connections {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return connections
}

func run(connections *dial.Connections, args ...string) clitest.Outcome {
	return clitest.Run(Noun(connections), append([]string{"notification"}, args...)...)
}

func TestTheServiceOverNotifications1(t *testing.T) {
	dbustest.Session(t)
	s, _ := serve(t)
	s.arrive(1, 2, 3)
	connections := connect(t)
	for _, tc := range []struct {
		args string
		want clitest.Outcome
	}{
		{"dismiss 2", done("")},
		{"dismiss 2", failed(1, "dismiss", "the notification service: dismiss notification 2: no notification 2: not found")},
		{"invoke 3 default", done("")},
		{"invoke 3 archive", failed(1, "invoke", `the notification service: invoke the action "archive" of notification 3: notification 3 offers no action "archive": not found`)},
		{"dnd", done("off\n")},
		{"dnd toggle", done("on\n")},
		{"dnd", done("on\n")},
		{"dnd off", done("off\n")},
	} {
		if got := run(connections, strings.Fields(tc.args)...); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.args, got, tc.want)
		}
	}
	if got := run(connections, "list", "--json"); got.Status != 0 || strings.Count(got.Out, `"id":`) != 2 {
		t.Errorf("list: %+v, want notifications 3 and 1", got)
	}
	if got := run(connections, "dnd", "--until", "1h"); got.Status != 0 || !s.Status().Focus.Until.After(time.Now()) {
		t.Errorf("dnd --until: %+v, and do-not-disturb is %+v", got, s.Status().Focus)
	}
	if got := run(connections, "clear", "--yes"); got != done("") || s.Status().Count != 0 {
		t.Errorf("clear: %+v, and there are %d notifications", got, s.Status().Count)
	}
}

func TestANotificationIsSentToTheDaemon(t *testing.T) {
	bus := dbustest.Session(t)
	d := &fdnotifytest.Daemon{Script: []fdnotifytest.Signal{fdnotifytest.Emit("ActionInvoked", fdnotifytest.DaemonID, "yes")}}
	d.Serve(t, bus)
	connections := connect(t)
	if got := run(connections, "create", "Done", "All of it", "-u", "low"); got != done("9\n") {
		t.Errorf("create: %+v, want the ID 9", got)
	}
	if got := d.Last(t); got.AppName != identity.Name || got.Summary != "Done" || got.Body != "All of it" || got.Timeout != -1 || got.Hints[fdnotify.UrgencyHint].Value() != byte(0) {
		t.Errorf("the daemon got %+v", got)
	}
	if got := run(connections, "ask", "Sure?", "--action", "yes=Sure"); got != done("yes\n") {
		t.Errorf("ask: %+v, want yes", got)
	}
	if got := d.Last(t); !slices.Equal(got.Actions, []string{"yes", "Sure"}) || got.Timeout != 0 {
		t.Errorf("the daemon got %+v, want one button and no expiry", got)
	}
}

func TestIncomingIsWhatArrivesUntilTheShellLeaves(t *testing.T) {
	dbustest.Session(t)
	s, conn := serve(t)
	s.arrive(1, 2)
	n, err := onNotifications1(connect(t)).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	many := make([]uint32, 2*arrivals)
	for i := range many {
		many[i] = uint32(100 + i)
	}
	want := append([]uint32{3}, many...)
	listed, stop := s.listed.Subscribe()
	defer stop()
	go func() {
		<-listed
		s.arrive(3)
	}()
	var got []uint32
	for e, err := range n.Incoming(t.Context()) {
		if err != nil {
			if !errors.Is(err, dbusx.ErrNotRunning) {
				t.Errorf("ended with %v, want ErrNotRunning", err)
			}
			break
		}
		got = append(got, e.ID)
		switch len(got) {
		case 1:
			s.arrive(many...)
		case len(want):
			_ = conn.Close()
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("printed %v, want %v", got, want)
	}
}

func TestWithoutTheShell(t *testing.T) {
	dbustest.Session(t)
	connections := connect(t)
	for _, args := range [][]string{{"list"}, {"status"}, {"dnd", "on"}, {"dismiss", "1"}, {"watch"}, {"incoming"}, {"create", "Hi"}, {"ask", "Hi", "--action", "Yes"}} {
		got := run(connections, args...)
		if got.Status != 3 || got.Out != "" || !strings.Contains(got.Err, "the notification service is not running") {
			t.Errorf("%q: %+v, want status 3", args, got)
		}
	}
}

func TestAShellWithoutNotificationsIsUnavailable(t *testing.T) {
	dbustest.Session(t)
	shellbustest.Serve(t, dbustest.SessionConn(t))
	if got := run(connect(t), "status"); got.Status != 1 || !strings.Contains(got.Err, "the notification service: ") {
		t.Errorf("status: %+v, want status 1", got)
	}
}
