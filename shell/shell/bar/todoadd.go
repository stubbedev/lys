package bar

import (
	"context"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/calendar/todofield"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// todoAdd is the field at the foot of a dropdown: what is written is a todo of
// the day that is on show where the words name no other.
type todoAdd struct {
	*widget.Box
	cfg   todoAddConfig
	field *todofield.Field
	zone  string
}

// todoReader reads the words of a todo in the desktop's language.
func todoReader() quickadd.Reader {
	return quickadd.For(wordsLocale())
}

// wordsLocale is the language that new events and todos are written in.
func wordsLocale() string { return shelllocale.Desktop().Languages()[0].String() }

type todoAddConfig struct {
	ctx   ModuleContext
	font  render.Font
	focus func(widget.Widget)
	day   func() widget.Date
	// added hears of a todo that was added.
	added func(calendarapi.Todo)
}

func newTodoAdd(cfg todoAddConfig) *todoAdd {
	a := &todoAdd{Box: widget.NewBox(widget.Column, 0, 0), cfg: cfg}
	a.AddClass("cal-add")
	a.follow()
	return a
}

// follow has the field read days in the zone that the clock is in.
func (a *todoAdd) follow() {
	ctx, words := a.cfg.ctx, calendarWords(a.cfg.ctx)
	if a.field != nil && a.zone == words.Zone.String() {
		return
	}
	a.zone = words.Zone.String()
	metrics := widgets.Metrics{Font: a.cfg.font, Scale: float64(ctx.Config.Styling.Scale)}
	a.field = todofield.New(todofield.Config{
		Metrics: metrics,
		Words:   words,
		Reader:  todoReader(),
		Lists:   a.lists,
		Color:   func(l calendarapi.Calendar) render.Color { return agenda.ColorOf(l.Look) },
		Menu: func(at widget.Boundser, items []widget.MenuItem) {
			widget.OpenMenu(a, at, metrics.Face(styling.Body), items, widget.MenuOptions{Gap: widget.PopoverGap()})
		},
		Focus: a.cfg.focus,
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

// offer shows the field while there is a list to add to.
func (a *todoAdd) offer() { a.SetVisible(len(a.lists()) > 0) }

// lists are those that a todo can be added to.
func (a *todoAdd) lists() []calendarapi.Calendar {
	if a.cfg.ctx.Calendar == nil {
		return nil
	}
	return a.cfg.ctx.Calendar.Todos().Writable()
}

// add adds what is written, and puts the words back where that fails.
func (a *todoAdd) add() {
	ctx, text, list := a.cfg.ctx, a.field.Text(), a.field.Read().List
	t := a.field.Or(calendarapi.Todo{Due: calendarapi.DayOf(a.cfg.day().Time())})
	if t.Summary == "" {
		return
	}
	at := calendarapi.EndOf(list, ctx.Calendar.Todos().Open)
	a.field.SetText("")
	serviceWrite(ctx, func(life context.Context) error {
		_, err := ctx.CalendarTodos.AddTodo(life, at, t, calendarapi.RemindUsually)
		return err
	}, func(err error) {
		if err == nil {
			a.cfg.added(t)
			return
		}
		toastFailure(ctx.Toast, "calendar", shelllocale.T("dropdown-calendar-add-failed"), err)
		if a.field.Text() == "" {
			a.field.SetText(text)
		}
	})
}
