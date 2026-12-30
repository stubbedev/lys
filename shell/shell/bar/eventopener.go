package bar

import (
	"context"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/shell/shell/notifyui"
)

// calendarWindow is the window of Calendar; a calendarapi.App asks it.
type calendarWindow interface {
	OpenEvent(ctx context.Context, k calendarapi.Key, token string) error
	OpenTodo(ctx context.Context, k calendarapi.Key, token string) error
	NewEvent(ctx context.Context, d calendarapi.Draft, token string) error
}

// eventOpener does what events offer in the bar, and says what failed in a
// toast.
type eventOpener struct {
	ctx ModuleContext
	// leave closes what it was asked from as something else opens, nil for
	// what stays.
	leave func()
}

// run copies at once, and opens off the loop with a token of the press.
func (o eventOpener) run(c agenda.Command) {
	switch c.Effect {
	case agenda.CopyTarget:
		if err := o.ctx.CopyText(c.Target); err != nil {
			toastFailure(o.ctx.Toast, "calendar", shelllocale.T("dropdown-calendar-copy-failed"), err)
		}
	case agenda.OpenTarget:
		o.open("dropdown-calendar-open-failed", func(token string) error { return o.ctx.OpenTarget(c.Target, token) })
	}
}

// show shows e in Calendar.
func (o eventOpener) show(e agenda.Event) {
	o.open("dropdown-calendar-window-failed", func(token string) error {
		return boundedWrite(o.ctx, func(ctx context.Context) error { return o.ctx.CalendarWindow.OpenEvent(ctx, e.Key, token) })
	})
}

// showTodo shows t in Calendar.
func (o eventOpener) showTodo(t calendarapi.Task) {
	o.open("dropdown-calendar-window-failed", func(token string) error {
		return boundedWrite(o.ctx, func(ctx context.Context) error { return o.ctx.CalendarWindow.OpenTodo(ctx, t.Key, token) })
	})
}

// open has ask open something else, with failed said where it cannot.
func (o eventOpener) open(failed string, ask func(token string) error) {
	if o.leave != nil {
		o.leave()
	}
	notifyui.WithActivationToken(notifyui.Minter(o.ctx.App), func(token string) {
		mountOffLoop(o.ctx, func() {
			if err := ask(token); err != nil {
				returnToLoop(o.ctx, func() { toastFailure(o.ctx.Toast, "calendar", shelllocale.T(failed), err) })
			}
		})
	})
}
