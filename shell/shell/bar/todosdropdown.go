package bar

import (
	"context"
	"reflect"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// maxTodoRows is how many todos of a group are listed.
const maxTodoRows = 8

// todosView is the todos dropdown: what is late, for today, to come and for any
// time, and a field that adds one for today.
type todosView struct {
	*widget.Box
	ctx    ModuleContext
	pages  *widget.Stack
	groups *widget.Box
	rows   *todoRows
	add    *todoAdd
	shown  *todosShown
	*openFollow
	popoverHook
}

// todosShown is what the rows are of.
type todosShown struct {
	plan  agenda.Plan
	today widget.Date
}

const (
	todosPage   = string(config.ModuleTodos)
	noTodosPage = "no-todos"
)

func todosDropdown(ctx ModuleContext) widget.Widget {
	font, px := dropdownFont(ctx)
	v := &todosView{ctx: ctx}
	v.openFollow = newOpenFollow(ctx, v.follow)
	v.Box = widget.NewBox(widget.Column, 0, 0)
	v.AddClass("dropdown", "calendar-dropdown", "todos-dropdown")
	v.Append(dropdownHeader(font, config.TodosIcon, shelllocale.T("dropdown-todos-title")), false)
	v.rows = newTodoRows(ctx, font, px, v.popdown)
	v.stopped = func() {
		v.rows.forget()
		v.shown = nil
	}
	v.groups = widget.NewBox(widget.Column, 3*widget.Current().Spacing, 0)
	v.pages = pageStack()
	v.pages.Add(todosPage, growingScroll(scrolledCard(v.groups, "")))
	v.pages.Add(noTodosPage, widgets.EmptyState(widget.TextFace{Font: font, Px: px}, config.TodosIcon, shelllocale.T("dropdown-todos-empty-title"), shelllocale.T("dropdown-todos-empty-description")))
	v.add = newTodoAdd(todoAddConfig{
		ctx: ctx, font: font, focus: v.focus, added: func(calendarapi.Todo) {},
		day: func() widget.Date { return widget.DateOf(ctx.Clock.Now()) },
	})
	content := dropdownContent()
	content.Append(v.pages, true)
	content.Append(v.add, false)
	v.Append(content, true)
	v.refresh()
	return v
}

func (v *todosView) follow(life context.Context) {
	v.add.follow()
	v.refresh()
	if v.ctx.App != nil {
		followAgenda(v.ctx, life, v.refresh)
	}
}

// refresh lists the todos, and leaves the rows that are there alone where they are
// the same.
func (v *todosView) refresh() {
	v.add.offer()
	var todos agenda.Todos
	if v.ctx.Calendar != nil {
		todos = v.ctx.Calendar.Todos()
	}
	now, tasks := v.ctx.Clock.Now(), v.rows.kept(todos.Open)
	shown := &todosShown{plan: agenda.PlanOf(unchecked(tasks), now), today: widget.DateOf(now)}
	if reflect.DeepEqual(v.shown, shown) {
		return
	}
	v.shown = shown
	v.groups.Clear()
	plan := agenda.PlanOf(tasks, now)
	words, clock := calendarWords(v.ctx), shellClock(v.ctx.Config)
	day := func(tone string) func(calendarapi.Task) todoTime {
		return func(t calendarapi.Task) todoTime { return todoTime{words.Moment(t.Todo.Planned()), tone} }
	}
	for _, g := range []todoGroup{
		{"dropdown-calendar-late", css.Error, plan.Late, day(css.Error)},
		{"cal-today", css.DimLabel, plan.Today, func(t calendarapi.Task) todoTime { return dayTime(t, now, clock) }},
		{"dropdown-todos-coming", css.DimLabel, plan.Coming, day(css.DimLabel)},
		{"dropdown-todos-anytime", css.DimLabel, plan.Anytime, func(calendarapi.Task) todoTime { return todoTime{} }},
	} {
		if len(g.tasks) > 0 {
			v.groups.Append(v.group(g, todos), false)
		}
	}
	page := todosPage
	if len(tasks) == 0 {
		page = noTodosPage
	}
	v.pages.Show(page)
}

// todoGroup is some todos under their name, and how they say when they are.
type todoGroup struct {
	name, tone string
	tasks      []calendarapi.Task
	when       func(calendarapi.Task) todoTime
}

// group lists g. The button at its end shows the first of those that are not
// listed in Calendar.
func (v *todosView) group(g todoGroup, todos agenda.Todos) widget.Widget {
	listed := min(len(g.tasks), maxTodoRows)
	parts := []widget.Widget{v.rows.label(styling.Caption, shelllocale.T(g.name), css.Caption, css.Heading, g.tone)}
	for _, t := range g.tasks[:listed] {
		parts = append(parts, v.rows.row(t, todos.Color(t.List), g.when(t)))
	}
	if more := g.tasks[listed:]; len(more) > 0 {
		label := v.rows.label(styling.Caption, shelllocale.T("dropdown-todos-more", i18n.Int("count", int64(len(more)))), css.DimLabel)
		label.SetAlignment(render.AlignCenter)
		parts = append(parts, dropdownButton(label, func() { v.rows.opener.showTodo(more[0]) }, "todos-more", css.Ghost, css.Small))
	}
	return dropdownGroup(parts...)
}
