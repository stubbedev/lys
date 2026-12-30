package client

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// inCopy reports a session that works in a copy of its project.
func inCopy(c *Client, _ widget.Widget) bool {
	s, ok := c.page.session()
	return ok && s.Worktree != nil
}

// worksIn is the folder that the paths of a session are told from, "" for a
// project that is not known.
func (c *Client) worksIn(s agentsapi.Session) string {
	if s.Worktree != nil {
		return s.Worktree.Root
	}
	if in := c.projects.Of(s.Workspace); in != nil {
		return in.Root
	}
	return ""
}

func (c *Client) projectName(s agentsapi.Session) string {
	if in := c.projects.Of(s.Workspace); in != nil {
		return c.projects.Name(in)
	}
	return ""
}

func (c *Client) openCopy() {
	if s, ok := c.page.session(); ok && s.Worktree != nil {
		c.cfg.Host.OpenURI(fileuri.FromPath(s.Worktree.Root))
	}
}

// bringOver changes the files of the project as those of the copy were, to be
// undone.
func (c *Client) bringOver() {
	s, ok := c.page.session()
	if !ok || s.Worktree == nil {
		return
	}
	t, service, project := locale.T(), c.cfg.Service, i18n.Str("project", c.projectName(s))
	var last atomic.Pointer[agentsapi.BroughtOver]
	r := reversal{
		again: func(ctx context.Context) error {
			over, err := service.BringOver(ctx, s.ID)
			if err == nil {
				last.Store(&over)
			}
			return err
		},
		back: func(ctx context.Context) error {
			_, err := service.TakeBack(ctx, last.Load().Undo)
			return err
		},
	}
	c.make(r.again, func() {
		switch over := last.Load(); {
		case len(over.Clashes) > 0:
			if c.open() == s.ID {
				c.clashed(project, over.Clashes)
			}
		case len(over.Files) == 0:
			c.cfg.Host.Offer(t.Get("agents-copy-nothing", project), "", nil)
		default:
			c.history.Add(t.Get("agents-copy-brought", i18n.Int("count", int64(len(over.Files))), project), r)
		}
	}, func(err error) { c.failed(whyNotCopy("agents-copy-bring-failed", err), err, c.bringOver) })
}

// clashed tells which files kept the copy from being brought over.
func (c *Client) clashed(project i18n.Arg, files []string) {
	t := locale.T()
	card := c.card(t.Get("agents-copy-clashes"))
	card.Append(c.paragraph(styling.Body, t.Get("agents-copy-clashes-means", project)), false)
	card.Append(c.listed(files), false)
	c.popover(c.page.copy, card, card)
}

func whyNotCopy(message string, err error) string {
	if errors.Is(err, agentsapi.ErrBusy) {
		return "agents-copy-busy"
	}
	return message
}

// dropCopy deletes the copy of the session that is shown. What is only there is
// shown first.
func (c *Client) dropCopy() {
	s, ok := c.page.session()
	if !ok || s.Worktree == nil {
		return
	}
	ask(c, func(ctx context.Context) (agentsapi.Copy, error) { return c.cfg.Service.LookAtCopy(ctx, s.ID) }, func(held agentsapi.Copy, err error) {
		switch {
		case err != nil:
			c.failed("agents-copy-look-failed", err, c.dropCopy)
		case !held.Holds():
			c.dropsCopy(s, held.Digest)
		case c.open() == s.ID:
			card, cancel := c.dropCard(s, held)
			c.popover(c.page.copy, card, cancel)
		}
	})
}

func (c *Client) dropsCopy(s agentsapi.Session, digest string) {
	c.make(func(ctx context.Context) error {
		_, err := c.cfg.Service.DropCopy(ctx, agentsapi.DropCopy{Session: s.ID, Digest: digest})
		return err
	}, func() {
		c.cfg.Host.Offer(locale.T().Get("agents-copy-dropped", i18n.Str("project", c.projectName(s))), "", nil)
	}, func(err error) {
		message := whyNotCopy("agents-copy-drop-failed", err)
		if errors.Is(err, agentsapi.ErrInvalid) {
			message = "agents-copy-stale"
		}
		c.failed(message, err, c.dropCopy)
	})
}

// dropCard tells what would be lost with a copy.
func (c *Client) dropCard(s agentsapi.Session, held agentsapi.Copy) (card *widget.Box, cancel widget.Widget) {
	t := locale.T()
	card = c.card(t.Get("agents-copy-drop-ask"))
	for _, part := range []struct {
		message string
		lines   []string
	}{
		{"agents-copy-files", held.Files}, {"agents-copy-commits", held.Commits}, {"agents-copy-ignored", held.Ignored},
	} {
		if len(part.lines) == 0 {
			continue
		}
		card.Append(widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceXS), 0).
			Append(c.paragraph(styling.Body, t.Get(part.message, i18n.Int("count", int64(len(part.lines))))), false).
			Append(c.listed(part.lines), false), false)
	}
	card.Append(c.paragraph(styling.Caption, t.Get("agents-copy-drop-means"), css.Caption, css.DimLabel), false)
	answers := []control{c.button(t.Get("agents-copy-drop-do"), func() {
		c.closeCard()
		c.dropsCopy(s, held.Digest)
	}, css.DestructiveAction)}
	if len(held.Files) > 0 && !held.Gone {
		answers = append(answers, c.button(t.Get("agents-copy-bring"), func() {
			c.closeCard()
			c.bringOver()
		}, css.Secondary))
	}
	keep := c.button(t.Get("agents-copy-keep"), func() { c.closeCard() }, css.Secondary)
	card.Append(c.buttons(append(answers, keep)...), false)
	return card, keep
}
