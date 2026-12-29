package calendarapi

import "context"

// QuickEvent adds the event that words say, "lunch with Ana friday 12:30 at
// Noma", in the language of a locale, to a calendar, "" for the usual one.
func (c Client) QuickEvent(ctx context.Context, to CalendarID, words, locale string) (Changed, error) {
	return ask[Changed](ctx, c, "add an event", "QuickEvent", to, words, locale)
}

// QuickTodo adds the todo that words say, to the usual list for a Place of
// none.
func (c Client) QuickTodo(ctx context.Context, to Place, words, locale string) (Changed, error) {
	return ask[Changed](ctx, c, "add a todo", "QuickTodo", to, words, locale)
}
