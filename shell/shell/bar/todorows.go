package bar

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/wording"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const calTodoClass = "cal-todo"

// calendarTodos is what adds todos and checks them off; a calendarapi.Client does.
type calendarTodos interface {
	SetDone(ctx context.Context, keys []calendarapi.Key, done bool) (calendarapi.Token, error)
	AddTodo(ctx context.Context, at calendarapi.Place, t calendarapi.Todo, r calendarapi.Remind) (calendarapi.Changed, error)
}

// calendarWords say when things are as the shell's clock does.
func calendarWords(ctx ModuleContext) wording.Words {
	return wording.Words{
		Names: shellClockNames(), WeekStart: ctx.Config.Clock.CalendarWeekdayStart.Weekday(ctx.Region.WeekStart), TwelveHour: shellClock(ctx.Config).showsPeriod,
		Zone: ctx.Clock.Now().Location(), Now: ctx.Clock.Now,
	}
}

// todoRows are the rows of todos in a dropdown: a circle that checks one off, and
// its name, which shows it in Calendar.
type todoRows struct {
	ctx    ModuleContext
	font   render.Font
	px     float64
	opener eventOpener
	// touched are the todos that were checked or opened again here, which stay
	// until the dropdown closes.
	touched map[calendarapi.Key]calendarapi.Task
}

func newTodoRows(ctx ModuleContext, font render.Font, px float64, leave func()) *todoRows {
	return &todoRows{ctx: ctx, font: font, px: px, opener: eventOpener{ctx: ctx, leave: leave}, touched: map[calendarapi.Key]calendarapi.Task{}}
}

func (r *todoRows) label(role styling.TextRole, text string, classes ...string) *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: r.font, Px: r.px * role.Ratio()}, text, 0)
	l.AddClass(classes...)
	return l
}

// kept are the open todos with those that were touched here.
func (r *todoRows) kept(open []calendarapi.Task) []calendarapi.Task {
	out := slices.Clone(open)
	for i, t := range out {
		if was, touched := r.touched[t.Key]; touched && was.Todo.Planned() == t.Todo.Planned() {
			out[i].Done = was.Done
		}
	}
	for _, was := range r.touched {
		if !slices.ContainsFunc(open, func(t calendarapi.Task) bool { return t.Key == was.Key && t.Todo.Planned() == was.Todo.Planned() }) {
			out = append(out, was)
		}
	}
	return out
}

// unchecked are tasks as if none was checked off.
func unchecked(tasks []calendarapi.Task) []calendarapi.Task {
	out := slices.Clone(tasks)
	for i := range out {
		out[i].Done = 0
	}
	return out
}

// listColor is the color of a list, 0 for one without.
func listColor(css string) render.Color {
	c, ok := styling.ParseHex(css)
	if !ok {
		return 0
	}
	return c
}

// todoTime is when a todo is, in words that have the class tone.
type todoTime struct{ text, tone string }

// row is t, of a list with color.
func (r *todoRows) row(t calendarapi.Task, color string, when todoTime) widget.Widget {
	th := widget.Current()
	row := widget.NewBox(widget.Row, th.Spacing, 0)
	row.AddClass("calendar-todo", calTodoClass)
	row.SetClass("done", t.Done != 0)
	check := widget.NewCheckButton(t.Done != 0)
	check.AddClass("calendar-todo-check")
	check.SetColor(listColor(color))
	check.SetAccessibleName(t.Todo.Summary)
	check.SetEnabled(!t.ReadOnly)
	check.OnChanged = func(on bool) { r.check(t, row, check, on) }
	name := r.label(styling.Body, t.Todo.Summary, "calendar-todo-name")
	name.SetEllipsize(widget.EllipsizeEnd)
	line := widget.NewBox(widget.Row, th.Spacing, 0)
	line.AppendAligned(name, true, widget.AlignCenter)
	if when.text != "" {
		line.AppendAligned(r.label(styling.Caption, when.text, css.Caption, css.Numeric, when.tone), false, widget.AlignCenter)
	}
	row.AppendAligned(check, false, widget.AlignCenter)
	row.Append(dropdownButton(line, func() { r.opener.showTodo(t) }, calEventButtonClass, css.Activatable), true)
	return row
}

// check checks t off, or not any more, and puts it back where that fails.
func (r *todoRows) check(t calendarapi.Task, row *widget.Box, check *widget.CheckButton, on bool) {
	if was, touched := r.touched[t.Key]; touched && (was.Done != 0) == on {
		return
	}
	r.mark(t, row, on)
	serviceWrite(r.ctx, func(ctx context.Context) error {
		_, err := r.ctx.CalendarTodos.SetDone(ctx, []calendarapi.Key{t.Key}, on)
		return err
	}, func(err error) {
		if err != nil {
			toastFailure(r.ctx.Toast, "calendar", shelllocale.T("dropdown-calendar-todo-failed"), err)
			r.mark(t, row, !on)
			check.SetChecked(!on)
		}
	})
}

func (r *todoRows) mark(t calendarapi.Task, row *widget.Box, done bool) {
	t.Done = 0
	if done {
		t.Done = r.ctx.Clock.Now().Unix()
	}
	r.touched[t.Key] = t
	row.SetClass("done", done)
}

// forget lets the todos that were checked off go.
func (r *todoRows) forget() { clear(r.touched) }
