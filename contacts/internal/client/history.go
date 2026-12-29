package client

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
)

// step is a change as it is undone: a token of every card it was made in, in
// the order they were changed.
type step struct {
	tokens []contactsapi.Token
	// backs are what does again what was undone of it already.
	backs []contactsapi.Token
}

func stepOf(tokens ...contactsapi.Token) *step { return &step{tokens: tokens} }

// takeBack undoes the step, the last first, and is what does it again. One that
// stopped in between goes on from there.
func (s *step) takeBack(ctx context.Context, service Service) (*step, error) {
	for len(s.tokens) > 0 {
		last := len(s.tokens) - 1
		back, err := service.Undo(ctx, s.tokens[last])
		if err != nil {
			return nil, err
		}
		s.backs, s.tokens = append(s.backs, back), s.tokens[:last]
	}
	return stepOf(s.backs...), nil
}

// undo has the service undo a change of the window.
func (c *Client) undo(s *step, done func(back *step), failed func() (again func())) {
	ask(c, func(ctx context.Context) (*step, error) { return s.takeBack(ctx, c.cfg.Service) },
		func(back *step, err error) {
			switch {
			case errors.Is(err, contactsapi.ErrNoUndo), errors.Is(err, contactsapi.ErrChanged):
				c.cfg.Log.Printf("contacts: %v", err)
				c.cfg.Host.Toast(locale.T().Get("contacts-undo-gone"), nil)
				c.Changed()
			case err != nil:
				c.failed(locale.T().Get("contacts-undo-failed"), err, failed())
			default:
				done(back)
				c.Changed()
			}
		})
}

// reasons are why the service refuses a change.
var reasons = []struct {
	err     error
	message string
}{
	{contactsapi.ErrNoSuchPerson, "contacts-gone-elsewhere"},
	{contactsapi.ErrNoSuchGroup, "contacts-group-gone"},
	{contactsapi.ErrNoSuchBook, "contacts-book-gone"},
	{contactsapi.ErrReadOnly, "contacts-refused-read-only"},
	{contactsapi.ErrNoName, "contacts-refused-no-name"},
	{contactsapi.ErrNoContact, "contacts-refused-no-contact"},
	{contactsapi.ErrNoPicture, "contacts-refused-no-picture"},
}

// reason says why a change was not made.
func reason(err error) string {
	for _, r := range reasons {
		if errors.Is(err, r.err) {
			return locale.T().Get(r.message)
		}
	}
	return locale.T().Get("contacts-change-failed")
}
