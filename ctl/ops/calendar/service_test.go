package calendar

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/calendartest"
	calendars "github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/opener/openertest"
	"github.com/stubbedev/lys/lib/dbustest"
)

// startCalendars serves an empty calendar on the session bus of the test.
func startCalendars(t *testing.T) *calendars.Service {
	t.Helper()
	return calendartest.Serve(t, dbustest.SessionConn(t), time.Now().UTC())
}

func meeting(t *testing.T, s *calendars.Service, summary string, start time.Time) {
	t.Helper()
	if _, err := s.AddEvent(t.Context(), "", calendarapi.Event{
		Summary: summary, Start: calendarapi.At(start), End: calendarapi.At(start.Add(time.Hour)), URL: "https://meet.google.com/abc-defg-hij",
		Description: "the plan", Color: "#ff0000",
	}, false); err != nil {
		t.Fatal(err)
	}
}

func connect(t *testing.T) *dial.Connections {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return connections
}

func TestTheServiceOverCalendar1(t *testing.T) {
	inUTC(t)
	desktop := openertest.New(t)
	browser := desktop.Handler(t, "browser", "x-scheme-handler/https")
	served := startCalendars(t)
	meeting(t, served, "Standup", time.Date(2026, time.March, 4, 15, 0, 0, 0, time.UTC))
	meeting(t, served, "Planning", time.Now().Add(time.Hour))
	connections := connect(t)
	run := func(args ...string) string {
		t.Helper()
		got := clitest.Run(Noun(connections), append([]string{"calendar"}, args...)...)
		if got.Status != 0 {
			t.Errorf("%q: %+v", args, got)
		}
		return got.Out
	}
	home := calendartest.Name
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"list"}, home + "\tlocal\t\tup-to-date\t\n"},
		{[]string{"events", "--from", "2026-03-04", "--until", "2026-03-04", "--calendar", home}, "2026-03-04 15:00 – 16:00\tStandup\t\t" + home + "\n"},
		{[]string{"new", "lunch", "2026-03-05", "12:30", "--calendar", home}, "When\t2026-03-05 12:30 – 13:30\nEvent\tlunch\nLocation\t\nCalendar\t" + home + "\nCall\t\nLink\t\nAttendees\t\nDescription\t\n"},
		{[]string{"add", "Other"}, "Calendar\tOther\nKind\tlocal\nKept in\t\nState\tup-to-date\nError\t\n"},
		{[]string{"remove", "Other", "--yes"}, "Other\tRemoved\n"},
		{[]string{"sync"}, ""},
	} {
		if got := run(tc.args...); got != tc.want {
			t.Errorf("%q printed %q, want %q", tc.args, got, tc.want)
		}
	}
	if got := run("search", "plann"); !strings.Contains(got, "\tPlanning\t") || strings.Contains(got, "Standup") {
		t.Errorf("search: %q", got)
	}
	if got := run("show", "planning"); !strings.Contains(got, "Description\tthe plan\n") {
		t.Errorf("show: %q", got)
	}
	if got := run("join"); !strings.HasSuffix(got, "\tPlanning\n") {
		t.Errorf("join: %q", got)
	}
	if got := strings.TrimSuffix(browser.Ran(t), "|"); got != "https://meet.google.com/abc-defg-hij" {
		t.Errorf("the browser ran with %q", got)
	}
	run("delete", "planning", "--yes")
	if got := run("next"); got != "nothing in the next 31 days\n" {
		t.Errorf("next, once it is deleted: %q", got)
	}
}

// TestTheNextEventIsFollowed changes the calendar, then waits for an event
// to start.
func TestTheNextEventIsFollowed(t *testing.T) {
	dbustest.Session(t)
	served := startCalendars(t)
	meeting(t, served, "Later", time.Now().Add(time.Hour))
	on, err := onCalendar1(connect(t)).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for next, err := range on.Follow(t.Context()) {
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, next.Event.Summary)
		if len(names) == 1 {
			meeting(t, served, "Soon", time.Now().Truncate(time.Second).Add(2*time.Second))
		}
		if len(names) == 3 {
			break
		}
	}
	if want := []string{"Later", "Soon", "Later"}; !slices.Equal(names, want) {
		t.Errorf("followed %q, want %q", names, want)
	}
}

func TestWithoutTheService(t *testing.T) {
	dbustest.Session(t)
	connections := connect(t)
	for _, verb := range []string{"list", "events", "next", "watch"} {
		if got := clitest.Run(Noun(connections), "calendar", verb); got.Status != 3 || !strings.Contains(got.Err, "the calendar service is not running") {
			t.Errorf("%s: %+v", verb, got)
		}
	}
}
