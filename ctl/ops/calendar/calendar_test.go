package calendar

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/ops/internal/calendars"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) {
	time.Local = time.UTC
	testhome.Run(m)
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// at is a time of March 2026, a Wednesday the 4th.
func at(day, hour, minute int) time.Time {
	return time.Date(2026, time.March, day, hour, minute, 0, 0, time.UTC)
}

// change is what takes back each change of a fakeAgenda.
const change = "7"

// fakeAgenda is a week of events, seen on the 4th at noon.
type fakeAgenda struct {
	events  []Event
	asked   []string
	opened  []string
	did     []string
	failure error
	// immovable is why no event can go to another calendar.
	immovable error
}

func newFakeAgenda() *fakeAgenda {
	return &fakeAgenda{events: []Event{
		{UID: "trip", Summary: "Trip", Start: at(4, 0, 0), End: at(6, 0, 0), AllDay: true, Calendar: "Home", in: "home", goes: true},
		{
			UID: "standup", Summary: "Standup", Start: at(4, 11, 50), End: at(4, 12, 10), Location: "Room 1", Description: "Agenda", URL: "https://example.org/standup",
			Call: "https://meet.google.com/abc", Attendees: []Person{{Name: "Ann B", Address: "ann@example.org"}, {Address: "bob@example.org"}},
			Calendar: "Work", Color: "#ff0000", in: "work", goes: true,
		},
		{UID: "dentist", Summary: "Dentist", Start: at(4, 15, 0), End: at(4, 15, 0), Calendar: "Home", in: "home", goes: true},
		{UID: "standup", Summary: "Standup", Start: at(5, 11, 50), End: at(5, 12, 10), Call: "https://meet.google.com/abc", Calendar: "Work", in: "work", goes: true},
		{UID: "retro", Summary: "Retro", Start: at(6, 23, 0), End: at(7, 1, 0), Call: "https://zoom.us/j/1", Calendar: "Work", in: "work", goes: true},
	}}
}

func (f *fakeAgenda) Now() time.Time { return at(4, 12, 0) }

func (f *fakeAgenda) Calendars(context.Context) ([]calendarapi.Calendar, error) {
	both := calendarapi.Holds{Events: true, Todos: true}
	return []calendarapi.Calendar{
		{ID: "work", Kind: calendarapi.Online, Account: "ann", Look: calendarapi.Look{Name: "Work", Color: "#ff0000"}, Holds: both, State: calendarapi.Offline, Error: "no route", Waiting: 2},
		{ID: "home", Kind: calendarapi.Folder, Place: "/cal/home", Look: calendarapi.Look{Name: "Home"}, Holds: both, State: calendarapi.Ready, ForEvents: true},
	}, f.failure
}

func (f *fakeAgenda) do(what ...any) error {
	f.did = append(f.did, strings.TrimSpace(fmt.Sprintln(what...)))
	return f.failure
}

func (f *fakeAgenda) AddCalendar(_ context.Context, n calendarapi.NewCalendar) (calendarapi.AddedCalendar, error) {
	return calendarapi.AddedCalendar{ID: "home", Undo: change}, f.do("add", n.Kind, n.Name, n.Place+n.Account)
}

func (f *fakeAgenda) RemoveCalendar(_ context.Context, id calendarapi.CalendarID, r calendarapi.Reach) (calendarapi.Token, error) {
	return change, f.do("remove", id, r)
}

func (f *fakeAgenda) Sync(context.Context) error { return f.do("sync") }

func (f *fakeAgenda) Search(_ context.Context, words string) ([]Event, error) {
	return slices.Clone(f.events[2:]), f.do("search", words)
}

func (f *fakeAgenda) Full(_ context.Context, events []Event) ([]Event, error) {
	return events, f.failure
}

func (f *fakeAgenda) New(_ context.Context, to calendarapi.Calendar, words string) (Changed, error) {
	return Changed{f.events[2], calendars.Change{Undo: change}}, f.do("new", to.ID, words)
}

func (f *fakeAgenda) Kept(_ context.Context, e Event) (calendarapi.Event, error) {
	kept := calendarapi.Event{Summary: e.Summary, Location: e.Location, Start: calendarapi.At(e.Start), End: calendarapi.At(e.End), Categories: []string{"kept"}}
	if e.UID == "standup" {
		kept.Rule = "FREQ=DAILY"
	}
	return kept, f.failure
}

func (f *fakeAgenda) Change(_ context.Context, e Event, times calendarapi.Scope, from, to calendarapi.Event, tell calendarapi.Tell) (calendarapi.Changed, error) {
	return calendarapi.Changed{Key: e.key, Undo: change}, f.do("change", e.UID, times, tell, to.Summary, to.Start.In(time.UTC).Format("02T15:04"), to.End.In(time.UTC).Format("02T15:04"), to.Location, to.Rule, len(to.Categories))
}

func (f *fakeAgenda) Move(_ context.Context, _ calendarapi.Key, to calendarapi.CalendarID) (calendarapi.Changed, error) {
	if f.immovable != nil {
		return calendarapi.Changed{}, f.immovable
	}
	return calendarapi.Changed{Undo: "8"}, f.do("move", to)
}

func (f *fakeAgenda) Of(context.Context, calendarapi.Key) (Event, error) {
	return f.events[2], f.failure
}

func (f *fakeAgenda) Answer(_ context.Context, e Event, times calendarapi.Scope, a ical.Answer, comment string) (Changed, error) {
	return Changed{e, calendars.Change{Undo: change}}, f.do("answer", e.UID, e.Start.Day(), times, a, comment)
}

func (f *fakeAgenda) Delete(_ context.Context, e Event, times calendarapi.Scope, tell calendarapi.Tell) (calendarapi.Token, error) {
	return change, f.do("delete", e.UID, e.Start.Day(), times, tell)
}

// refused is the problem that settling changes something of.
const refused = 1

func (f *fakeAgenda) Problems(context.Context) ([]calendarapi.Problem, error) {
	return []calendarapi.Problem{
		{ID: refused, Kind: calendarapi.Refused, Calendar: "work", Summary: "Retro", Text: "too long", At: at(4, 9, 0).Unix()},
		{ID: -2, Kind: calendarapi.Unsent, Calendar: "home", Summary: "Trip", Text: "no mail", At: at(4, 9, 0).Unix()},
		{ID: 3, Kind: calendarapi.Copied, Calendar: "work", Summary: "Standup", At: at(4, 9, 0).Unix()},
		{ID: 4, Kind: calendarapi.Revived, Calendar: "work", Summary: "Standup", At: at(4, 9, 0).Unix()},
	}, f.failure
}

func (f *fakeAgenda) Settle(_ context.Context, id int64) (calendarapi.Token, error) {
	if id != refused {
		return "", f.do("settle", id)
	}
	return change, f.do("settle", id)
}

func (f *fakeAgenda) Undo(_ context.Context, of calendarapi.Token) (calendarapi.Token, error) {
	return change, f.do("undo", of)
}

func (f *fakeAgenda) Retry(_ context.Context, id int64) error { return f.do("retry", id) }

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

	undoRow = "to undo:\tlysctl calendar undo " + change + "\n"

	homeRecord    = "Calendar\tHome\nKind\tics-folder\nKept in\t/cal/home\nState\tup-to-date\nError\t\n"
	dentistRecord = "When\t2026-03-04 15:00\nEvent\tDentist\nLocation\t\nCalendar\tHome\nCall\t\nLink\t\nAttendees\t\nDescription\t\n"

	homeJSON    = `{"id":"home","name":"Home","color":"","kind":"ics-folder","folder":"/cal/home","events":true,"todos":true,"read_only":false,"state":"up-to-date","waiting":0}`
	dentistJSON = `{"uid":"dentist","summary":"Dentist","start":"2026-03-04T15:00:00Z","end":"2026-03-04T15:00:00Z","all_day":false,"calendar":"Home"}`
	standupJSON = `{"uid":"standup","summary":"Standup","start":"2026-03-04T11:50:00Z","end":"2026-03-04T12:10:00Z","all_day":false,"location":"Room 1","description":"Agenda","url":"https://example.org/standup","call":"https://meet.google.com/abc","attendees":[{"name":"Ann B","address":"ann@example.org"},{"address":"bob@example.org"}],"calendar":"Work","color":"#ff0000"}`
)

func TestCommands(t *testing.T) {
	misused := func(verb string) string {
		return "\nRun 'lysctl calendar " + verb + " --help' for how to use it.\n"
	}
	const coming, all = "04T12:00 04T12:00", tripRow + standupRow + dentistRow + againRow + retroRow
	for _, tc := range []struct {
		args   []string
		want   clitest.Outcome
		asked  string
		opened string
		did    string
	}{
		{args: []string{"list"}, want: clitest.Outcome{Out: "Work\tserver\tann\toffline\tno route\nHome\tics-folder\t/cal/home\tup-to-date\t\n"}},
		{args: []string{"list", "--json"}, want: clitest.Outcome{Out: `[{"id":"work","name":"Work","color":"#ff0000","kind":"server","account":"ann","events":true,"todos":true,"read_only":false,"state":"offline","error":"no route","waiting":2},` + homeJSON + "]\n"}},
		{args: []string{"add", "Home", "--folder", "/cal/home"}, did: "add ics-folder Home /cal/home", want: clitest.Outcome{Out: homeRecord + undoRow}},
		{args: []string{"add", "Home"}, did: "add local Home", want: clitest.Outcome{Out: homeRecord + undoRow}},
		{args: []string{"add", "Home", "--url", "https://a", "--account", "ann"}, want: clitest.Outcome{Status: 2, Err: "lysctl calendar add: a calendar is in one place: give a folder, an address or an account" + misused("add")}},
		{args: []string{"remove", "work", "--yes"}, did: "remove work own", want: clitest.Outcome{Out: "Work\tRemoved\t" + undoRow}},
		{args: []string{"remove", "work", "--originals", "--yes"}, did: "remove work originals", want: clitest.Outcome{Out: "Work\tRemoved\t" + undoRow}},
		{args: []string{"sync"}, did: "sync"},
		{args: []string{"search", "den", "tist"}, did: "search den tist", want: clitest.Outcome{Out: dentistRow + againRow + retroRow}},
		{args: []string{"create", "lunch", "friday", "12:30"}, did: "new home lunch friday 12:30", want: clitest.Outcome{Out: dentistRecord + undoRow}},
		{args: []string{"create", "lunch", "--calendar", "work"}, did: "new work lunch", want: clitest.Outcome{Out: dentistRecord + undoRow}},
		{args: []string{"edit", "dentist", "friday", "at", "Main", "Street"}, asked: coming, did: "change dentist this guests Dentist 06T15:00 06T15:00 Main Street  1", want: clitest.Outcome{Out: dentistRecord + undoRow}},
		{args: []string{"edit", "standup", "daily", "standup", "12:30", "--times", "later", "--tell", "nobody"}, asked: coming, did: "change standup later nobody standup 04T12:30 04T12:50 Room 1 FREQ=DAILY 1", want: clitest.Outcome{Out: dentistRecord + undoRow}},
		{args: []string{"edit", "standup", "--clear", "location", "--clear", "categories"}, asked: coming, did: "change standup this guests Standup 04T11:50 04T12:10  FREQ=DAILY 0", want: clitest.Outcome{Out: dentistRecord + undoRow}},
		{args: []string{"edit", "standup", "--clear", "repeat", "--times", "all"}, asked: coming, did: "change standup all guests Standup 04T11:50 04T12:10 Room 1  1", want: clitest.Outcome{Out: dentistRecord + undoRow}},
		{args: []string{"edit", "dentist", "--calendar", "work"}, asked: coming, did: "move work", want: clitest.Outcome{Out: dentistRecord + "to undo:\tlysctl calendar undo 8\n"}},
		{args: []string{"edit", "dentist", "check-up", "--calendar", "work"}, asked: coming, did: "change dentist this guests check-up 04T15:00 04T15:00   1, move work", want: clitest.Outcome{Out: dentistRecord + "to undo:\tlysctl calendar undo 8 && lysctl calendar undo 7\n"}},
		{args: []string{"edit", "dentist", "check-up", "--calendar", "work", "--json"}, asked: coming, did: "change dentist this guests check-up 04T15:00 04T15:00   1, move work", want: clitest.Outcome{Out: strings.TrimSuffix(dentistJSON, "}") + `,"undo":"8","undo_then":["7"]}` + "\n"}},
		{args: []string{"edit", "dentist", "Dentist", "--calendar", "home"}, asked: coming, want: clitest.Outcome{Out: dentistRecord}},
		{args: []string{"edit", "dentist"}, want: clitest.Outcome{Status: 2, Err: "lysctl calendar edit: there is nothing to change: say what is to be another, or what to clear" + misused("edit")}},
		{args: []string{"edit", "dentist", " "}, want: clitest.Outcome{Status: 2, Err: "lysctl calendar edit: there is nothing to change: say what is to be another, or what to clear" + misused("edit")}},
		{args: []string{"edit", "dentist", "at", "Noma", "--clear", "location"}, asked: coming, want: clitest.Outcome{Status: 2, Err: "lysctl calendar edit: location is both given and to be cleared" + misused("edit")}},
		{args: []string{"edit", "standup", "every", "week"}, asked: coming, want: clitest.Outcome{Status: 2, Err: "lysctl calendar edit: how it repeats is not for one time to change: give --times later or all" + misused("edit")}},
		{args: []string{"edit", "gone", "friday"}, asked: coming, want: clitest.Outcome{Status: 1, Err: "lysctl calendar edit: the fake service: no event of the next 31 days is called \"gone\"\n"}},
		{args: []string{"edit", "dentist", "--calendar", "gone"}, asked: coming, want: clitest.Outcome{Status: 1, Err: "lysctl calendar edit: the fake service: no calendar is called \"gone\"\n"}},
		{args: []string{"answer", "standup", "maybe", "--comment", "late"}, asked: coming, did: "answer standup 4 all TENTATIVE late", want: clitest.Outcome{Out: "2026-03-04 11:50 – 12:10\tStandup\tRoom 1\t" + undoRow}},
		{args: []string{"delete", "standup", "--yes"}, asked: coming, did: "delete standup 4 this guests", want: clitest.Outcome{Out: "Standup\tRemoved\t" + undoRow}},
		{args: []string{"delete", "retro", "--times", "later", "--tell", "nobody", "--yes"}, asked: coming, did: "delete retro 6 later nobody", want: clitest.Outcome{Out: "Retro\tRemoved\t" + undoRow}},
		{args: []string{"problems"}, want: clitest.Outcome{Out: "Retro\tWork\tThe server did not accept this change.\ttoo long\n" +
			"Trip\tHome\tThe message about this could not be sent.\tno mail\n" +
			"Standup\tWork\tThis was changed in two places, and both are kept.\t\n" +
			"Standup\tWork\tThis was deleted elsewhere after it was changed here, and is back.\t\n"}},
		{args: []string{"settle", "retro", "retry"}, did: "retry 1"},
		{args: []string{"settle", "retro", "give-up"}, did: "settle 1", want: clitest.Outcome{Out: undoRow}},
		{args: []string{"settle", "trip", "give-up"}, did: "settle -2"},
		{args: []string{"settle", "3", "give-up"}, did: "settle 3"},
		{args: []string{"settle", "3", "retry"}, want: clitest.Outcome{Status: 1, Err: "lysctl calendar settle: the fake service: there is nothing to send again of \"3\"; give it up\n"}},
		{args: []string{"settle", "standup", "give-up"}, want: clitest.Outcome{Status: 1, Err: "lysctl calendar settle: the fake service: 2 changes to \"standup\" did not go through; name one by its id\n"}},
		{args: []string{"settle", "gone", "give-up"}, want: clitest.Outcome{Status: 1, Err: "lysctl calendar settle: the fake service: no change to \"gone\" waits to be settled\n"}},

		{args: []string{"settle", "retro", "retry", "--json"}, did: "retry 1", want: clitest.Outcome{Out: "{}\n"}},
		{args: []string{"settle", "retro", "give-up", "--json"}, did: "settle 1", want: clitest.Outcome{Out: `{"undo":"7"}` + "\n"}},
		{args: []string{"delete", "standup", "--yes", "--json"}, asked: coming, did: "delete standup 4 this guests", want: clitest.Outcome{Out: `{"name":"Standup","undo":"7"}` + "\n"}},
		{args: []string{"undo", "5"}, did: "undo 5", want: clitest.Outcome{Out: undoRow}},
		{args: []string{"undo"}, want: clitest.Outcome{Status: 2, Err: "lysctl calendar undo: CHANGE is missing" + misused("undo")}},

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

		{args: []string{"show", "standup"}, asked: coming, want: clitest.Outcome{Out: "When\t2026-03-04 11:50 – 12:10\nEvent\tStandup\nLocation\tRoom 1\nCalendar\tWork\nCall\thttps://meet.google.com/abc\nLink\thttps://example.org/standup\nAttendees\tAnn B <ann@example.org>, bob@example.org\nDescription\tAgenda\n"}},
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
			if did := strings.Join(f.did, ", "); did != tc.did {
				t.Errorf("did %q, want %q", did, tc.did)
			}
			if opened := strings.Join(f.opened, ", "); opened != tc.opened {
				t.Errorf("opened %q, want %q", opened, tc.opened)
			}
		})
	}
}

func TestNothingToCome(t *testing.T) {
	f := newFakeAgenda()
	f.events = f.events[:1]
	if got, want := f.on(clitest.Console{}, "next"), (clitest.Outcome{Out: "nothing in the next 31 days\n"}); got != want {
		t.Errorf("next: got %+v, want %+v", got, want)
	}
	if got := f.on(clitest.Console{}, "join"); got.Status != 1 || !strings.Contains(got.Err, "no event of the next 31 days has a call") {
		t.Errorf("join: %+v", got)
	}
}

func TestTheNextEventIsOneTheUserGoesTo(t *testing.T) {
	f := newFakeAgenda()
	f.events[2].goes = false
	if got, want := f.on(clitest.Console{}, "next"), (clitest.Outcome{Out: againRow}); !strings.HasPrefix(got.Out, "2026-03-05 11:50 – 12:10\tStandup") {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestNothingIsAddedWhereNoCalendarTakesIt(t *testing.T) {
	all, _ := newFakeAgenda().Calendars(t.Context())
	if _, err := calendars.Target(all[:1], "", func(c calendarapi.Calendar) bool { return c.ForEvents }); err == nil {
		t.Error("there is a usual calendar where none is")
	}
}

func TestFailuresAreReported(t *testing.T) {
	for _, args := range []string{"list", "add Home", "remove work --yes", "sync", "events", "search a", "show standup", "next", "join", "watch", "create a", "edit standup b", "answer standup accept", "delete standup --yes", "problems", "settle retro retry", "settle retro give-up", "undo 5"} {
		f := newFakeAgenda()
		f.failure = errors.New("the disk is full")
		if got := f.on(clitest.Console{}, strings.Fields(args)...); got.Status != 1 || !strings.HasSuffix(got.Err, "the disk is full\n") {
			t.Errorf("%s: %+v", args, got)
		}
	}
}

func TestAnEditThatFailsHalfwayIsTakenBack(t *testing.T) {
	f := newFakeAgenda()
	f.immovable = errors.New("it cannot go there")
	got := f.on(clitest.Console{}, "edit", "dentist", "check-up", "--calendar", "work")
	if got.Status != 1 || got.Out != "" || !strings.HasSuffix(got.Err, "it cannot go there\n") {
		t.Errorf("got %+v", got)
	}
	if len(f.did) != 2 || f.did[1] != "undo "+change {
		t.Errorf("did %q", f.did)
	}
}

func TestTerminal(t *testing.T) {
	for _, args := range [][]string{{"list"}, {"events"}, {"show", "standup"}, {"next"}, {"watch"}} {
		clitest.Golden(t, args[0]+".golden", newFakeAgenda().on(clitest.Terminal, args...).Out)
	}
}

func TestCompletions(t *testing.T) {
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
		{[]string{"events", "--calendar", ""}, "Work\tann\nHome\t/cal/home\n:4\n"},
	} {
		got := clitest.Run(noun(clitest.Service[agenda](newFakeAgenda())), append([]string{"__complete", "calendar"}, tc.words...)...)
		if got.Out != tc.want {
			t.Errorf("%q completes to %q, want %q", tc.words, got.Out, tc.want)
		}
	}
}

func TestWhyNobodyIsNotToldIsSaid(t *testing.T) {
	f := newFakeAgenda()
	f.failure = calendarapi.ErrTold
	got := f.on(clitest.Console{}, "delete", "retro", "--tell", "nobody", "--yes")
	if got.Status != 1 || !strings.Contains(got.Err, "the calendar's server tells the others by itself") {
		t.Errorf("got %+v", got)
	}
}
