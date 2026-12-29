package client

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
)

// undo has the service undo a change of the window.
func (c *Client) undo(token calendarapi.Token, done func(back calendarapi.Token), failed func() (again func())) {
	ask(c, func(ctx context.Context) (calendarapi.Token, error) { return c.cfg.Service.Undo(ctx, token) },
		func(back calendarapi.Token, err error) {
			switch {
			case errors.Is(err, calendarapi.ErrChanged), errors.Is(err, calendarapi.ErrNoUndo):
				c.cfg.Log.Printf("calendar: %v", err)
				c.cfg.Host.Toast(locale.T().Get("calendar-undo-changed"), nil)
			case err != nil:
				c.failed(locale.T().Get("calendar-undo-failed"), err, failed())
			default:
				done(back)
				c.reread()
			}
		})
}
