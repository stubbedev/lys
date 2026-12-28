package calendarapi

import (
	"context"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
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

// FollowReminders calls due with those that come due, and with those there are
// already at the start and once lys-calendar was started again, which starts
// it, until ctx ends or the bus is gone. failed is told of a call that did not
// go through.
func (c Client) FollowReminders(ctx context.Context, due func(RemindersEvent), failed func(error)) error {
	ticks, stop, err := dbusx.Ticks(ctx, c.conn, dbusx.FromOwner(ServiceAddress.Name), "the reminders", func(tick func()) []dbusx.Route {
		return []dbusx.Route{
			dbusx.On(RemindersDue, ServiceAddress.Path, func(e RemindersEvent, _ dbus.Sequence) error { due(e); return nil }),
			restarted(tick),
		}
	})
	if err != nil {
		return err
	}
	for more := true; more; _, more = <-ticks {
		switch waiting, err := c.Due(ctx); {
		case ctx.Err() != nil:
		case err != nil:
			failed(err)
		case len(waiting) > 0:
			due(RemindersEvent{Reminders: waiting, Late: true})
		}
	}
	if err := stop(); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}
