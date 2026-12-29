package client

import (
	"context"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// allowedW is the width of the list of what is always allowed, in pixels at
// scale 1.
const allowedW = 440

// showAllowed lists what is always allowed in the project that is worked in,
// each to be taken back.
func (c *Client) showAllowed() {
	in := c.current()
	if in == nil {
		return
	}
	c.readAllowed(in.ID, func(all []agentsapi.Allowance) {
		cfg := c.cfg
		card := widget.NewBox(widget.Column, cfg.Space(tokens.SpaceMD), cfg.Space(tokens.SpaceMD))
		card.AddClass("agents-allowed")
		card.SetSizeRequest(cfg.Px(allowedW), 0)
		c.fillAllowed(card, in, all)
		anchor := widget.Boundser(c.page.project)
		if at, ok := c.side.Chosen(); ok && c.panes.SidebarShows() {
			anchor = at
		}
		if _, err := cfg.Host.Popover(app.PopoverConfig{Anchor: anchor, Content: card, Align: app.PopoverStart, Gap: widget.PopoverGap()}); err != nil {
			cfg.Log.Printf("agents: %v", err)
		}
	})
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

func (c *Client) fillAllowed(card *widget.Box, in *project, all []agentsapi.Allowance) {
	t := locale.T()
	card.Clear()
	card.Append(c.paragraph(styling.Body, t.Get("agents-allowed-in", i18n.Str("project", c.projects.name(in))), css.Heading), false)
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
