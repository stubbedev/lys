package client

import (
	"context"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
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

// found is what the words looked for are in.
type found struct {
	events []calendarapi.Occurrence
	todos  []calendarapi.Task
}

func (f found) len() int { return len(f.events) + len(f.todos) }

// finder looks for events and todos by their words. The keyboard stays in what
// is typed; the arrows go through what was found.
type finder struct {
	*widget.Box
	c     *Client
	input *widget.Entry
	list  *widget.ListBox
	none  *widget.Label
	// asked is what was last looked for, and found what there was.
	asked string
	found found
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
	f.list = widget.NewListBox()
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
	f.Append(f.input, false)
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
		f.show(found{})
		return
	}
	service := f.c.cfg.Service
	ask(f.c, func(ctx context.Context) (found, error) {
		events, err := service.Search(ctx, words, foundOfEach)
		if err != nil {
			return found{}, err
		}
		todos, err := service.SearchTodos(ctx, words, foundOfEach)
		return found{events: events, todos: todos}, err
	}, func(got found, err error) {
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

func (f *finder) show(got found) {
	f.found = got
	for f.list.Len() > 0 {
		f.list.RemoveAt(0)
	}
	book := f.c.book
	for _, o := range got.events {
		f.list.Append(f.row(title(o.Summary), f.c.words.When(book.when(o.Start, o.End)), f.c.dot(book.color(o.Color))))
	}
	for _, t := range got.todos {
		list, _ := f.c.calendar(t.List)
		at := list.Look.Name
		if i, ok := book.task(t); ok {
			at = f.c.words.When(i.event.When)
		}
		check := widget.NewCheckButton(t.Done != 0)
		check.SetColor(book.color(list.Look.Color))
		check.SetEnabled(false)
		check.SetAccessibleName(title(t.Todo.Summary))
		f.list.Append(f.row(title(t.Todo.Summary), at, check))
	}
	if got.len() > 0 {
		f.list.Select(0)
	}
	f.none.SetVisible(got.len() == 0 && f.asked != "")
}

func (f *finder) row(name, when string, mark widget.Widget) widget.Widget {
	cfg := f.c.cfg
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	line.AddClass("calendar-found-row")
	line.AppendAligned(mark, false, widget.AlignCenter)
	what := widget.NewLabel(cfg.Face(styling.Body), name, 0)
	what.SetEllipsize(widget.EllipsizeEnd)
	line.AppendAligned(what, true, widget.AlignCenter)
	at := widget.NewLabel(cfg.Face(styling.Caption), when, 0)
	at.AddClass(css.Caption, css.DimLabel, css.Numeric)
	line.AppendAligned(at, false, widget.AlignCenter)
	line.SetAccessibleName(name + ", " + when)
	return line
}

func (f *finder) open(i int) {
	if i < 0 || i >= f.found.len() {
		return
	}
	got := f.found
	f.close()
	if n := len(got.events); i >= n {
		f.c.ShowTodo(got.todos[i-n])
		return
	}
	f.c.details(got.events[i].Key, "calendar-read-event-failed", f.c.showInViews)
}
