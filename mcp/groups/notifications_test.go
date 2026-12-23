package groups

import (
	"context"
	"iter"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/fdnotify"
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
