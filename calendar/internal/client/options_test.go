package client

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/reminding"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/widget"
)

func calendarOptions(t *testing.T, yaml string) config.CalendarConfig {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("calendar:\n"+yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Calendar
}

func everyOption(t *testing.T) config.CalendarConfig {
	return calendarOptions(t, `  show-work-hours: true
  work-hours: {from: "08:30", to: "16:00"}
  second-time-zone: Asia/Tokyo
  week-numbers: true
  event-reminder: 10-minutes
  todo-reminder: 1-day
`)
}

func TestTheOptionsShow(t *testing.T) {
	treetest.BundledIcons(t)
	for _, c := range []struct {
		name string
		look look
		kind viewKind
	}{{"options-week-dark-1240", looks[0], weekView}, {"options-month-light-1240", looks[1], monthView}} {
		t.Run(c.name, func(t *testing.T) {
			hs := newHarnessWith(t, busy(aWeek(t)), setup{style: c.look.style, options: func(o *config.CalendarConfig) { *o = everyOption(t) }}).start()
			hs.do(func() { hs.c.views.open(c.kind) })
			win := newFrames(t, hs, windowWidth, windowHeight)
			win.draw(t)
			win.shot(t, c.name)
		})
	}
}

func TestTheOpenWindowFollowsTheOptions(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	win := newFrames(t, hs, windowWidth, windowHeight)
	shown := func() (out []string) {
		for _, kind := range []viewKind{weekView, monthView, yearView} {
			hs.do(func() { hs.c.views.open(kind) })
			win.draw(t)
			out = append(out, string(win.picture(t).Pix))
		}
		return out
	}
	off := shown()
	hs.do(func() { hs.c.SetOptions(everyOption(t)) })
	on := shown()
	for i, view := range []string{"week", "month", "year"} {
		if on[i] == off[i] {
			t.Errorf("the %s is as it was", view)
		}
	}
	hs.do(func() { hs.c.SetOptions(config.DefaultsCalendar()) })
	if again := shown(); !slices.Equal(again, off) {
		t.Error("without the options the views are not as they were")
	}
}

func TestNewEventsRemindAsUsual(t *testing.T) {
	for _, c := range []struct {
		name        string
		is          config.CalendarReminder
		timed, days []calendarapi.Alarm
	}{
		{"none", config.CalendarReminderNone, nil, nil},
		{"an hour before", config.CalendarReminder1Hour, []calendarapi.Alarm{reminding.Before(time.Hour)}, []calendarapi.Alarm{reminding.Morning(0)}},
		{"a day before", config.CalendarReminder1Day, []calendarapi.Alarm{reminding.Before(24 * time.Hour)}, []calendarapi.Alarm{reminding.Morning(1)}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := aWeek(t)
			hs := newHarnessWith(t, f, setup{options: func(o *config.CalendarConfig) { o.EventReminder = c.is }}).start()
			hs.do(hs.c.composeHere)
			e := hs.editing(t)
			expect := func(when string, want []calendarapi.Alarm) {
				t.Helper()
				hs.run(func() {
					if !slices.Equal(e.event.Alarms, want) || (e.reminder.Selected() == 0) != (want == nil) {
						t.Errorf("%s it reminds %+v (%d chosen), want %+v", when, e.event.Alarms, e.reminder.Selected(), want)
					}
				})
			}
			expect("at a time", c.timed)
			hs.run(func() { e.setWhen(widget.EventDays{First: october(22), Last: october(22)}) })
			expect("for a day", c.days)
			hs.run(func() { e.setWhen(hoursOf(22, 9, 10)) })
			expect("at a time again", c.timed)
			hs.run(func() {
				e.title.SetText("Plan")
				e.reminder.SetSelected(0)
				e.reminder.OnSelect(0)
			})
			expect("with none chosen", nil)
			hs.enter(e, e.title)
			if made := hs.edit(t, october(22), "Plan"); len(made.event.Alarms) != 0 {
				t.Errorf("it was added to remind %+v", made.event.Alarms)
			}
		})
	}
}

func TestAnEventThatIsThereKeepsItsReminders(t *testing.T) {
	hs := newHarnessWith(t, aWeek(t), setup{options: func(o *config.CalendarConfig) { o.EventReminder = config.CalendarReminder1Hour }}).start()
	e := hs.edit(t, october(21), "Write the report")
	hs.run(func() {
		e.setWhen(widget.EventDays{First: october(22), Last: october(22)})
		if len(e.event.Alarms) != 0 {
			t.Errorf("made a whole day it reminds %+v", e.event.Alarms)
		}
	})
}

func TestNewTodosRemindAsUsual(t *testing.T) {
	for _, c := range []struct {
		name string
		is   config.CalendarReminder
		want map[string][]calendarapi.Alarm
	}{
		{"none", config.CalendarReminderNone, map[string][]calendarapi.Alarm{"Phone tomorrow 9:00": nil, "Shop tomorrow": nil, "Read": nil}},
		{"half an hour before", config.CalendarReminder30Minutes, map[string][]calendarapi.Alarm{
			"Phone tomorrow 9:00": {reminding.Before(30 * time.Minute)}, "Shop tomorrow": {reminding.Morning(0)}, "Read": nil,
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := aWeek(t)
			hs := newHarnessWith(t, f, setup{options: func(o *config.CalendarConfig) { o.TodoReminder = c.is }}).start()
			v := hs.todoView(todoFilter{scope: todosAll})
			for text, want := range c.want {
				hs.do(func() { v.add.SetText(text) })
				hs.do(func() { v.add.OnActivate(v.add.Text()) })
				called, _, _ := strings.Cut(text, " ")
				at := slices.IndexFunc(f.todos, func(t calendarapi.Task) bool { return t.Todo.Summary == called })
				if at < 0 || !slices.Equal(f.todos[at].Todo.Alarms, want) {
					t.Errorf("%q was added as %+v, want it to remind %+v", text, f.todos[max(0, at)].Todo, want)
				}
			}
		})
	}
}

func TestATodoBeingWrittenRemindsOnceItHasADay(t *testing.T) {
	hs := newHarnessWith(t, aWeek(t), setup{options: func(o *config.CalendarConfig) { o.TodoReminder = config.CalendarReminder1Day }}).start()
	var e *todoEditor
	hs.run(func() {
		e = newTodoEditor(hs.c, newTodoDraft(calendarapi.Task{List: groceries, Todo: calendarapi.Todo{Summary: "Pay"}}), brief, func() {})
	})
	for _, step := range []struct {
		name string
		at   calendarapi.Moment
		want []calendarapi.Alarm
	}{
		{"on a day", onDay(22), []calendarapi.Alarm{reminding.Morning(1)}},
		{"at a time", at(22, 9, 0), []calendarapi.Alarm{reminding.Before(24 * time.Hour)}},
		{"on another day", onDay(23), []calendarapi.Alarm{reminding.Morning(1)}},
		{"without a day", calendarapi.Moment{}, nil},
	} {
		hs.run(func() {
			e.plan(step.at)
			if !slices.Equal(e.todo.Alarms, step.want) {
				t.Errorf("%s it reminds %+v, want %+v", step.name, e.todo.Alarms, step.want)
			}
		})
	}
}
