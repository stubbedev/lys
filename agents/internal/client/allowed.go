package client

import (
	"context"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// showAllowed lists what is always allowed in the project that is worked in,
// each to be taken back.
func (c *Client) showAllowed() {
	in := c.current()
	if in == nil {
		return
	}
	c.readAllowed(in.ID, func(all []agentsapi.Allowance) {
		c.popover(c.besideProject(), c.allowedCard(in, all), nil)
	})
}

// besideProject is where what is about the project opens: at the row that is
// chosen, or at the name of the project.
func (c *Client) besideProject() widget.Boundser {
	if at, ok := c.side.Chosen(); ok && c.panes.SidebarShows() {
		return at
	}
	return c.page.project
}

func (c *Client) readAllowed(in agentsapi.WorkspaceID, then func([]agentsapi.Allowance)) {
	ask(c, func(ctx context.Context) ([]agentsapi.Allowance, error) {
		return c.cfg.Service.Allowances(ctx, in)
	}, func(all []agentsapi.Allowance, err error) {
		if err != nil {
			c.failed("agents-allowed-failed", err, func() { c.readAllowed(in, then) })
			return
		}
		then(all)
	})
}

func (c *Client) allowedCard(in *project, all []agentsapi.Allowance) *widget.Box {
	card := c.card(locale.T().Get("agents-allowed-in", i18n.Str("project", c.projects.name(in))))
	list := widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceMD), 0)
	c.fillAllowed(list, in, all)
	card.Append(list, false)
	return card
}

func (c *Client) fillAllowed(card *widget.Box, in *project, all []agentsapi.Allowance) {
	t := locale.T()
	card.Clear()
	if len(all) == 0 {
		card.Append(c.paragraph(styling.Body, t.Get("agents-allowed-none"), css.DimLabel), false)
		return
	}
	for _, one := range all {
		line := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceMD), 0)
		line.AppendAligned(c.paragraph(styling.Body, one.Says), true, widget.AlignCenter)
		var withdraw func()
		withdraw = func() {
			c.make(func(ctx context.Context) error {
				_, err := c.cfg.Service.WithdrawAllowance(ctx, agentsapi.WithdrawAllowance{Workspace: in.ID, Allowance: one.ID})
				return err
			}, func() {
				c.readAllowed(in.ID, func(left []agentsapi.Allowance) { c.fillAllowed(card, in, left) })
			}, func(err error) { c.failed("agents-change-failed", err, withdraw) })
		}
		b := c.button(t.Get("agents-ask-again"), withdraw, css.Secondary, css.Small)
		b.SetAccessibleName(t.Get("agents-ask-again") + ": " + one.Says)
		line.AppendAligned(b, false, widget.AlignCenter)
		card.Append(line, false)
	}
}
