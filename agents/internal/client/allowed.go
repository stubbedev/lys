package client

import (
	"context"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/agents/internal/desk"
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
		card := c.newAllowedCard(in)
		card.fill(all)
		c.popover(c.besideProject(), card.root, nil)
		c.allowed = card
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

// allowedCard lists what is always allowed in a project.
type allowedCard struct {
	c    *Client
	in   agentsapi.WorkspaceID
	root *widget.Box
	list *widget.Box
}

func (c *Client) newAllowedCard(in *desk.Project) *allowedCard {
	a := &allowedCard{
		c: c, in: in.ID, root: c.card(locale.T().Get("agents-allowed-in", i18n.Str("project", c.projects.Name(in)))),
		list: widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceMD), 0),
	}
	a.root.Append(a.list, false)
	return a
}

func (a *allowedCard) fill(all []agentsapi.Allowance) {
	t, c := locale.T(), a.c
	a.list.Clear()
	if len(all) == 0 {
		a.list.Append(c.paragraph(styling.Body, t.Get("agents-allowed-none"), css.DimLabel), false)
		return
	}
	for _, one := range all {
		line := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceMD), 0)
		line.AppendAligned(c.paragraph(styling.Body, one.Says), true, widget.AlignCenter)
		b := c.button(t.Get("agents-ask-again"), func() { a.withdraw(one) }, css.Secondary, css.Small)
		b.SetAccessibleName(t.Get("agents-ask-again") + ": " + one.Says)
		line.AppendAligned(b, false, widget.AlignCenter)
		a.list.Append(line, false)
	}
}

func (a *allowedCard) withdraw(one agentsapi.Allowance) {
	a.c.make(func(ctx context.Context) error {
		_, err := a.c.cfg.Service.WithdrawAllowance(ctx, agentsapi.WithdrawAllowance{Workspace: a.in, Allowance: one.ID})
		return err
	}, func() {}, func(err error) { a.c.failed("agents-change-failed", err, func() { a.withdraw(one) }) })
}
