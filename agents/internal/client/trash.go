package client

import (
	"context"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/agents/internal/desk"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// trashMessage names the place of the deleted sessions.
const trashMessage = "agents-trash"

// openTrash shows the sessions that can be brought back.
func (c *Client) openTrash() {
	c.Open("")
	c.trash = true
	c.side.mark()
	c.page.refresh()
}

// readDeleted reads the deleted sessions as they are now. Of several readings
// the last counts.
func (c *Client) readDeleted() {
	c.readings++
	reading := c.readings
	ask(c, func(ctx context.Context) ([]agentsapi.DeletedSession, error) {
		return c.cfg.Service.DeletedSessions(ctx, agentsapi.None{})
	}, func(deleted []agentsapi.DeletedSession, err error) {
		switch {
		case err != nil:
			c.cfg.Log.Printf("agents: %v", err)
		case reading == c.readings:
			c.showDeleted(deleted)
			c.refresh()
		}
	})
}

// showDeleted lists the deleted sessions, and leaves their place when there are
// none.
func (c *Client) showDeleted(deleted []agentsapi.DeletedSession) {
	c.projects.Deleted = deleted
	c.trash = c.trash && len(deleted) > 0
}

// trash lists the deleted sessions, each to be brought back.
type trash struct {
	c     *Client
	root  *widget.Box
	list  *widget.Box
	shown []agentsapi.DeletedSession
	first *widget.Button
}

func newTrash(c *Client) *trash {
	cfg := c.cfg
	k := &trash{c: c, root: widget.NewBox(widget.Column, cfg.Space(tokens.SpaceMD), 0), list: widget.NewBox(widget.Column, cfg.Space(tokens.SpaceSM), 0)}
	pad := cfg.Space(tokens.SpaceLG)
	k.root.SetPadding(render.Insets{Left: pad, Right: pad, Top: cfg.Space(tokens.SpaceSM)})
	days := int64(agentsapi.KeptDeleted.Hours() / 24)
	k.root.Append(c.paragraph(styling.Body, locale.T().Get("agents-trash-detail", i18n.Int("days", days)), css.DimLabel), false)
	scroll := widget.NewScroll(k.list)
	scroll.VerticalOnly, scroll.FillX, scroll.FillY, scroll.ShowBars, scroll.Overlay = true, true, true, true, true
	k.root.Append(scroll, true)
	k.root.SetVisible(false)
	return k
}

// show lists the deleted sessions as they are now, or nothing.
func (k *trash) show(on bool) {
	k.root.SetVisible(on)
	now := k.c.projects.Deleted
	if !on {
		now = nil
	}
	if len(now) == len(k.shown) && (len(now) == 0 || &now[0] == &k.shown[0]) {
		return
	}
	k.shown, k.first = now, nil
	k.list.Clear()
	c, t := k.c, locale.T()
	for _, d := range now {
		text := widget.NewBox(widget.Column, 0, 0)
		title := c.label(styling.Body, desk.Title(d.Session))
		title.SetEllipsize(widget.EllipsizeEnd)
		text.Append(title, false)
		when := shelllocale.Desktop().Recent(d.Deleted.In(c.cfg.Zone), c.cfg.now())
		project := ""
		if in := c.projects.Of(d.Session.Workspace); in != nil {
			project = c.projects.Name(in)
		}
		about := c.label(styling.Caption, t.Get("agents-trash-when", i18n.Str("project", project), i18n.Str("time", when)), css.Caption, css.DimLabel)
		about.SetEllipsize(widget.EllipsizeEnd)
		text.Append(about, false)
		back := c.button(t.Get("agents-bring-back"), func() { c.bringBack(d.Session) }, css.Secondary, css.Small)
		back.SetAccessibleName(t.Get("agents-bring-back") + ": " + desk.Title(d.Session))
		if k.first == nil {
			k.first = back
		}
		line := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceMD), 0)
		line.AddClass("agents-deleted")
		line.AppendAligned(text, true, widget.AlignCenter)
		line.AppendAligned(back, false, widget.AlignCenter)
		k.list.Append(line, false)
	}
}

func (c *Client) deletion(id agentsapi.SessionID) reversal {
	service := c.cfg.Service
	return reversal{
		again: func(ctx context.Context) error {
			_, err := service.DeleteSession(ctx, id)
			return err
		},
		back: func(ctx context.Context) error {
			_, err := service.RestoreSession(ctx, id)
			return err
		},
	}
}

func (c *Client) bringBack(s agentsapi.Session) {
	r := c.deletion(s.ID)
	c.change(locale.T().Get("agents-brought-back", i18n.Str("session", desk.Title(s))), reversal{again: r.back, back: r.again})
}
