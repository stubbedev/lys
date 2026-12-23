package calendar

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/opener/openertest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/shell/service/calendaripc"
)

// diary is what the shell serves.
type diary struct {
	events  dbustest.Var[[]calendaripc.Event]
	changes *feed.Tick
}

func (d *diary) Calendars() []calendaripc.Calendar {
	return []calendaripc.Calendar{{Name: "Work", Color: "#ff0000", Folder: "/cal/work"}}
}

func (d *diary) Between(from, until time.Time) []calendaripc.Event {
	return slices.DeleteFunc(slices.Clone(d.events.Load()), func(e calendaripc.Event) bool {
		return !e.End.After(from) || !e.Start.Before(until)
	})
}

func (d *diary) Changes() (<-chan struct{}, func()) { return d.changes.Subscribe() }

func (d *diary) set(events ...calendaripc.Event) {
	d.events.Store(events)
	feed.Notify(d.changes)
}

// startDiary serves events on the session bus of the test.
func startDiary(t *testing.T, events ...calendaripc.Event) *diary {
	t.Helper()
	d := &diary{changes: feed.NewTick()}
	d.events.Store(events)
	shellbustest.Serve(t, dbustest.SessionConn(t), calendaripc.NewDaemon(d).Export)
	return d
}

func meeting(summary string, start time.Time) calendaripc.Event {
	return calendaripc.Event{
		UID: summary, Summary: summary, Start: start, End: start.Add(time.Hour), MeetingURL: "https://meet.google.com/" + summary,
		Attendees: []calendaripc.Attendee{{Name: "Ann", Address: "ann@example.org"}}, Calendar: "Work", Path: "/cal/work/" + summary + ".ics",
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
	start := time.Date(2026, time.March, 4, 15, 0, 0, 0, time.UTC)
	desktop := openertest.New(t)
	startDiary(t, meeting("Standup", start), meeting("Planning", time.Now().Add(time.Hour)))
	browser := desktop.Handler(t, "browser", "x-scheme-handler/https")
	connections := connect(t)
	run := func(args ...string) clitest.Outcome {
		return clitest.Run(Noun(connections), append([]string{"calendar"}, args...)...)
	}
	if got, want := run("list"), (clitest.Outcome{Out: "Work\t/cal/work\n"}); got != want {
		t.Errorf("list: got %+v, want %+v", got, want)
	}
	if got, want := run("events", "--from", "2026-03-04", "--until", "2026-03-04", "--calendar", "work"), (clitest.Outcome{Out: "2026-03-04 15:00 – 16:00\tStandup\t\tWork\n"}); got != want {
		t.Errorf("events: got %+v, want %+v", got, want)
	}
	if got := run("show", "planning"); !strings.Contains(got.Out, "Attendees\tAnn <ann@example.org>\n") {
		t.Errorf("show: %+v", got)
	}
	if got := run("join"); got.Status != 0 || !strings.HasSuffix(got.Out, "\tPlanning\n") {
		t.Errorf("join: %+v", got)
	}
	if got := strings.TrimSuffix(browser.Ran(t), "|"); got != "https://meet.google.com/Planning" {
		t.Errorf("the browser ran with %q", got)
	}
}

// TestTheNextEventIsFollowed changes the calendar, then waits for an event
// to start.
func TestTheNextEventIsFollowed(t *testing.T) {
	dbustest.Session(t)
	later := meeting("Later", time.Now().Add(time.Hour))
	d := startDiary(t, later)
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
			d.set(meeting("Soon", time.Now().Truncate(time.Second).Add(2*time.Second)), later)
		}
		if len(names) == 3 {
			break
		}
	}
	if want := []string{"Later", "Soon", "Later"}; !slices.Equal(names, want) {
		t.Errorf("followed %q, want %q", names, want)
	}
}

func TestWithoutTheShell(t *testing.T) {
	dbustest.Session(t)
	connections := connect(t)
	for _, verb := range []string{"list", "events", "next", "watch"} {
		if got := clitest.Run(Noun(connections), "calendar", verb); got.Status != 3 || !strings.Contains(got.Err, "the calendar service is not running") {
			t.Errorf("%s: %+v", verb, got)
		}
	}
}
