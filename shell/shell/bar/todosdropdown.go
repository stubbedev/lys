package bar

import (
	"context"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// todosView is the todos dropdown: what is late, for today, to come and for any
// time, and a field that adds one for today.
type todosView struct {
	*widget.Box
	ctx                          ModuleContext
	pages                        *widget.Stack
	groups                       *widget.Box
	rows                         *calendarRows
	late, today, coming, anytime *todoGroup
	add                          *todoAdd
	*openFollow
	popoverHook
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
	v.rows = newCalendarRows(ctx, font, px, v.popdown)
	v.stopped = v.rows.forget
	v.late, v.today = v.group("dropdown-calendar-late", css.Error), v.group("cal-today", css.DimLabel)
	v.coming, v.anytime = v.group("dropdown-todos-coming", css.DimLabel), v.group("dropdown-todos-anytime", css.DimLabel)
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
	followAgenda(v.ctx, life, v.refresh)
}

func (v *todosView) refresh() {
	v.add.offer()
	var todos agenda.Todos
	if v.ctx.Calendar != nil {
		todos = v.ctx.Calendar.Todos()
	}
	now, tasks := v.ctx.Clock.Now(), v.rows.kept(todos.Open)
	plan := agenda.PlanOf(tasks, now)
	words, clock := calendarWords(v.ctx), shellClock(v.ctx.Config)
	day := func(tone string) func(calendarapi.Task) todoTime {
		return func(t calendarapi.Task) todoTime { return todoTime{words.Moment(t.Todo.Planned()), tone} }
	}
	var groups []widget.Widget
	for _, g := range []struct {
		*todoGroup
		tasks []calendarapi.Task
		when  func(calendarapi.Task) todoTime
	}{
		{v.late, plan.Late, day(css.Error)},
		{v.today, plan.Today, func(t calendarapi.Task) todoTime { return dayTime(t, now, clock) }},
		{v.coming, plan.Coming, day(css.DimLabel)},
		{v.anytime, plan.Anytime, func(calendarapi.Task) todoTime { return todoTime{} }},
	} {
		g.show(todosShown(g.tasks, todos, g.when))
		if len(g.tasks) > 0 {
			groups = append(groups, g.Box)
		}
	}
	v.groups.SetChildren(groups...)
	page := todosPage
	if len(tasks) == 0 {
		page = noTodosPage
	}
	v.pages.Show(page)
}

// todoGroup is some todos under their name.
type todoGroup struct {
	*widget.Box
	name *widget.Label
	rows *shortRows[todoRowKey, todoShown]
}

func (v *todosView) group(name, tone string) *todoGroup {
	g := &todoGroup{name: v.rows.label(styling.Caption, shelllocale.T(name), css.Caption, css.Heading, tone), rows: v.rows.shortTodos()}
	g.Box = dropdownSection(g.name)
	return g
}

func (g *todoGroup) show(todos []todoShown) {
	g.SetChildren(append([]widget.Widget{g.name}, g.rows.widgets(todos)...)...)
}
