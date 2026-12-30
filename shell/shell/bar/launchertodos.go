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
func launcherTodos(ctx ModuleContext, store search.TodoStore, windows search.TodoWindows) *search.TodoDeps {
	return &search.TodoDeps{
		Store: store, Known: ctx.Calendar.Todos, Reader: todoReader(), Words: todoWords{calendarWords(ctx)},
		Windows: windows,
	}
}

// todoWords say how urgent a todo is, too.
type todoWords struct{ wording.Words }

// Priority implements search.TodoWords.
func (todoWords) Priority(priority int64) string { return todofield.LevelOf(priority).Said() }

// calendarWindows has what is in the calendars come to the front in Calendar.
type calendarWindows struct {
	window calendarWindow
	token  tokenMinter
}

// ShowTodo implements search.TodoWindows.
func (w calendarWindows) ShowTodo(ctx context.Context, k calendarapi.Key) error {
	return w.show(ctx, k, w.window.OpenTodo)
}

// ShowEvent implements search.EventWindows.
func (w calendarWindows) ShowEvent(ctx context.Context, k calendarapi.Key) error {
	return w.show(ctx, k, w.window.OpenEvent)
}

// BeginEvent implements search.EventWindows.
func (w calendarWindows) BeginEvent(ctx context.Context, words string) error {
	token, err := w.token(ctx)
	if err != nil {
		return err
	}
	return w.window.NewEvent(ctx, calendarapi.Draft{Words: words}, token)
}

func (w calendarWindows) show(ctx context.Context, k calendarapi.Key, open func(context.Context, calendarapi.Key, string) error) error {
	token, err := w.token(ctx)
	if err != nil {
		return err
	}
	return open(ctx, k, token)
}
