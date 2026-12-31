package client

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	problemsH = 420
	// reasonLines is how much of a server's own words is shown.
	reasonLines = 3
)

var problemMessages = map[calendarapi.ProblemKind]string{
	calendarapi.Refused:  "calendar-problem-refused",
	calendarapi.Unsent:   "calendar-problem-unsent",
	calendarapi.Copied:   "calendar-problem-copied",
	calendarapi.Revived:  "calendar-problem-revived",
	calendarapi.Restored: "calendar-problem-restored",
}

// problemSaid is what became of a change, in plain words.
func problemSaid(p calendarapi.Problem) string {
	message := problemMessages[p.Kind]
	if p.Kind == calendarapi.Refused && p.Entry.Entry == 0 {
		message = "calendar-problem-not-deleted"
	}
	return locale.T().Get(message)
}

// problems are the changes that did not go through, until each is settled.
type problems struct {
	c   *Client
	all []calendarapi.Problem
	// rows and close are of the popover that lists them, nil while it is
	// closed.
	rows   *widget.Box
	listed *widgets.BoxRows[calendarapi.Problem, int64]
	close  func()
}

func (p *problems) show(all []calendarapi.Problem) {
	p.all = all
	p.c.status.refresh()
	switch {
	case p.rows == nil:
	case len(all) == 0:
		p.close()
	default:
		p.listed.Become(all)
	}
}

func (p *problems) of(k calendarapi.Key) (calendarapi.Problem, bool) {
	at := slices.IndexFunc(p.all, func(o calendarapi.Problem) bool { return o.Entry.Entry == k.Entry })
	if at < 0 || k.Entry == 0 {
		return calendarapi.Problem{}, false
	}
	return p.all[at], true
}

// saidOf is what is wrong with an event or a todo, "" for nothing.
func (p *problems) saidOf(k calendarapi.Key) string {
	if o, ok := p.of(k); ok {
		return problemSaid(o)
	}
	return ""
}

// open lists them beside the line that says there are some.
func (p *problems) open() {
	cfg := p.c.cfg
	p.rows = widget.NewBox(widget.Column, cfg.Space(tokens.SpaceMD), 0)
	p.listed = widgets.NewBoxRows(p.rows, func(o calendarapi.Problem) int64 { return o.ID }, p.row)
	p.listed.Become(p.all)
	scroll := widget.NewScroll(p.rows)
	scroll.VerticalOnly, scroll.FillX, scroll.ShowBars, scroll.Overlay = true, true, true, true
	scroll.SetMaxContentHeight(cfg.Px(problemsH))
	card := p.c.card("calendar-problems", scroll)
	card.SetSizeRequest(cfg.Px(popoverW), 0)
	card.SetAccessibleName(locale.T().Get("calendar-problems", i18n.Int("count", int64(len(p.all)))))
	p.close = p.c.popover(app.PopoverConfig{
		Anchor: p.c.status.button, Gravity: app.GravityTop, Content: card, Focus: widget.FirstFocusable(p.rows),
		OnClosed: func() { p.rows, p.listed = nil, nil },
	})
}

func (p *problems) row(o calendarapi.Problem) widget.Widget {
	row := widget.NewBox(widget.Column, p.c.cfg.Space(tokens.Space2XS), 0)
	row.AddClass("calendar-problem")
	row.AppendAligned(p.name(o), false, widget.AlignStart)
	row.Append(p.about(o, func() {}), false)
	row.SetAccessibleName(title(o.Summary))
	return row
}

// name is what the problem is of, which opens it where it is still there.
func (p *problems) name(o calendarapi.Problem) widget.Widget {
	name := widget.NewLabel(p.c.cfg.Face(styling.Body), title(o.Summary), 0)
	name.SetEllipsize(widget.EllipsizeEnd)
	if o.Entry.Entry == 0 {
		name.AddClass(css.Heading)
		return name
	}
	b := widget.NewButton(name, 0, 0)
	b.AddClass(css.Link, "calendar-problem-name")
	b.OnClick = func() {
		p.close()
		if o.Todo {
			p.c.todo(o.Entry, p.c.ShowTodo)
			return
		}
		p.c.details(o.Entry, "calendar-read-event-failed", p.c.showInViews)
	}
	return b
}

// about says what became of a change, and has what can be done about it; done
// is called once one of that was chosen.
func (p *problems) about(o calendarapi.Problem, done func()) *widget.Box {
	cfg := p.c.cfg
	out := widget.NewBox(widget.Column, cfg.Space(tokens.SpaceXS), 0)
	said := widget.NewLabel(cfg.Face(styling.Body), problemSaid(o), 0)
	said.SetWrap(true)
	out.Append(said, false)
	if o.Text != "" {
		why := widget.NewLabel(cfg.Face(styling.Caption), o.Text, 0)
		why.SetWrap(true)
		why.SetMaxLines(reasonLines)
		why.SetEllipsize(widget.EllipsizeEnd)
		why.AddClass(css.Caption, css.DimLabel)
		out.Append(why, false)
	}
	buttons := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	add := func(message string, do func(calendarapi.Problem)) {
		b := widget.NewButton(widget.NewLabel(cfg.Face(styling.Body), locale.T().Get(message), 0), 0, 0)
		b.AddClass(css.Outline, css.Small)
		b.OnClick = func() {
			done()
			do(o)
		}
		buttons.AppendAligned(b, false, widget.AlignCenter)
	}
	if o.CanRetry() {
		add("calendar-try-again", p.retry)
	}
	add(settleMessage(o.Kind), p.settle)
	out.Append(buttons, false)
	return out
}

func settleMessage(k calendarapi.ProblemKind) string {
	switch k {
	case calendarapi.Refused:
		return "calendar-problem-drop"
	case calendarapi.Unsent:
		return "calendar-problem-do-not-send"
	default:
		return "calendar-problem-seen"
	}
}

// without takes a problem off the list until the service says.
func (p *problems) without(o calendarapi.Problem) {
	p.show(slices.DeleteFunc(slices.Clone(p.all), func(k calendarapi.Problem) bool { return k.ID == o.ID }))
	p.c.reread()
}

func (p *problems) retry(o calendarapi.Problem) {
	p.without(o)
	ask(p.c, func(ctx context.Context) (struct{}, error) { return struct{}{}, p.c.cfg.Service.Retry(ctx, o.ID) },
		func(_ struct{}, err error) { p.answered(err, func() { p.retry(o) }) })
}

func (p *problems) settle(o calendarapi.Problem) {
	p.without(o)
	ask(p.c, func(ctx context.Context) (calendarapi.Token, error) { return p.c.cfg.Service.Settle(ctx, o.ID) },
		func(undo calendarapi.Token, err error) {
			if err == nil && undo != "" {
				p.c.history.Add(locale.T().Get("calendar-problem-dropped"), undo)
			}
			p.answered(err, func() { p.settle(o) })
		})
}

func (p *problems) answered(err error, again func()) {
	if err != nil {
		p.c.failed(locale.T().Get("calendar-change-failed"), err, again)
	}
	p.c.readCalendars()
}

// addProblem says what is wrong with what the form is of.
func (e *form) addProblem(k calendarapi.Key) {
	if o, ok := e.c.problems.of(k); ok {
		about := e.c.problems.about(o, e.leave)
		about.AddClass("calendar-problem")
		e.Append(about, false)
	}
}
