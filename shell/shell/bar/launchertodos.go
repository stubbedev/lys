package bar

import (
	"context"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/todofield"
	"github.com/stubbedev/lys/calendar/wording"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// launcherTodos are the todos that the launcher lists, read and said as the
// dropdowns do.
func launcherTodos(ctx ModuleContext, store search.TodoStore, token tokenMinter) *search.TodoDeps {
	return &search.TodoDeps{
		Store: store, Known: ctx.Calendar.Todos, Reader: todoReader(), Words: todoWords{calendarWords(ctx)},
		Windows: todoWindows{window: ctx.CalendarWindow, token: token},
	}
}

// todoWords say how urgent a todo is, too.
type todoWords struct{ wording.Words }

// Priority implements search.TodoWords.
func (todoWords) Priority(priority int64) string { return todofield.LevelOf(priority).Said() }

// todoWindows has a todo come to the front in Calendar.
type todoWindows struct {
	window calendarWindow
	token  tokenMinter
}

// ShowTodo implements search.TodoWindows.
func (w todoWindows) ShowTodo(ctx context.Context, k calendarapi.Key) error {
	token, err := w.token(ctx)
	if err != nil {
		return err
	}
	return w.window.OpenTodo(ctx, k, token)
}
