package groups

import (
	"context"
	"testing"

	"github.com/stubbedev/lys/mcp"
)

type fakeNotificationHistory struct {
	NotificationService
	rows   []NotificationRow
	before *NotificationKey
}

func (f *fakeNotificationHistory) List(_ context.Context, before *NotificationKey, limit uint32) ([]NotificationRow, error) {
	f.before = before
	return f.rows[:min(len(f.rows), int(limit))], nil
}

func TestNotificationsHistoryPagesWithTheCursorItReturns(t *testing.T) {
	svc := &fakeNotificationHistory{rows: []NotificationRow{{ID: 9, Stamp: 300}, {ID: 8, Stamp: 200}, {ID: 7, Stamp: 100}}}
	g := NewNotificationsGroup(svc)
	res, err := callTool(t, g, mcp.DefaultSettings(), nil, "notifications.history", `{"limit":2}`)
	if err != nil {
		t.Fatal(err)
	}
	page := res.Data.(mcp.Page[NotificationRow])
	if len(page.Items) != 2 || page.NextCursor != "200:8" || svc.before != nil {
		t.Fatalf("first page = %+v, before %+v", page, svc.before)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "notifications.history", `{"limit":5,"cursor":"200:8"}`)
	if err != nil {
		t.Fatal(err)
	}
	if svc.before == nil || *svc.before != (NotificationKey{Stamp: 200, ID: 8}) {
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
