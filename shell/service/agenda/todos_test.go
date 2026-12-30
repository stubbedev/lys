package agenda

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/ical"
)

func todo(name string, due calendarapi.Moment) calendarapi.Task {
	return calendarapi.Task{List: "work", Todo: calendarapi.Todo{Summary: name, Due: due}}
}

func onDay(d int) calendarapi.Moment {
	return calendarapi.DayOf(time.Date(2026, 6, d, 0, 0, 0, 0, time.UTC))
}

func names(tasks []calendarapi.Task) []string {
	var out []string
	for _, t := range tasks {
		out = append(out, t.Todo.Summary)
	}
	return out
}

func TestTheTodosOfADayAreInOrderAndTodayHasTheLateOnes(t *testing.T) {
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	planned := todo("planned", onDay(20))
	planned.Todo.Start = onDay(12)
	tasks := []calendarapi.Task{
		todo("at five", calendarapi.At(now.Add(5*time.Hour))), todo("today", onDay(10)), todo("late", onDay(2)),
		todo("some day", calendarapi.Moment{}), todo("tomorrow", onDay(11)), planned,
	}
	for day, want := range map[int][]string{9: nil, 10: {"late", "today", "at five"}, 11: {"tomorrow"}, 12: {"planned"}, 20: nil} {
		if got := names(OnDay(tasks, time.Date(2026, 6, day, 0, 0, 0, 0, time.UTC), now)); !slices.Equal(got, want) {
			t.Errorf("June %d has %q, want %q", day, got, want)
		}
	}
	for _, task := range tasks {
		if got, want := Late(task, now), task.Todo.Summary == "late"; got != want {
			t.Errorf("%s is late: %v", task.Todo.Summary, got)
		}
	}
}

func TestAPlanHasEachTodoOnce(t *testing.T) {
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	p := PlanOf([]calendarapi.Task{
		todo("some day", calendarapi.Moment{}), todo("at five", calendarapi.At(now.Add(5*time.Hour))), todo("next week", onDay(17)),
		todo("late", onDay(9)), todo("tomorrow", onDay(11)), todo("later", onDay(2)), todo("this morning", calendarapi.At(now.Add(-3*time.Hour))),
	}, now)
	for name, c := range map[string]struct {
		got  []calendarapi.Task
		want []string
	}{
		"late": {p.Late, []string{"later", "late"}}, "today": {p.Today, []string{"this morning", "at five"}},
		"coming": {p.Coming, []string{"tomorrow", "next week"}}, "any time": {p.Anytime, []string{"some day"}},
	} {
		if got := names(c.got); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	if p.Due() != 4 {
		t.Errorf("%d are due, want 4", p.Due())
	}
}

func TestAnotherDayTicksOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := follow(t, nil)
		defer r.Close()
		ticks, stop := r.Changes()
		defer stop()
		ticked := func() bool {
			synctest.Wait()
			select {
			case <-ticks:
				return true
			default:
				return false
			}
		}
		for _, step := range []struct {
			on   time.Duration
			want bool
		}{{11 * time.Hour, false}, {time.Hour, true}, {23 * time.Hour, false}, {time.Hour, true}} {
			r.w.Advance(step.on)
			if got := ticked(); got != step.want {
				t.Errorf("ticked %t at %s, want %t", got, r.w.Now(), step.want)
			}
		}
	})
}

func TestTheTodosAreReadAsTheyAreAskedForAndAgainAfterAChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := follow(t, nil)
		defer r.Close()
		if r.s.askedTodos != 0 {
			t.Error("the todos were read before anybody asked")
		}
		read := func() []string {
			r.Todos()
			synctest.Wait()
			return names(r.Todos().Open)
		}
		r.s.todos = []calendarapi.Task{todo("milk", onDay(1))}
		if got := read(); !slices.Equal(got, []string{"milk"}) || r.s.askedTodos != 1 {
			t.Errorf("%q after %d questions", got, r.s.askedTodos)
		}
		if got := r.Todos(); got.Color("work") != 0xff3584e4 || got.Color("events") != 0 || len(got.Lists) != 1 {
			t.Errorf("the lists are %+v", got.Lists)
		}
		if got := r.ForEvents(); got == nil || got.ID != "events" {
			t.Errorf("new events go to %+v", got)
		}
		r.s.todos = nil
		r.s.set(nil)
		if got := read(); got != nil || r.s.askedTodos != 2 {
			t.Errorf("%q after %d questions", got, r.s.askedTodos)
		}
		r.s.todos = []calendarapi.Task{todo("bread", onDay(1))}
		r.s.set(errors.New("no such service"))
		if got := read(); got != nil || len(r.failed) == 0 {
			t.Errorf("a failure shows %q and said %v", got, r.failed)
		}
	})
}

func TestAnEventIsNearFromTheLeadUntilShortlyAfterItsStart(t *testing.T) {
	declined := at(1, 10, "declined")
	declined.Answer = ical.Declined
	synctest.Test(t, func(t *testing.T) {
		r := follow(t, nil, days(1, 2, "a day"), declined, at(1, 10, "standup"), at(2, 0, "midnight"))
		defer r.Close()
		r.june(1)
		for now, want := range map[time.Time]string{
			time.Date(2026, 6, 1, 9, 44, 0, 0, time.UTC):  "",
			time.Date(2026, 6, 1, 9, 45, 0, 0, time.UTC):  "standup",
			time.Date(2026, 6, 1, 10, 4, 59, 0, time.UTC): "standup",
			time.Date(2026, 6, 1, 10, 5, 0, 0, time.UTC):  "",
			time.Date(2026, 6, 1, 23, 50, 0, 0, time.UTC): "midnight",
		} {
			if got, near := r.Near(now, 15*time.Minute); got.Summary != want || near != (want != "") {
				t.Errorf("at %v %q is near, want %q", now, got.Summary, want)
			}
		}
	})
}
