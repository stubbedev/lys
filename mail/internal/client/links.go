package client

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
)

// opening is what an address has the window do: write to those of a mailto:
// one, or show the message that a link leads to.
func opening(uri string) (func(*Client), error) {
	if mailto.IsURI(uri) {
		m, err := mailto.Parse(uri)
		return func(c *Client) { c.compose(NewMessage(m)) }, err
	}
	l, err := mailapi.ParseLink(uri)
	return func(c *Client) { c.OpenLink(l) }, err
}

// Opens is why the window cannot open an address, nil for one it can.
func Opens(uri string) error {
	_, err := opening(uri)
	return err
}

// OpenLink shows the message that l leads to, in the folder it is in now. While
// lys-mail knows of no account yet it waits for them.
func (c *Client) OpenLink(l mailapi.Link) {
	off(c, func(ctx context.Context) (mailapi.Envelope, error) {
		id, err := c.cfg.Mail.Linked(ctx, l)
		if err != nil {
			return mailapi.Envelope{}, err
		}
		return c.cfg.Mail.Envelope(ctx, id)
	}, func(env mailapi.Envelope, err error) {
		noAccount := errors.Is(err, mailapi.ErrNoSuchAccount)
		if noAccount && len(c.accounts) == 0 {
			c.awaited = &l
		}
		switch {
		case noAccount, errors.Is(err, mailapi.ErrNoSuchMessage):
			c.cfg.Log.Printf("mail: %v", err)
			c.Gone()
		case err != nil:
			c.fail(locale.T().Get("mail-message-failed"), fmt.Errorf("open %s: %w", l, err))
		default:
			c.Reveal(env)
		}
	})
}

// openAwaited opens the link that waited for the accounts.
func (c *Client) openAwaited() {
	if l := c.awaited; l != nil {
		c.awaited = nil
		c.OpenLink(*l)
	}
}

// copyLink puts the address of the message on the clipboard, which pastes into
// a note as a link with its subject.
func (c *Client) copyLink() {
	r, ok := c.messages.one()
	if !ok {
		return
	}
	t := locale.T()
	off(c, func(ctx context.Context) (mailapi.Envelope, error) { return c.cfg.Mail.Envelope(ctx, r.ID) }, func(env mailapi.Envelope, err error) {
		l, linked := env.Link()
		switch {
		case err != nil:
			c.fail(t.Get("mail-copy-failed"), err)
			return
		case !linked:
			c.cfg.Host.Toast(t.Get("mail-no-link"), nil)
			return
		}
		content, err := widgets.LinkContent(subject(env.Subject), l.String())
		if err != nil {
			c.fail(t.Get("mail-copy-failed"), err)
			return
		}
		if c.cfg.copy(content) {
			c.cfg.Host.Toast(t.Get("mail-link-copied"), nil)
		}
	})
}
