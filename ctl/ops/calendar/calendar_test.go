package calendar

import (
	"context"
	"errors"
	"iter"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// inUTC prints and reads the times of a test in one zone.
func inUTC(t *testing.T) {
	t.Helper()
	local := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = local })
}

// at is a time of March 2026, a Wednesday the 4th.
func at(day, hour, minute int) time.Time {
	return time.Date(2026, time.March, day, hour, minute, 0, 0, time.UTC)
}

// fakeAgenda is a week of events, seen on the 4th at noon.
type fakeAgenda struct {
	events  []Event
	asked   []string
	opened  []string
	failure error
}

func newFakeAgenda() *fakeAgenda {
	return &fakeAgenda{events: []Event{
		{UID: "trip", Summary: "Trip", Start: at(4, 0, 0), End: at(6, 0, 0), AllDay: true, Calendar: "Home", Path: "/cal/home/trip.ics"},
		{
			UID: "standup", Summary: "Standup", Start: at(4, 11, 50), End: at(4, 12, 10), Location: "Room 1", Description: "Agenda", URL: "https://example.org/standup",
			Call: "https://meet.google.com/abc", Attendees: []Person{{Name: "Ann B", Address: "ann@example.org"}, {Address: "bob@example.org"}},
			Calendar: "Work", Color: "#ff0000", Path: "/cal/work/standup.ics",
		},
		{UID: "dentist", Summary: "Dentist", Start: at(4, 15, 0), End: at(4, 15, 0), Calendar: "Home", Path: "/cal/home/dentist.ics"},
		{UID: "standup", Summary: "Standup", Start: at(5, 11, 50), End: at(5, 12, 10), Call: "https://meet.google.com/abc", Calendar: "Work", Path: "/cal/work/standup.ics"},
		{UID: "retro", Summary: "Retro", Start: at(6, 23, 0), End: at(7, 1, 0), Call: "https://zoom.us/j/1", Calendar: "Work", Path: "/cal/work/retro.ics"},
	}}
}

func (f *fakeAgenda) Now() time.Time { return at(4, 12, 0) }

func (f *fakeAgenda) Calendars(context.Context) ([]Calendar, error) {
	return []Calendar{{Name: "Work", Color: "#ff0000", Folder: "/cal/work"}, {Name: "Home", Folder: "/cal/home"}}, f.failure
}

func (f *fakeAgenda) Between(_ context.Context, from, until time.Time) ([]Event, error) {
	f.asked = append(f.asked, from.Format("02T15:04")+" "+until.Format("02T15:04"))
	return slices.Clone(f.events), f.failure
}

func (f *fakeAgenda) Follow(context.Context) iter.Seq2[Next, error] {
	return func(yield func(Next, error) bool) {
		if yield(Next{Event: &f.events[2]}, nil) && yield(Next{}, nil) && f.failure != nil {
			yield(Next{}, f.failure)
		}
	}
}

func (f *fakeAgenda) Open(link string) error {
	f.opened = append(f.opened, link)
	return f.failure
}

func (f *fakeAgenda) on(console clitest.Console, args ...string) clitest.Outcome {
	return console.Run(noun(clitest.Service[agenda](f)), append([]string{"calendar"}, args...)...)
}

const (
	tripRow    = "2026-03-04 – 2026-03-05\tTrip\t\tHome\n"
	standupRow = "2026-03-04 11:50 – 12:10\tStandup\tRoom 1\tWork\n"
	dentistRow = "2026-03-04 15:00\tDentist\t\tHome\n"
	againRow   = "2026-03-05 11:50 – 12:10\tStandup\t\tWork\n"
	retroRow   = "2026-03-06 23:00 – 2026-03-07 01:00\tRetro\t\tWork\n"

	dentistJSON = `{"uid":"dentist","summary":"Dentist","start":"2026-03-04T15:00:00Z","end":"2026-03-04T15:00:00Z","all_day":false,"calendar":"Home","path":"/cal/home/dentist.ics"}`
	standupJSON = `{"uid":"standup","summary":"Standup","start":"2026-03-04T11:50:00Z","end":"2026-03-04T12:10:00Z","all_day":false,"location":"Room 1","description":"Agenda","url":"https://example.org/standup","call":"https://meet.google.com/abc","attendees":[{"name":"Ann B","address":"ann@example.org"},{"address":"bob@example.org"}],"calendar":"Work","color":"#ff0000","path":"/cal/work/standup.ics"}`
)

func TestCommands(t *testing.T) {
	inUTC(t)
	misused := func(verb string) string {
		return "\nRun 'lysctl calendar " + verb + " --help' for how to use it.\n"
	}
	const coming, all = "04T12:00 04T12:00", tripRow + standupRow + dentistRow + againRow + retroRow
	for _, tc := range []struct {
		args   []string
		want   clitest.Outcome
		asked  string
		opened string
	}{
		{args: []string{"list"}, want: clitest.Outcome{Out: "Work\t/cal/work\nHome\t/cal/home\n"}},
		{args: []string{"list", "--json"}, want: clitest.Outcome{Out: `[{"name":"Work","color":"#ff0000","folder":"/cal/work"},{"name":"Home","folder":"/cal/home"}]` + "\n"}},

		{args: []string{"events"}, want: clitest.Outcome{Out: all}, asked: "04T12:00 11T12:00"},
		{args: []string{"events", "--from", "today", "--until", "today"}, want: clitest.Outcome{Out: all}, asked: "04T00:00 05T00:00"},
		{args: []string{"events", "--from", "yesterday", "--until", "tomorrow"}, want: clitest.Outcome{Out: all}, asked: "03T00:00 06T00:00"},
		{args: []string{"events", "--from", "2026-03-10"}, want: clitest.Outcome{Out: all}, asked: "10T00:00 17T00:00"},
		{args: []string{"events", "--from", "2026-03-10T08:30", "--until", "2026-03-10 09:00"}, want: clitest.Outcome{Out: all}, asked: "10T08:30 10T09:00"},
		{args: []string{"events", "--until", "2026-03-10T09:00:00Z"}, want: clitest.Outcome{Out: all}, asked: "04T12:00 10T09:00"},
		{args: []string{"events", "--calendar", "home"}, want: clitest.Outcome{Out: tripRow + dentistRow}, asked: "04T12:00 11T12:00"},
		{args: []string{"events", "--calendar", "gone"}, want: clitest.Outcome{Status: 1, Err: "lysctl calendar events: the fake service: no calendar is called \"gone\"\n"}, asked: "04T12:00 11T12:00"},
		{args: []string{"events", "--until", "yesterday"}, want: clitest.Outcome{Status: 2, Err: "lysctl calendar events: the end is not after the start" + misused("events")}},
		{args: []string{"events", "--until", "2028-01-01"}, want: clitest.Outcome{Status: 2, Err: "lysctl calendar events: the time is longer than 366 days" + misused("events")}},
		{args: []string{"events", "--from", "soon"}, want: clitest.Outcome{Status: 2, Err: "lysctl calendar events: --from: \"soon\" is not a time such as 2026-03-04, today or 2026-03-04T15:30" + misused("events")}},

		{args: []string{"show", "standup"}, asked: coming, want: clitest.Outcome{Out: "When\t2026-03-04 11:50 – 12:10\nEvent\tStandup\nLocation\tRoom 1\nCalendar\tWork\nCall\thttps://meet.google.com/abc\nLink\thttps://example.org/standup\nAttendees\tAnn B <ann@example.org>, bob@example.org\nDescription\tAgenda\nFile\t/cal/work/standup.ics\n"}},
		{args: []string{"show", "standup", "--json"}, asked: coming, want: clitest.Outcome{Out: standupJSON + "\n"}},
		{args: []string{"show", "gone"}, asked: coming, want: clitest.Outcome{Status: 1, Err: "lysctl calendar show: the fake service: no event of the next 31 days is called \"gone\"\n"}},

		{args: []string{"next"}, asked: coming, want: clitest.Outcome{Out: "2026-03-04 15:00\tDentist\n"}},
		{args: []string{"next", "--json"}, asked: coming, want: clitest.Outcome{Out: `{"event":` + dentistJSON + "}\n"}},

		{args: []string{"join"}, asked: coming, opened: "https://meet.google.com/abc", want: clitest.Outcome{Out: "2026-03-04 11:50 – 12:10\tStandup\tRoom 1\n"}},
		{args: []string{"join", "RETRO"}, asked: coming, opened: "https://zoom.us/j/1", want: clitest.Outcome{Out: "2026-03-06 23:00 – 2026-03-07 01:00\tRetro\n"}},
		{args: []string{"join", "dentist"}, asked: coming, want: clitest.Outcome{Status: 1, Err: "lysctl calendar join: the fake service: no event of the next 31 days that has a call is called \"dentist\"\n"}},

		{args: []string{"watch"}, want: clitest.Outcome{Out: "2026-03-04 15:00\tDentist\nnothing in the next 31 days\n"}},
		{args: []string{"watch", "--json"}, want: clitest.Outcome{Out: `{"event":` + dentistJSON + "}\n" + `{"event":null}` + "\n"}},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			f := newFakeAgenda()
			if got := f.on(clitest.Console{}, tc.args...); got != tc.want {
				t.Errorf("got %+v\nwant %+v", got, tc.want)
			}
			if asked := strings.Join(f.asked, ", "); asked != tc.asked {
				t.Errorf("asked for %q, want %q", asked, tc.asked)
			}
			if opened := strings.Join(f.opened, ", "); opened != tc.opened {
				t.Errorf("opened %q, want %q", opened, tc.opened)
			}
		})
	}
}

func TestNothingToCome(t *testing.T) {
	inUTC(t)
	f := newFakeAgenda()
	f.events = f.events[:1]
	if got, want := f.on(clitest.Console{}, "next"), (clitest.Outcome{Out: "nothing in the next 31 days\n"}); got != want {
		t.Errorf("next: got %+v, want %+v", got, want)
	}
	if got := f.on(clitest.Console{}, "join"); got.Status != 1 || !strings.Contains(got.Err, "no event of the next 31 days has a call") {
		t.Errorf("join: %+v", got)
	}
}

func TestFailuresAreReported(t *testing.T) {
	for _, args := range []string{"list", "events", "show standup", "next", "join", "watch"} {
		f := newFakeAgenda()
		f.failure = errors.New("the disk is full")
		if got := f.on(clitest.Console{}, strings.Fields(args)...); got.Status != 1 || !strings.HasSuffix(got.Err, "the disk is full\n") {
			t.Errorf("%s: %+v", args, got)
		}
	}
}

func TestTerminal(t *testing.T) {
	inUTC(t)
	for _, args := range [][]string{{"list"}, {"events"}, {"show", "standup"}, {"next"}, {"watch"}} {
		clitest.Golden(t, args[0]+".golden", newFakeAgenda().on(clitest.Terminal, args...).Out)
	}
}

func TestCompletions(t *testing.T) {
	inUTC(t)
	const (
		standup = "Standup\t2026-03-04 11:50 – 12:10\n"
		retro   = "Retro\t2026-03-06 23:00 – 2026-03-07 01:00\n"
	)
	for _, tc := range []struct {
		words []string
		want  string
	}{
		{[]string{"show", ""}, "Trip\t2026-03-04 – 2026-03-05\n" + standup + "Dentist\t2026-03-04 15:00\n" + retro + ":4\n"},
		{[]string{"join", ""}, standup + retro + ":4\n"},
		{[]string{"events", "--calendar", ""}, "Work\t/cal/work\nHome\t/cal/home\n:4\n"},
	} {
		got := clitest.Run(noun(clitest.Service[agenda](newFakeAgenda())), append([]string{"__complete", "calendar"}, tc.words...)...)
		if got.Out != tc.want {
			t.Errorf("%q completes to %q, want %q", tc.words, got.Out, tc.want)
		}
	}
}
