package client

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// pageW is how wide the page of a todo is beside the others, and roomForPage
	// the width from which it is beside them and not in their place.
	pageW       = 400
	roomForPage = pageW + 380
	// rests is how long what is written on the page rests before it is kept.
	rests = 800 * time.Millisecond
	// arrives is how long the page takes to slide in.
	arrives = 180 * time.Millisecond
)

// todoPage is a todo in full at the right of the others: what it says, its note
// and its parts, each changed in place and kept without being asked for.
type todoPage struct {
	*widget.Box
	v     *todos
	slide *widget.Revealer
	head  *widget.Box
	body  *widget.Box
	// form has what the todo says, nil while the page is closed.
	form  *todoEditor
	task  calendarapi.Task
	parts []calendarapi.Task
	check *widget.CheckButton
	lines *widget.Box
	// rows are the parts in lines.
	rows *widgets.BoxRows[partRow, calendarapi.Key]
	// settle disarms the wait before what was written is kept, nil while there
	// is none.
	settle func()
	// writing is whether the keyboard is on the page.
	writing bool
}

func newTodoPage(v *todos) *todoPage {
	cfg := v.c.cfg
	pad := cfg.Space(tokens.SpaceMD)
	p := &todoPage{Box: widget.NewBox(widget.Column, 0, 0), v: v, head: widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0), body: widget.NewBox(widget.Column, pad, 0)}
	p.head.SetPadding(render.Insets{Top: cfg.Space(tokens.SpaceSM), Left: pad, Right: cfg.Space(tokens.SpaceSM)})
	p.body.SetPadding(render.Insets{Left: cfg.Space(tokens.SpaceSM), Right: pad, Bottom: pad})
	scroll := widget.NewScroll(p.body)
	scroll.VerticalOnly, scroll.FillX, scroll.FillY, scroll.ShowBars, scroll.Overlay = true, true, true, true, true
	p.Append(p.head, false)
	p.Append(scroll, true)
	edge := widget.NewSeparator(widget.Vertical)
	p.slide = widget.NewRevealer(&leaver{widget.NewBox(widget.Row, 0, 0).Append(edge, false).Append(p, true), p.close})
	p.slide.SetTransition(widget.RevealSlideLeft)
	p.slide.SetDuration(arrives)
	p.slide.SetVisible(false)
	return p
}

// shows reports whether the page is open.
func (p *todoPage) shows() bool { return p.form != nil }

// open shows t in the place of what was open.
func (p *todoPage) open(t calendarapi.Task) {
	if p.shows() && p.task.Key == t.Key {
		return
	}
	p.keep()
	was := p.shows()
	p.parts = nil
	p.lay(t)
	p.read()
	if !was {
		p.slide.SetVisible(true)
		p.slide.SetRevealed(true)
		p.v.paged()
	}
}

// enter puts the keyboard on the page.
func (p *todoPage) enter() { p.v.c.focus(p.form.first()) }

// lay builds the page of t.
func (p *todoPage) lay(t calendarapi.Task) {
	if p.shows() {
		p.form.close()
	}
	v, c, cfg, words := p.v, p.v.c, p.v.c.cfg, locale.T()
	p.task = t
	p.form = newTodoEditor(c, newTodoDraft(t), whole, p.close)
	p.form.save = func() {
		p.keep()
		if p.form.blocks != nil {
			c.focus(p.form.blocks)
		}
	}
	p.form.written = p.written
	form := p.form
	p.form.refused = func() {
		if p.form == form {
			p.lay(p.task)
		}
	}
	p.check = c.circle(t)
	p.check.SetTooltip(checkAction.Title(words))
	p.head.Clear()
	p.head.AppendAligned(p.check, false, widget.AlignCenter)
	p.head.Append(widget.NewSpacer(0, 0), true)
	p.head.AppendAligned(v.quiet(symbolic.Ellipsis, words.Get("calendar-more-actions"), func(at *widget.Button) {
		c.menuAt(at, c.todoMenu(p.task))
	}), false, widget.AlignCenter)
	p.head.AppendAligned(v.quiet(symbolic.Close, words.Get("calendar-close"), func(*widget.Button) { p.close() }), false, widget.AlignCenter)
	p.lines = widget.NewBox(widget.Column, 0, 0)
	p.rows = widgets.NewBoxRows(p.lines, func(r partRow) calendarapi.Key { return r.task.Key }, p.part)
	p.lines.SetAccessibleName(words.Get("calendar-todo-parts-title"))
	name := widget.NewLabel(cfg.Face(styling.Body), words.Get("calendar-todo-parts-title"), 0)
	name.AddClass(css.Heading)
	below := widget.NewBox(widget.Column, cfg.Space(tokens.SpaceXS), 0)
	below.SetPadding(render.Insets{Left: cfg.Space(tokens.SpaceSM)})
	below.Append(name, false)
	below.Append(p.lines, false)
	if !t.ReadOnly {
		add := newAdder(v, nil, p.close)
		add.become(p)
		below.Append(add.root, false)
	}
	p.body.Clear()
	p.body.Append(p.form, false)
	p.body.Append(below, false)
	p.show()
}

// show has the page say whether the todo is done and what parts it has.
func (p *todoPage) show() {
	c := p.v.c
	p.check.OnChanged = nil
	p.check.SetChecked(p.task.Done != 0)
	p.check.OnChanged = func(on bool) { c.setDone(p.task, on) }
	rows := make([]partRow, len(p.parts))
	for i, t := range p.parts {
		of, _ := c.calendar(t.List)
		rows[i] = partRow{task: t, color: c.book.color(of.Look.Color)}
	}
	p.rows.Become(rows)
}

// partRow is a part of the todo, in the color of its list.
type partRow struct {
	task  calendarapi.Task
	color render.Color
}

// pageContent is what the page of a todo shows of it.
type pageContent struct {
	task  calendarapi.Task
	there bool
	parts []calendarapi.Task
}

// contentOf reads the page of t, which is in list now or where it was.
func (c *Client) contentOf(ctx context.Context, t calendarapi.Task, list calendarapi.CalendarID) (pageContent, error) {
	now, err := c.cfg.Service.Todos(ctx, []calendarapi.Key{t.Key})
	if err != nil {
		return pageContent{}, err
	}
	if len(now) == 0 && list != t.List {
		// In another list it is another entry.
		if now, err = c.cfg.Service.OpenTodos(ctx, list); err != nil {
			return pageContent{}, err
		}
		now = slices.DeleteFunc(now, func(o calendarapi.Task) bool { return o.UID != t.UID })
	}
	if len(now) == 0 {
		return pageContent{}, nil
	}
	parts, err := c.cfg.Service.PartsOf(ctx, now[0].Key)
	if errors.Is(err, calendarapi.ErrNoSuchEntry) {
		return pageContent{}, nil
	}
	return pageContent{task: now[0], there: true, parts: parts}, err
}

// read has the page show what its todo is now, but in the fields that say what is
// not kept yet. A todo that is gone takes its page with it.
func (p *todoPage) read() {
	if !p.shows() {
		return
	}
	c, of, list := p.v.c, p.task, p.form.list
	still := c.steady()
	ask(c, func(ctx context.Context) (pageContent, error) { return c.contentOf(ctx, of, list) }, func(now pageContent, err error) {
		if !p.shows() || p.task.Key != of.Key {
			return
		}
		c.book.readOr(err)
		switch {
		case err != nil:
		case !now.there:
			p.form.close()
			p.leave()
		default:
			p.parts, p.task = now.parts, now.task
			switch {
			case now.task.ReadOnly != p.form.was.ReadOnly:
				p.lay(now.task)
			case still():
				p.form.become(now.task)
				p.show()
			default:
				p.show()
			}
		}
	})
}

// checked has the page say that t was checked off, or opened again.
func (p *todoPage) checked(t calendarapi.Task) {
	if !p.shows() {
		return
	}
	if t.Key == p.task.Key {
		p.task = t
	}
	for i, o := range p.parts {
		if o.Key == t.Key {
			p.parts[i] = t
		}
	}
	p.show()
}

// part is a line with a part of the todo, whose name opens it.
func (p *todoPage) part(r partRow) widget.Widget {
	c, t := p.v.c, r.task
	check := c.circle(t)
	check.OnChanged = func(on bool) { c.setDone(t, on) }
	open := widget.NewButton(c.todoName(t), 0, 0)
	open.AddClass(css.Ghost, css.Small)
	open.OnClick = func() { p.open(t) }
	line := widget.NewBox(widget.Row, 0, 0)
	line.AddClass("calendar-todo")
	line.SetSizeRequest(0, c.cfg.Px(todoRowH))
	line.SetClass("done", t.Done != 0)
	line.AppendAligned(check, false, widget.AlignCenter)
	line.AppendAligned(open, false, widget.AlignCenter)
	return line
}

// written has what was written be kept once it rests. One that repeats waits
// until the page is left, for the user is asked which times are meant.
func (p *todoPage) written() {
	p.disarm()
	if p.form.was.Todo.Rule == "" && p.form.todo.Rule == "" {
		p.settle = p.v.c.cfg.Host.After(rests, p.keep)
	}
}

func (p *todoPage) disarm() {
	if p.settle != nil {
		p.settle()
		p.settle = nil
	}
}

// keep has the todo be as the page says.
func (p *todoPage) keep() {
	p.disarm()
	if p.shows() && p.form.differs() {
		p.form.keep()
		p.form.kept()
	}
}

// FocusMoved implements widget.FocusObserver: going elsewhere keeps what was
// written.
func (p *todoPage) FocusMoved(_, to widget.Widget) {
	if to == nil {
		return
	}
	was := p.writing
	p.writing = widget.DescendsFrom(to, p)
	if was && !p.writing && p.shows() {
		p.keep()
		p.read()
	}
}

// shut keeps what was written and takes the page away.
func (p *todoPage) shut() {
	if !p.shows() {
		return
	}
	p.keep()
	p.form.close()
	p.leave()
}

// close goes back to the todos.
func (p *todoPage) close() {
	p.shut()
	p.v.focusOn(p.task)
}

func (p *todoPage) leave() {
	p.disarm()
	writing := p.writing
	p.form, p.writing = nil, false
	p.slide.SetRevealed(false)
	p.slide.Finish()
	p.slide.SetVisible(false)
	p.v.paged()
	if writing {
		p.v.focusOn(p.task)
	}
}

// partAt is where a part that is added goes: after those there are.
func (p *todoPage) partAt() calendarapi.Place {
	at := calendarapi.Place{List: p.task.List, Parent: p.task.UID}
	if last := len(p.parts) - 1; last >= 0 {
		at.After = p.parts[last].Key.Entry
	}
	return at
}
