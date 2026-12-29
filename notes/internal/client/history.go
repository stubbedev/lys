package client

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
)

// undo has the service undo a change of the window.
func (c *Client) undo(token notesapi.Token, done func(back notesapi.Token), failed func() (again func())) {
	ask(c, func(ctx context.Context) (notesapi.Token, error) { return c.cfg.Service.Undo(ctx, token) },
		func(back notesapi.Token, err error) {
			switch {
			case errors.Is(err, notesapi.ErrNoUndo):
				c.cfg.Log.Printf("notes: %v", err)
				c.cfg.Host.Toast(locale.T().Get("notes-undo-gone"), nil)
			case err != nil:
				c.failed(locale.T().Get("notes-undo-failed"), err, failed())
			default:
				done(back)
				c.Changed()
			}
		})
}
