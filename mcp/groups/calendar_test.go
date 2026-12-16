package groups

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/calendar"
)

type fakeCalendar struct {
	items []calendar.Occurrence
	err   error
	from  time.Time
	until time.Time
	calls int
}

func (f *fakeCalendar) Between(_ context.Context, from, until time.Time) ([]calendar.Occurrence, error) {
	f.calls++
	f.from, f.until = from, until
	if f.err != nil {
		return nil, f.err
	}
	return f.items, nil
}

func calendarFixture() *fakeCalendar {
	base := time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)
	items := make([]calendar.Occurrence, 205)
	for i := range items {
		items[i] = calendar.Occurrence{
			UID: fmt.Sprintf("ev-%d", i), Summary: fmt.Sprintf("Event %d", i),
			Start: base.Add(time.Duration(i) * time.Hour), End: base.Add(time.Duration(i)*time.Hour + 30*time.Minute),
			Calendar: "Work", Location: "Room", Color: "blue",
			Attendees: []calendar.Attendee{{Name: "Ann", Addr: "ann@example.org"}},
		}
	}
	return &fakeCalendar{items: items}
}

func TestCalendarEventsFiltersPagesAndCaps(t *testing.T) {
	fc := calendarFixture()
	g := NewCalendarGroup(fc)
	res, err := callTool(t, g, mcp.DefaultSettings(), nil, "calendar.events",
		`{"from":"2026-10-20T00:00:00Z","until":"2026-10-21T00:00:00Z","limit":2}`)
	if err != nil {
		t.Fatal(err)
	}
	page, ok := res.Data.(mcp.Page[CalendarEvent])
	events := page.Items
	if !ok || len(events) != 2 || page.NextCursor != "2" {
		t.Fatalf("page = %#v", res.Data)
	}
	if events[0].UID != "ev-0" || events[0].Attendees[0].Addr != "ann@example.org" || events[0].Calendar != "Work" {
		t.Fatalf("event = %+v", events[0])
	}
	if !fc.from.Equal(time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)) || !fc.until.Equal(time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("range = %v..%v", fc.from, fc.until)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "calendar.events",
		`{"from":"2026-10-20T00:00:00Z","until":"2026-10-21T00:00:00Z","limit":1000}`)
	if err != nil {
		t.Fatal(err)
	}
	page = res.Data.(mcp.Page[CalendarEvent])
	if len(page.Items) != 200 || page.NextCursor != "200" {
		t.Fatalf("over-cap page = %d cursor=%q, want 200 and 200", len(page.Items), page.NextCursor)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "calendar.events",
		`{"from":"2026-10-20T00:00:00Z","until":"2026-10-21T00:00:00Z","cursor":"200"}`)
	if err != nil {
		t.Fatal(err)
	}
	if page = res.Data.(mcp.Page[CalendarEvent]); len(page.Items) != 5 || page.NextCursor != "" {
		t.Fatalf("last page = %d cursor=%q", len(page.Items), page.NextCursor)
	}
}

func TestCalendarEventsRefusesInvalidRangesAndServiceErrors(t *testing.T) {
	g := NewCalendarGroup(calendarFixture())
	for _, args := range []string{
		`{"from":"not-a-time"}`,
		`{"until":"2026-10-21T00:00:00Z","from":"2026-10-21T00:00:00Z"}`,
		`{"from":"2026-01-01T00:00:00Z","until":"2028-01-01T00:00:00Z"}`,
		`{"cursor":"nope"}`,
	} {
		if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "calendar.events", args); err == nil {
			t.Errorf("%s: no error", args)
		}
	}
	sentinel := errors.New("calendar unavailable")
	g = NewCalendarGroup(&fakeCalendar{err: sentinel})
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "calendar.events", `{}`); !errors.Is(err, sentinel) {
		t.Fatalf("service error = %v, want %v", err, sentinel)
	}
	g = NewCalendarGroup(&fakeCalendar{})
	res, err := callTool(t, g, mcp.DefaultSettings(), nil, "calendar.events", `{"from":"2026-10-20T00:00:00Z","until":"2026-10-21T00:00:00Z"}`)
	if err != nil {
		t.Fatal(err)
	}
	if page, ok := res.Data.(mcp.Page[CalendarEvent]); !ok || len(page.Items) != 0 {
		t.Fatalf("empty service = %#v", res.Data)
	}
}
