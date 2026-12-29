package client

import (
	"context"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
)

// reversal takes a change back, and makes it again.
type reversal struct {
	back, again func(ctx context.Context) error
}

func (c *Client) undo(r reversal, done func(reversal), failed func() (again func())) {
	c.make(r.back, func() { done(reversal{back: r.again, again: r.back}) }, func(err error) {
		c.failed("agents-undo-failed", err, failed())
	})
}

func (c *Client) make(change func(context.Context) error, then func(), failed func(error)) {
	ask(c, func(ctx context.Context) (agentsapi.None, error) { return agentsapi.None{}, change(ctx) }, func(_ agentsapi.None, err error) {
		if err != nil {
			failed(err)
			return
		}
		then()
	})
}

// change makes a change that can be undone, told as text.
func (c *Client) change(text string, r reversal) {
	c.make(r.again, func() { c.history.Add(text, r) }, func(err error) {
		c.failed("agents-change-failed", err, func() { c.change(text, r) })
	})
}

// deleteOpen deletes the session that is shown, and shows the one beside it.
func (c *Client) deleteOpen() {
	s, ok := c.page.session()
	if !ok {
		return
	}
	service := c.cfg.Service
	if c.side.step(1); c.open() == s.ID {
		c.side.step(-1)
	}
	c.change(locale.T().Get("agents-deleted", i18n.Str("session", titleOf(s))), reversal{
		again: func(ctx context.Context) error {
			_, err := service.DeleteSession(ctx, s.ID)
			return err
		},
		back: func(ctx context.Context) error {
			_, err := service.RestoreSession(ctx, s.ID)
			return err
		},
	})
}

// rename has the title of the session that is shown written in the list.
func (c *Client) rename() {
	c.panes.ShowSidebar()
	c.side.rename(c.open())
}

func (c *Client) retitle(s agentsapi.Session, title string) {
	to := func(title string) func(context.Context) error {
		return func(ctx context.Context) error {
			_, err := c.cfg.Service.ChangeSession(ctx, agentsapi.ChangeSession{Session: s.ID, Title: &title})
			return err
		}
	}
	c.change(locale.T().Get("agents-renamed", i18n.Str("session", title)), reversal{again: to(title), back: to(titleOf(s))})
}

// rename writes the title of a session that is listed in its row.
func (s *sidebar) rename(id agentsapi.SessionID) {
	if _, listed := s.at(id); listed && s.renaming == "" {
		s.renaming = id
		s.list()
	}
}

func (s *sidebar) titleEntry(k rowKey) widget.Widget {
	one, _ := s.c.page.session()
	was := titleOf(one)
	entry := widget.NewEntry(s.c.cfg.Face(styling.Body), 0)
	entry.SetAccessibleName(locale.T().Get("agents-rename"))
	entry.SetText(was)
	entry.SelectAll()
	end := func(keep bool) {
		if s.renaming != k.session {
			return
		}
		s.renaming = ""
		title := strings.TrimSpace(entry.Text())
		s.refresh()
		if keep && title != "" && title != was {
			s.c.retitle(one, title)
		}
	}
	entry.OnActivate = func(string) {
		end(true)
		s.c.focus(s.List)
	}
	entry.OnEscape = func() bool {
		end(false)
		s.c.focus(s.List)
		return true
	}
	s.c.cfg.Host.Invoke(func() {
		if s.renaming != k.session {
			return
		}
		s.c.focus(entry)
		entry.SetOnFocusChanged(func(focused bool) {
			if !focused {
				s.c.cfg.Host.Invoke(func() { end(true) })
			}
		})
	})
	return entry
}
