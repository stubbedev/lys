package client

import (
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// foundOfEach is how many events and how many todos are listed at most.
	foundOfEach = 20
	finderW     = 420
	finderH     = 420
)

// finder looks for events and todos by their words. The keyboard stays in what
// is typed; the arrows go through what was found.
type finder struct {
	*widget.Box
	c     *Client
	input *widget.Entry
	list  *widget.ListBox
	rows  *widget.KeyedRows[foundRow, foundKey]
	none  *widget.Label
	// instead tells what was looked for where that is not what was typed.
	instead *widgets.Instead
	// asked is what was last looked for, and found what there was.
	asked string
	found calendarapi.Found
	close func()
}

func (c *Client) find() {
	cfg, t := c.cfg, locale.T()
	f := &finder{c: c, Box: widget.NewBox(widget.Column, cfg.Space(tokens.SpaceXS), cfg.Space(tokens.SpaceSM))}
	f.AddClass("calendar-finder")
	f.SetSizeRequest(cfg.Px(finderW), 0)
	f.input = widget.NewEntry(cfg.Face(styling.Body), 0)
	f.input.SetPlaceholder(t.Get("calendar-find-what"))
	f.input.SetAccessibleName(t.Get("calendar-find"))
	f.input.OnChanged = f.look
	f.rows, f.list = widget.NewKeyedListBox(widget.KeyedBy(func(r foundRow) foundKey { return r.foundKey }), f.row)
	f.list.RemoveClass(css.BoxedList)
	f.list.AddClass("calendar-found")
	f.list.SetAccessibleName(t.Get("calendar-find-found"))
	f.list.OnActivate = f.open
	scroll := widget.NewScroll(f.list)
	scroll.VerticalOnly, scroll.FillX, scroll.ShowBars, scroll.Overlay = true, true, true, true
	scroll.SetMaxContentHeight(cfg.Px(finderH))
	f.none = widget.NewLabel(cfg.Face(styling.Body), t.Get("calendar-find-none"), 0)
	f.none.AddClass(css.DimLabel, "calendar-find-none")
	f.none.SetVisible(false)
	f.instead = widgets.NewInstead(cfg.Metrics)
	f.Append(f.input, false)
	f.Append(f.instead, false)
	f.Append(scroll, false)
	f.Append(f.none, false)
	f.close = c.popover(app.PopoverConfig{Anchor: c.bar.search, Content: f, Focus: f.input, Align: app.PopoverEnd, OnClosed: func() { f.asked = "" }})
}

// InterceptKey implements widget.KeyInterceptor.
func (f *finder) InterceptKey(_ widget.Widget, a widget.KeyAction, mods widget.Mods) bool {
	if mods != 0 || f.list.Len() == 0 {
		return false
	}
	switch a {
	case widget.KeyUp:
		f.list.Select(max(0, f.list.Selected()-1))
	case widget.KeyDown:
		f.list.Select(min(f.list.Len()-1, f.list.Selected()+1))
	case widget.KeyEnter:
		f.open(f.list.Selected())
	default:
		return false
	}
	return true
}

func (f *finder) look(text string) {
	words := strings.TrimSpace(text)
	if words == f.asked {
		return
	}
	f.asked = words
	if words == "" {
		f.show(calendarapi.Found{})
		return
	}
	service := f.c.cfg.Service
	ask(f.c, func(ctx context.Context) (calendarapi.Found, error) {
		return service.Find(ctx, words, foundOfEach)
	}, func(got calendarapi.Found, err error) {
		if words != f.asked {
			return
		}
		if err != nil {
			f.asked = ""
			f.c.failed(locale.T().Get("calendar-find-failed"), err, func() { f.look(words) })
			return
		}
		f.show(got)
	})
}

// foundKey is what a row leads to.
type foundKey struct {
	key  calendarapi.Key
	todo bool
}

// foundRow is what a row says of an event or a todo.
type foundRow struct {
	foundKey
	name, when string
	color      render.Color
	done       bool
}

func (f *finder) show(got calendarapi.Found) {
	f.found = got
	f.instead.Tell(got.Instead)
	book := f.c.book
	rows := make([]foundRow, 0, len(got.Events)+len(got.Todos))
	for _, o := range got.Events {
		rows = append(rows, foundRow{
			key: o.Key, name: title(o.Summary), when: f.c.words.When(book.when(o.Start, o.End)), color: book.color(o.Color),
		})
	}
	for _, t := range got.Todos {
		list, _ := f.c.calendar(t.List)
		at := list.Look.Name
		if i, ok := book.task(t); ok {
			at = f.c.words.When(i.event.When)
		}
		rows = append(rows, foundRow{
			key: t.Key, todo: true, name: title(t.Todo.Summary), when: at, color: book.color(list.Look.Color), done: t.Done != 0,
		})
	}
	if !slices.Equal(rows, f.rows.All()) {
		f.rows.Become(rows)
		f.list.Select(0)
	}
	f.none.SetVisible(len(rows) == 0 && f.asked != "")
}

func (f *finder) row(r foundRow) *widget.ListBoxRow {
	cfg := f.c.cfg
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	line.AddClass("calendar-found-row")
	line.AppendAligned(f.mark(r), false, widget.AlignCenter)
	what := widget.NewLabel(cfg.Face(styling.Body), r.name, 0)
	what.SetEllipsize(widget.EllipsizeEnd)
	line.AppendAligned(what, true, widget.AlignCenter)
	at := widget.NewLabel(cfg.Face(styling.Caption), r.when, 0)
	at.AddClass(css.Caption, css.DimLabel, css.Numeric)
	line.AppendAligned(at, false, widget.AlignCenter)
	line.SetAccessibleName(r.name + ", " + r.when)
	return widget.NewListBoxRow(line)
}

// mark is the colour of an event, and of a todo whether it is done too.
func (f *finder) mark(r foundRow) widget.Widget {
	if !r.todo {
		return f.c.dot(r.color)
	}
	check := widget.NewCheckButton(r.done)
	check.SetColor(r.color)
	check.SetEnabled(false)
	check.SetAccessibleName(r.name)
	return check
}

func (f *finder) open(i int) {
	if i < 0 || i >= f.list.Len() {
		return
	}
	got := f.found
	f.close()
	if n := len(got.Events); i >= n {
		f.c.ShowTodo(got.Todos[i-n])
		return
	}
	f.c.details(got.Events[i].Key, "calendar-read-event-failed", f.c.showInViews)
}
