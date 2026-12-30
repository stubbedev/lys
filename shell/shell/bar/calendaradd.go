package bar

import (
	"context"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/calendar/todofield"
	"github.com/stubbedev/lys/calendar/wording"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// calendarAdd is the field at the foot of the calendar dropdown: what is written
// is a todo of the day that is picked where the words name no other.
type calendarAdd struct {
	*widget.Box
	v     *calendarView
	field *todofield.Field
	zone  string
}

func newCalendarAdd(v *calendarView) *calendarAdd {
	a := &calendarAdd{Box: widget.NewBox(widget.Column, 0, 0), v: v}
	a.AddClass("cal-add")
	a.follow()
	return a
}

// follow has the field read days in the zone that the clock is in.
func (a *calendarAdd) follow() {
	ctx := a.v.ctx
	now := ctx.Clock.Now()
	if a.field != nil && a.zone == now.Location().String() {
		return
	}
	a.zone = now.Location().String()
	metrics := widgets.Metrics{Font: a.v.font, Scale: float64(ctx.Config.Styling.Scale)}
	a.field = todofield.New(todofield.Config{
		Metrics: metrics,
		Words: wording.Words{
			Names: shellClockNames(), WeekStart: a.v.names.weekStart, TwelveHour: shellClock(ctx.Config).showsPeriod, Zone: now.Location(), Now: ctx.Clock.Now,
		},
		Reader: quickadd.For(shelllocale.Desktop().Languages()[0].String()),
		Lists:  a.lists,
		Color:  func(l calendarapi.Calendar) render.Color { return listColor(l.Look.Color) },
		Menu: func(at widget.Boundser, items []widget.MenuItem) {
			widget.OpenMenu(a, at, metrics.Face(styling.Body), items, widget.MenuOptions{Gap: widget.PopoverGap()})
		},
		Focus: a.v.focus,
	}, shelllocale.T("dropdown-calendar-add"), a.add, nil)
	gap := metrics.Space(tokens.SpaceSM)
	plus := metrics.Icon(symbolic.Plus)
	plus.AddClass(css.DimLabel)
	line := widget.NewBox(widget.Row, gap, 0)
	line.AppendAligned(plus, false, widget.AlignCenter)
	line.AppendAligned(a.field.Entry, true, widget.AlignCenter)
	below := widget.NewBox(widget.Column, 0, 0)
	below.SetPadding(render.Insets{Left: int(metrics.IconPx()) + gap})
	below.Append(a.field.Labels, false)
	a.Clear()
	a.Append(line, false)
	a.Append(below, false)
}

// lists are those that a todo can be added to.
func (a *calendarAdd) lists() []calendarapi.Calendar {
	if a.v.ctx.Calendar == nil {
		return nil
	}
	var out []calendarapi.Calendar
	for _, l := range a.v.ctx.Calendar.Todos().Lists {
		if !l.ReadOnly {
			out = append(out, l)
		}
	}
	return out
}

// add adds what is written and shows its day, and puts the words back where that
// fails.
func (a *calendarAdd) add() {
	v, text, list := a.v, a.field.Text(), a.field.Read().List
	day := v.picked()
	if day.Before(v.today) {
		day = v.today
	}
	t := a.field.Or(calendarapi.Todo{Due: calendarapi.DayOf(day.Time())})
	if t.Summary == "" {
		return
	}
	at := calendarapi.EndOf(list, v.ctx.Calendar.Todos().Open)
	a.field.SetText("")
	serviceWrite(v.ctx, func(ctx context.Context) error {
		_, err := v.ctx.CalendarTodos.AddTodo(ctx, at, t)
		return err
	}, func(err error) {
		switch {
		case err != nil:
			toastFailure(v.ctx.Toast, "calendar", shelllocale.T("dropdown-calendar-add-failed"), err)
			if a.field.Text() == "" {
				a.field.SetText(text)
			}
		case t.Due.IsZero():
			v.ctx.Toast(shelllocale.T("dropdown-calendar-added"), symbolic.Check)
		default:
			if on := widget.DateOf(t.Due.In(v.ctx.Clock.Now().Location())); on != v.picked() {
				v.cal.Select(on)
			}
		}
	})
}
