package bar

import (
	"errors"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/ui/widget"
)

var errTodosNoService = errors.New("todos: requires lys-calendar, which needs the session bus")

// todosModule counts the todos that are late or for today.
type todosModule struct {
	ctx    ModuleContext
	btn    *barButton
	chrome moduleChrome
	due    int
}

func newTodos(ctx ModuleContext) (Module, error) {
	if ctx.Calendar == nil {
		return nil, errTodosNoService
	}
	m := &todosModule{ctx: ctx}
	m.btn = newBarButton(ctx, barview.Icon(ctx.Config.Todos.Icon()), "")
	m.render()
	changes, stop := ctx.Calendar.Changes()
	follow(ctx, changes, stop, func(struct{}) { m.render() })
	return m, nil
}

func (m *todosModule) render() {
	plan := agenda.PlanOf(m.ctx.Calendar.Todos().Open, m.ctx.Clock.Now())
	m.due = plan.Due()
	m.btn.SetLabel(jinja.RenderOr(m.ctx.Config.Todos.Format, barview.TodosVars(m.due, len(plan.Late))))
	m.btn.SetDescription(todosSummary(plan))
	m.showChrome()
}

// todosSummary is what plan asks of today, in words.
func todosSummary(plan agenda.Plan) string {
	part := func(name string, count int) string {
		if count == 0 {
			return ""
		}
		return shelllocale.T(name, i18n.Int("count", int64(count)))
	}
	if plan.Due() == 0 {
		return shelllocale.T("todos-none")
	}
	return i18n.Unisolated(i18n.Detail(part("todos-late", len(plan.Late)), part("todos-today", len(plan.Today))))
}

// showChrome hides the module while nothing is to be done today, under
// hide-when-zero.
func (m *todosModule) showChrome() {
	if m.chrome != nil {
		m.chrome.SetVisible(m.due > 0 || !m.ctx.Config.Todos.HideWhenZero)
	}
}

func (m *todosModule) setChrome(c moduleChrome) {
	m.chrome = c
	m.showChrome()
}

func (m *todosModule) Root() widget.Widget { return m.btn }

func (m *todosModule) button() *barButton { return m.btn }
