package todo

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/calendartest"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) {
	time.Local = time.UTC
	testhome.Run(m)
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func now() time.Time { return time.Date(2026, time.March, 4, 12, 0, 0, 0, time.UTC) }

func on(c *dial.Connections) op.Noun { return noun(onCalendar1(c), now) }

// serve is the todos of a calendar with one todo, on the session bus of the
// test.
func serve(t *testing.T) (*service.Service, *dial.Connections) {
	t.Helper()
	dbustest.Session(t)
	s := calendartest.Serve(t, dbustest.SessionConn(t), now())
	put(t, s, "bread")
	c := dial.New()
	t.Cleanup(func() { _ = c.Close() })
	return s, c
}

func put(t *testing.T, s *service.Service, summary string) {
	t.Helper()
	due := calendarapi.DayOf(time.Date(2026, time.March, 6, 0, 0, 0, 0, time.UTC))
	if _, err := s.AddTodo(t.Context(), calendarapi.Place{}, calendarapi.Todo{Summary: summary, Due: due}, calendarapi.RemindAsGiven); err != nil {
		t.Fatal(err)
	}
}

func TestCommands(t *testing.T) {
	_, c := serve(t)
	const home, breadRow = calendartest.Name, "bread\t2026-03-06\t" + calendartest.Name
	undo := func(change string) string { return "\tto undo:\tlysctl calendar undo " + change + "\n" }
	for _, tc := range []struct {
		args string
		want clitest.Outcome
	}{
		{"list", clitest.Outcome{Out: breadRow + "\t\n"}},
		{"create buy milk 2026-03-09", clitest.Outcome{Out: "buy milk\t2026-03-09\t" + home + undo("1")}},
		{"create pay --list " + home, clitest.Outcome{Out: "pay\t" + home + undo("2")}},
		{"create pay --list gone", clitest.Outcome{Status: 1, Err: "lysctl todo create: the calendar service: no calendar is called \"gone\"\n"}},
		{"search brea", clitest.Outcome{Out: breadRow + "\t\n"}},
		{"search butter", clitest.Outcome{Err: "No todo has these words.\n"}},
		{"done BREAD", clitest.Outcome{Out: breadRow + undo("3")}},
		{"done bread", clitest.Outcome{Status: 1, Err: "lysctl todo done: the calendar service: no todo is called \"bread\"\n"}},
		{"list --done --list " + home, clitest.Outcome{Out: breadRow + "\t2026-03-04 12:00\n"}},
		{"reopen bread", clitest.Outcome{Out: breadRow + undo("4")}},
		{"delete bread --yes", clitest.Outcome{Out: breadRow + undo("5")}},
		{"reopen bread", clitest.Outcome{Status: 1, Err: "lysctl todo reopen: the calendar service: no todo is called \"bread\"\n"}},
	} {
		if got := clitest.Run(on(c), append([]string{"todo"}, strings.Fields(tc.args)...)...); got != tc.want {
			t.Errorf("%s: got %+v\nwant %+v", tc.args, got, tc.want)
		}
	}
}

func TestATodoIsEdited(t *testing.T) {
	const home = calendartest.Name
	undo := func(changes string) string { return "\nto undo:\t" + changes + "\n" }
	misused := func(why string) clitest.Outcome {
		return clitest.Outcome{Status: 2, Err: "lysctl todo edit: " + why + "\nRun 'lysctl todo edit --help' for how to use it.\n"}
	}
	for _, tc := range []struct {
		args string
		want clitest.Outcome
		// list is what there is then.
		list string
	}{
		{"edit bread tomorrow", clitest.Outcome{Out: "bread\t2026-03-05\t" + home + undo("lysctl calendar undo 2")}, "bread\t2026-03-05\t" + home},
		{"edit bread rye bread", clitest.Outcome{Out: "rye bread\t2026-03-06\t" + home + undo("lysctl calendar undo 2")}, "rye bread\t2026-03-06\t" + home},
		{"edit bread 9:00 !!", clitest.Outcome{Out: "bread\t2026-03-06 09:00\t" + home + undo("lysctl calendar undo 2")}, "bread\t2026-03-06 09:00\t" + home},
		{"edit bread --clear due", clitest.Outcome{Out: "bread\t" + home + undo("lysctl calendar undo 2")}, "bread\t\t" + home},
		{"edit bread --list Shop", clitest.Outcome{Out: "bread\t2026-03-06\tShop" + undo("lysctl calendar undo 2")}, "bread\t2026-03-06\tShop"},
		{"edit bread rolls --list Shop", clitest.Outcome{Out: "rolls\t2026-03-06\tShop" + undo("lysctl calendar undo 3 && lysctl calendar undo 2")}, "rolls\t2026-03-06\tShop"},
		{"edit bread bread --list " + home, clitest.Outcome{Out: "bread\t2026-03-06\t" + home + "\n"}, "bread\t2026-03-06\t" + home},
		{"edit bread", misused("there is nothing to change: say what is to be another, or what to clear"), "bread\t2026-03-06\t" + home},
		{"edit bread friday --clear due", misused("due is both given and to be cleared"), "bread\t2026-03-06\t" + home},
		{"edit bread --clear summary", misused("--clear: \"summary\" is not one of due, repeat, priority, location, categories"), "bread\t2026-03-06\t" + home},
		{"edit butter friday", clitest.Outcome{Status: 1, Err: "lysctl todo edit: the calendar service: no todo is called \"butter\"\n"}, "bread\t2026-03-06\t" + home},
		{"edit bread rolls --list gone", clitest.Outcome{Status: 1, Err: "lysctl todo edit: the calendar service: no calendar is called \"gone\"\n"}, "bread\t2026-03-06\t" + home},
	} {
		t.Run(tc.args, func(t *testing.T) {
			s, c := serve(t)
			if _, err := s.AddCalendar(t.Context(), calendarapi.NewCalendar{Kind: calendarapi.Local, Name: "Shop", Holds: calendarapi.Holds{Todos: true}}); err != nil {
				t.Fatal(err)
			}
			run := func(args ...string) clitest.Outcome { return clitest.Run(on(c), append([]string{"todo"}, args...)...) }
			got := run(strings.Fields(tc.args)...)
			if got != tc.want {
				t.Errorf("got %+v\nwant %+v", got, tc.want)
			}
			if list := run("list"); list.Out != tc.list+"\t\n" {
				t.Errorf("then there is %q, want %q", list.Out, tc.list)
			}
		})
	}
}

func TestOneTimeOfATodoDoesNotChangeHowItRepeats(t *testing.T) {
	s, c := serve(t)
	due := calendarapi.DayOf(now())
	if _, err := s.AddTodo(t.Context(), calendarapi.Place{}, calendarapi.Todo{Summary: "water", Due: due, Rule: "FREQ=DAILY"}, calendarapi.RemindAsGiven); err != nil {
		t.Fatal(err)
	}
	run := func(args string) clitest.Outcome {
		return clitest.Run(on(c), strings.Fields("todo edit water "+args)...)
	}
	for _, args := range []string{"every week", "--clear repeat", "--clear due"} {
		if got := run(args); got.Status != int(op.Misused) || !strings.Contains(got.Err, "give --times later or all") {
			t.Errorf("%s: %+v", args, got)
		}
	}
	if got := run("--clear due --times all"); got.Status != 0 || !strings.HasPrefix(got.Out, "water\t"+calendartest.Name) {
		t.Errorf("for all times: %+v", got)
	}
}

func TestTodosOfOneNameAreToldApartByUID(t *testing.T) {
	s, c := serve(t)
	put(t, s, "bread")
	if got := clitest.Run(on(c), "todo", "done", "bread"); got.Status != 1 || !strings.Contains(got.Err, "by its uid") {
		t.Errorf("done: %+v", got)
	}
	tasks, err := s.OpenTodos(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if got := clitest.Run(on(c), "todo", "done", tasks[0].UID); got.Status != 0 {
		t.Errorf("done by uid: %+v", got)
	}
}

func TestTheTodosAreFollowed(t *testing.T) {
	s, c := serve(t)
	k, err := onCalendar1(c).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var seen []int
	for todos, err := range follow(t.Context(), k) {
		if err != nil {
			t.Fatal(err)
		}
		if seen = append(seen, len(todos)); len(seen) == 2 {
			break
		}
		put(t, s, "milk")
	}
	if !slices.Equal(seen, []int{1, 2}) {
		t.Errorf("followed lists of %v todos", seen)
	}
}

// inFolder has every list in a folder.
type inFolder struct{ keeper }

func (k inFolder) Calendars(ctx context.Context) ([]calendarapi.Calendar, error) {
	all, err := k.keeper.Calendars(ctx)
	for i := range all {
		all[i].Kind, all[i].Place = calendarapi.Folder, "/cal/home"
	}
	return all, err
}

func TestTheTodosOfAListPastTheLimitsAreNotThere(t *testing.T) {
	_, c := serve(t)
	k, err := onCalendar1(c).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		limits op.Limits
		kept   int
	}{
		"all":  {func(op.Scope, string) bool { return true }, 1},
		"none": {func(op.Scope, string) bool { return false }, 0},
	} {
		l := limited{keeper: inFolder{k}, limits: tt.limits}
		open, err := l.OpenTodos(t.Context(), "")
		found, foundErr := l.SearchTodos(t.Context(), "bread", most)
		_, doneErr := l.DoneTodos(t.Context(), "", calendarapi.Task{}, most)
		if err := errors.Join(err, foundErr, doneErr); err != nil || len(open) != tt.kept || len(found) != tt.kept {
			t.Errorf("%s: listed %d and found %d, %v", name, len(open), len(found), err)
		}
	}
}
