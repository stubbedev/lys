package client

import (
	"context"
	"errors"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// broughtMessages are how many things of a kind a project brings, and what one
// is called, in the order they are told in.
var broughtMessages = []struct {
	kind         agentsapi.BroughtKind
	count, title string
}{
	{agentsapi.BroughtHook, "agents-brings-hooks", "agents-brings-hook"},
	{agentsapi.BroughtServer, "agents-brings-servers", "agents-brings-server"},
	{agentsapi.BroughtCommand, "agents-brings-commands", "agents-brings-command"},
	{agentsapi.BroughtSkill, "agents-brings-skills", "agents-brings-skill"},
	{agentsapi.BroughtAgent, "agents-brings-agents", "agents-brings-agent"},
}

// trusting tells over the field that the project brings something the user has
// not trusted as it is.
type trusting struct {
	c    *Client
	root *widget.Box
	text *widget.Label
	// session is the one that it was read for, and turn the one that went on
	// in it, which may change what the project brings.
	session agentsapi.SessionID
	turn    agentsapi.RunID
	of      agentsapi.WorkspaceID
	brings  agentsapi.Brings
}

func newTrusting(c *Client) *trusting {
	k := &trusting{c: c, root: widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceMD), 0), text: c.paragraph(styling.Caption, "", css.Caption)}
	k.root.AddClass("agents-trust")
	k.root.AppendAligned(k.text, true, widget.AlignCenter)
	k.root.AppendAligned(c.button(locale.T().Get("agents-review"), func() { c.review(k.of, k.root) }, css.Secondary, css.Small), false, widget.AlignCenter)
	k.root.SetVisible(false)
	return k
}

// show is for a session as it stands now. What its project brings is read as it
// is opened, and after each turn.
func (k *trusting) show(now *agentsapi.View) {
	was := k.turn
	k.turn = ""
	if now.Turn != nil {
		k.turn = now.Turn.Run
	}
	ended := was != "" && was != k.turn
	if k.session != now.Session.ID || ended {
		k.session = now.Session.ID
		k.read(now.Session.Workspace)
	}
}

func (k *trusting) read(in agentsapi.WorkspaceID) {
	if in != k.of {
		k.of, k.brings = in, agentsapi.Brings{}
		k.lay()
	}
	ask(k.c, func(ctx context.Context) (agentsapi.Brings, error) { return k.c.cfg.Service.Brings(ctx, in) }, func(b agentsapi.Brings, err error) {
		if err != nil {
			k.c.cfg.Log.Printf("agents: %v", err)
			return
		}
		if in == k.of {
			k.brings = b
			k.lay()
		}
	})
}

// untrusted counts in words what of b the user has not trusted, "" for nothing.
func untrusted(b agentsapi.Brings) string {
	count := map[agentsapi.BroughtKind]int64{}
	for _, one := range b.Things {
		if !one.Trusted {
			count[one.Kind]++
		}
	}
	var out []string
	for _, m := range broughtMessages {
		if n := count[m.kind]; n > 0 {
			out = append(out, locale.T().Get(m.count, i18n.Int("count", n)))
		}
	}
	return strings.Join(out, ", ")
}

func (k *trusting) lay() {
	what := untrusted(k.brings)
	message := "agents-brings"
	if k.brings.Trusted {
		message = "agents-brings-changed"
	}
	k.text.SetText(locale.T().Get(message, i18n.Str("what", what)))
	k.root.SetVisible(what != "" && k.c.remembered.Value().Declined[k.of] != k.brings.Digest)
}

// reviewH is the tallest that what a project brings shows, in pixels at scale 1.
const reviewH = 360

// review shows word for word what a project brings, beside a widget, to be
// trusted or not.
func (c *Client) review(in agentsapi.WorkspaceID, at widget.Boundser) {
	ask(c, func(ctx context.Context) (agentsapi.Brings, error) { return c.cfg.Service.Brings(ctx, in) }, func(b agentsapi.Brings, err error) {
		if err != nil {
			c.failed("agents-review-failed", err, func() { c.review(in, at) })
			return
		}
		if of := c.projects.of(in); of != nil {
			c.popover(at, c.reviewCard(of, b, at), nil)
		}
	})
}

func (c *Client) reviewCard(of *project, b agentsapi.Brings, at widget.Boundser) *widget.Box {
	t, name := locale.T(), i18n.Str("project", c.projects.name(of))
	heading := "agents-trust-ask"
	if b.Trusted {
		heading = "agents-trusted"
	}
	card := c.card(t.Get(heading, name))
	if len(b.Things) == 0 {
		card.Append(c.paragraph(styling.Body, t.Get("agents-brings-nothing"), css.DimLabel), false)
	} else {
		card.Append(c.paragraph(styling.Body, t.Get("agents-trust-means")), false)
		card.Append(c.bounded(c.broughtList(of, b.Things), reviewH), false)
	}
	var answers []control
	if untrusted(b) != "" {
		answers = append(answers, c.button(t.Get("agents-trust"), func() { c.trust(of, b.Digest, at) }, css.SuggestedAction))
	}
	switch {
	case b.Trusted:
		answers = append(answers, c.button(t.Get("agents-trust-end"), func() { c.distrust(of, b.Digest) }, css.Secondary))
	case len(b.Things) > 0:
		answers = append(answers, c.button(t.Get("agents-trust-not"), func() { c.decline(of.ID, b.Digest) }, css.Secondary))
	}
	if len(answers) > 0 {
		card.Append(c.buttons(answers...), false)
	}
	return card
}

func (c *Client) broughtList(of *project, things []agentsapi.Brought) *widget.Box {
	t := locale.T()
	list := widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceMD), 0)
	for _, m := range broughtMessages {
		for _, one := range things {
			if one.Kind != m.kind {
				continue
			}
			path := one.Path
			if in, ok := within(of.Root, path); ok {
				path = in
			} else {
				path = xdg.CollapseHome(path, c.cfg.Home)
			}
			name := t.Get(m.title, i18n.Str("name", one.Name))
			item := widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceXS), 0)
			item.Append(c.paragraph(styling.Body, name), false)
			item.Append(c.paragraph(styling.Caption, path, css.Caption, css.DimLabel), false)
			switch {
			case one.Problem != "":
				item.Append(c.paragraph(styling.Body, t.Get("agents-brings-problem", i18n.Str("why", one.Problem)), css.Error), false)
			case one.Text == "":
				item.Append(c.paragraph(styling.Body, t.Get("agents-brings-long")), false)
			default:
				item.Append(c.exactly(one.Text, name), false)
			}
			list.Append(item, false)
		}
	}
	return list
}

func (c *Client) trusts(of agentsapi.WorkspaceID, reviewed string) func(context.Context) error {
	return func(ctx context.Context) error {
		_, err := c.cfg.Service.TrustWorkspace(ctx, agentsapi.TrustWorkspace{Workspace: of, Trusted: true, Reviewed: reviewed})
		return err
	}
}

func (c *Client) distrusts(of agentsapi.WorkspaceID) func(context.Context) error {
	return func(ctx context.Context) error {
		_, err := c.cfg.Service.TrustWorkspace(ctx, agentsapi.TrustWorkspace{Workspace: of})
		return err
	}
}

// afterwards is change, after which the line over the field and the commands
// are read anew.
func (c *Client) afterwards(change func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		err := change(ctx)
		if err == nil {
			c.cfg.Host.Invoke(func() {
				w := c.page.talk.composer
				w.offers.forget()
				if w.trust.of != "" {
					w.trust.read(w.trust.of)
				}
			})
		}
		return err
	}
}

// trust trusts a project as it was shown. One that changed since is shown
// again.
func (c *Client) trust(of *project, reviewed string, at widget.Boundser) {
	c.closeCard()
	r := reversal{again: c.afterwards(c.trusts(of.ID, reviewed)), back: c.afterwards(c.distrusts(of.ID))}
	c.make(r.again, func() {
		c.history.Add(locale.T().Get("agents-trusts", i18n.Str("project", c.projects.name(of))), r)
	}, func(err error) {
		message := "agents-change-failed"
		if errors.Is(err, agentsapi.ErrInvalid) {
			message = "agents-trust-stale"
		}
		c.failed(message, err, func() { c.review(of.ID, at) })
	})
}

func (c *Client) distrust(of *project, reviewed string) {
	c.closeCard()
	c.change(locale.T().Get("agents-trusts-not", i18n.Str("project", c.projects.name(of))), reversal{
		again: c.afterwards(c.distrusts(of.ID)), back: c.afterwards(c.trusts(of.ID, reviewed)),
	})
}

// decline has the line over the field stay away until the project brings
// something else.
func (c *Client) decline(of agentsapi.WorkspaceID, digest string) {
	c.closeCard()
	c.remembered.Change(func(r *Remembered) {
		declined := map[agentsapi.WorkspaceID]string{of: digest}
		for id, d := range r.Declined {
			if id != of && c.projects.of(id) != nil {
				declined[id] = d
			}
		}
		r.Declined = declined
	})
	c.page.talk.composer.trust.lay()
}
