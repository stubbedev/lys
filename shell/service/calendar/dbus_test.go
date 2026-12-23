package calendar

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/calendaripc"
)

func serve(t *testing.T, conn *dbus.Conn, store *Store) {
	t.Helper()
	shellbustest.Serve(t, conn, func(conn *dbus.Conn) (func(), error) { return ServeDaemon(conn, store) })
}

func TestTheStoreIsServed(t *testing.T) {
	store, dir := newFixtureStore(t, map[string]string{
		"meet.ics": vevent("UID:meet", "SUMMARY:Planning", "DESCRIPTION:Join: https://meet.google.com/abc-defg-hij",
			"URL:https://example.org/planning", "LOCATION:Room 1", "ATTENDEE;CN=\"Ann B\":mailto:ann@example.org",
			"DTSTART:20261020T120000Z", "DTEND:20261020T130000Z"),
	})
	bus := dbustest.Start(t)
	serve(t, bus.Conn(t), store)
	client := calendaripc.NewClient(bus.Conn(t))

	calendars, err := client.Calendars(t.Context())
	if want := []calendaripc.Calendar{{Name: filepath.Base(dir), Color: store.sources[0].Color, Folder: dir}}; err != nil || !slices.Equal(calendars, want) {
		t.Errorf("calendars %+v, %v; want %+v", calendars, err, want)
	}
	from := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	events, err := client.Between(t.Context(), from, from.AddDate(0, 0, 1))
	if err != nil || len(events) != 1 {
		t.Fatalf("events %+v, %v", events, err)
	}
	e := events[0]
	if !e.Start.Equal(from.Add(12*time.Hour)) || !e.End.Equal(from.Add(13*time.Hour)) || e.AllDay {
		t.Errorf("times %v to %v, all day %v", e.Start, e.End, e.AllDay)
	}
	got := []string{e.UID, e.Summary, e.Location, e.Description, e.URL, e.MeetingURL, e.Calendar, e.Path}
	want := []string{"meet", "Planning", "Room 1", "Join: https://meet.google.com/abc-defg-hij", "https://example.org/planning", "https://meet.google.com/abc-defg-hij", filepath.Base(dir), filepath.Join(dir, "meet.ics")}
	if !slices.Equal(got, want) {
		t.Errorf("event %q, want %q", got, want)
	}
	if want := []calendaripc.Attendee{{Name: "Ann B", Address: "ann@example.org"}}; !slices.Equal(e.Attendees, want) {
		t.Errorf("attendees %+v, want %+v", e.Attendees, want)
	}
	if events, err = client.Between(t.Context(), from.AddDate(0, 0, 1), from.AddDate(0, 0, 2)); err != nil || len(events) != 0 {
		t.Errorf("the day after holds %+v, %v", events, err)
	}
}

func TestAChangeOfTheStoreIsAnnounced(t *testing.T) {
	store, dir := newFixtureStore(t, fixture)
	bus := dbustest.Start(t)
	serve(t, bus.Conn(t), store)
	changes, stop, err := calendaripc.NewClient(bus.Conn(t)).Changes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stop() })
	if err := store.Configure([]Source{{Dir: dir}}); err != nil {
		t.Fatal(err)
	}
	if _, more := <-changes; !more {
		t.Error("the feed ended")
	}
}

func TestARangeIsRefused(t *testing.T) {
	store, _ := newFixtureStore(t, fixture)
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	serve(t, conn, store)
	now := time.Now()
	for until, why := range map[time.Time]string{
		now:                 "not after the start",
		now.Add(-time.Hour): "not after the start",
		now.Add(calendaripc.MaxRange + time.Hour): "longer than 366 days",
	} {
		if _, err := calendaripc.NewClient(conn).Between(t.Context(), now, until); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("client, until %v: %v", until, err)
		}
		call := conn.Object(calendaripc.Address.Name, calendaripc.Address.Path).Call(calendaripc.Interface+".ListEvents", 0, now.Unix(), until.Unix())
		if call.Err == nil || !strings.Contains(call.Err.Error(), why) {
			t.Errorf("service, until %v: %v", until, call.Err)
		}
	}
}
