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

// serve is the todos of a calendar with one todo, on the session bus of the
// test.
func serve(t *testing.T) (*service.Service, *dial.Connections) {
	t.Helper()
	dbustest.Session(t)
	s := calendartest.Serve(t, dbustest.SessionConn(t), time.Date(2026, time.March, 4, 12, 0, 0, 0, time.UTC))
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
		if got := clitest.Run(Noun(c), append([]string{"todo"}, strings.Fields(tc.args)...)...); got != tc.want {
			t.Errorf("%s: got %+v\nwant %+v", tc.args, got, tc.want)
		}
	}
}

func TestTodosOfOneNameAreToldApartByUID(t *testing.T) {
	s, c := serve(t)
	put(t, s, "bread")
	if got := clitest.Run(Noun(c), "todo", "done", "bread"); got.Status != 1 || !strings.Contains(got.Err, "by its uid") {
		t.Errorf("done: %+v", got)
	}
	tasks, err := s.OpenTodos(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	if got := clitest.Run(Noun(c), "todo", "done", tasks[0].UID); got.Status != 0 {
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
