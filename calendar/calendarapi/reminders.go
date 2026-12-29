package calendarapi

import (
	"context"
	"time"
)

// Reminder is one that came due and that nobody put away yet.
type Reminder struct {
	ID  int64
	Key Key
	// Todo is one of a todo.
	Todo       bool
	Summary    string
	Location   string
	Start, End Moment
	Call       Call
	// Due is when it came due.
	Due int64
}

func (r Reminder) When() time.Time { return time.Unix(r.Due, 0) }

// Due are the reminders that came due and nobody put away, the oldest first.
func (c Client) Due(ctx context.Context) ([]Reminder, error) {
	return ask[[]Reminder](ctx, c, "list the reminders", "Due")
}

// Snooze has reminders come again at a time.
func (c Client) Snooze(ctx context.Context, ids []int64, until time.Time) error {
	return c.tell(ctx, "snooze reminders", "Snooze", ids, until.Unix())
}

// Dismiss puts reminders away.
func (c Client) Dismiss(ctx context.Context, ids []int64) error {
	return c.tell(ctx, "put reminders away", "Dismiss", ids)
}
