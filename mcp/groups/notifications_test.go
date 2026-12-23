package groups

import (
	"context"
	"errors"
	"iter"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/fdnotify/fdnotifytest"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
)

type fakeNotificationHistory struct {
	NotificationService
	entries []notificationsipc.Entry
	before  notificationsipc.Key
}

func (f *fakeNotificationHistory) List(_ context.Context, before notificationsipc.Key, limit int) ([]notificationsipc.Entry, error) {
	f.before = before
	return f.entries[:min(len(f.entries), limit)], nil
}

func (f *fakeNotificationHistory) History(context.Context, int) iter.Seq2[notificationsipc.Entry, error] {
	return func(yield func(notificationsipc.Entry, error) bool) {
		for _, e := range f.entries {
			if !yield(e, nil) {
				return
			}
		}
	}
}

func arrived(id uint32, stamp int64, summary string) notificationsipc.Entry {
	return notificationsipc.Entry{ID: id, Arrived: time.UnixMilli(stamp), Summary: summary, Actions: []fdnotify.Action{{Key: "default", Label: "Open"}}}
}

func TestNotificationsSearchFindsWhatMatches(t *testing.T) {
	svc := &fakeNotificationHistory{entries: []notificationsipc.Entry{arrived(3, 300, "Mail"), arrived(2, 200, "chat"), arrived(1, 100, "MAIL again")}}
	for arguments, want := range map[string]int{`{"query":"mail"}`: 2, `{"query":"mail","limit":1}`: 1, `{"query":"call"}`: 0} {
		res, err := callTool(t, NewNotificationsGroup(svc), mcp.DefaultSettings(), nil, "notifications.search", arguments)
		if err != nil {
			t.Fatal(err)
		}
		if rows := res.Data.([]NotificationRow); len(rows) != want || want > 0 && !slices.Equal(rows[0].Actions, []NotificationAction{{Key: "default", Label: "Open"}}) {
			t.Errorf("%s found %+v, want %d", arguments, rows, want)
		}
	}
}

func TestNotificationsHistoryPagesWithTheCursorItReturns(t *testing.T) {
	svc := &fakeNotificationHistory{entries: []notificationsipc.Entry{arrived(9, 300, ""), arrived(8, 200, ""), arrived(7, 100, "")}}
	g := NewNotificationsGroup(svc)
	res, err := callTool(t, g, mcp.DefaultSettings(), nil, "notifications.history", `{"limit":2}`)
	if err != nil {
		t.Fatal(err)
	}
	page := res.Data.(mcp.Page[NotificationRow])
	if len(page.Items) != 2 || page.NextCursor != "200:8" || svc.before != (notificationsipc.Key{}) {
		t.Fatalf("first page = %+v, before %+v", page, svc.before)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "notifications.history", `{"limit":5,"cursor":"200:8"}`)
	if err != nil {
		t.Fatal(err)
	}
	if svc.before != (notificationsipc.Key{Stamp: 200, ID: 8}) {
		t.Fatalf("before = %+v, want the returned cursor", svc.before)
	}
	if page = res.Data.(mcp.Page[NotificationRow]); page.NextCursor != "" {
		t.Fatalf("short page cursor = %q, want none", page.NextCursor)
	}
	for _, cursor := range []string{"x", "1:-1", "1:4294967296"} {
		if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "notifications.history", `{"cursor":"`+cursor+`"}`); err == nil {
			t.Errorf("cursor %q accepted", cursor)
		}
	}
}

// Another notification that is pressed or closed while a call waits leaves
// it waiting: it answers for the notification it posted.
func TestNotificationsPostAnswersForItsOwnNotification(t *testing.T) {
	const others uint32 = 3
	pressed := fdnotifytest.Emit("ActionInvoked", fdnotifytest.DaemonID, "allow")
	closed := fdnotifytest.Emit("NotificationClosed", fdnotifytest.DaemonID, uint32(2))
	for name, c := range map[string]struct {
		script []fdnotifytest.Signal
		want   map[string]any
	}{
		"another is pressed": {[]fdnotifytest.Signal{fdnotifytest.Emit("ActionInvoked", others, "deny"), pressed}, map[string]any{"id": fdnotifytest.DaemonID, "action": "allow", "pressed": true}},
		"another closes":     {[]fdnotifytest.Signal{fdnotifytest.Emit("NotificationClosed", others, uint32(1)), pressed}, map[string]any{"id": fdnotifytest.DaemonID, "action": "allow", "pressed": true}},
		"its own closes":     {[]fdnotifytest.Signal{closed}, map[string]any{"id": fdnotifytest.DaemonID, "action": "", "pressed": false}},
	} {
		t.Run(name, func(t *testing.T) {
			bus, d := fdnotifytest.StartDaemon(t, c.script...)
			res, err := callTool(t, NewNotificationsGroup(NewRealNotifications(bus.Conn(t))), mcp.DefaultSettings(), nil, "notifications.post",
				`{"summary":"Deploy?","app_name":"agent","actions":[{"key":"allow","label":"Allow"}],"wait":true,"timeout_seconds":30}`)
			if err != nil {
				t.Fatal(err)
			}
			if got := res.Data.(map[string]any); !maps.Equal(got, c.want) {
				t.Errorf("answered %v, want %v", got, c.want)
			}
			if got := d.Last(t); got.AppName != "agent" || got.Summary != "Deploy?" || !slices.Equal(got.Actions, []string{"allow", "Allow"}) || got.Timeout != 30_000 {
				t.Errorf("the daemon got %+v", got)
			}
		})
	}
}

func TestNotificationsPostAnswersAtOnceWithoutWaiting(t *testing.T) {
	bus, d := fdnotifytest.StartDaemon(t)
	res, err := callTool(t, NewNotificationsGroup(NewRealNotifications(bus.Conn(t))), mcp.DefaultSettings(), nil, "notifications.post", `{"summary":"Done"}`)
	if want := map[string]any{"id": fdnotifytest.DaemonID, "action": "", "pressed": false}; err != nil || !maps.Equal(res.Data.(map[string]any), want) {
		t.Fatalf("answered %v, %v; want %v", res.Data, err, want)
	}
	if got := d.Notifications(); len(got) != 1 || got[0].Summary != "Done" {
		t.Errorf("the daemon got %+v", got)
	}
}

// waitingNotifications answers nothing until the wait ends.
type waitingNotifications struct{ NotificationService }

func (waitingNotifications) Ask(ctx context.Context, _ desktopnotify.Question) (desktopnotify.Answer, error) {
	<-ctx.Done()
	return desktopnotify.Answer{ID: 4}, nil
}

func TestAnUnansweredNotificationIsNotOneTheCallGaveUpOn(t *testing.T) {
	g := NewNotificationsGroup(waitingNotifications{})
	if got, err := g.post(t.Context(), desktopnotify.Question{Timeout: time.Nanosecond}, true); err != nil || got != (desktopnotify.Answer{ID: 4}) {
		t.Errorf("after its timeout the call answered %+v, %v; want notification 4 unanswered", got, err)
	}
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := g.post(gone, desktopnotify.Question{Timeout: time.Minute}, true); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled call = %v, want %v", err, context.Canceled)
	}
}
