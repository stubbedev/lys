package client

import (
	"context"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// goalH is the tallest that the field of a goal grows, in pixels at scale 1.
const goalH = 160

// goalLine tells over the field what the session is to reach and how that
// stands.
type goalLine struct {
	c      *Client
	root   *widget.Box
	sign   *widget.Box
	text   *widget.Label
	stands *widget.Label
	now    *agentsapi.Goal
}

func newGoalLine(c *Client) *goalLine {
	cfg := c.cfg
	g := &goalLine{c: c, sign: widget.NewBox(widget.Row, 0, 0), text: c.label(styling.Body, ""), stands: c.paragraph(styling.Caption, "", css.Caption, css.DimLabel)}
	g.text.SetEllipsize(widget.EllipsizeEnd)
	says := widget.NewBox(widget.Column, 0, 0)
	says.Append(g.text, false)
	says.Append(g.stands, false)
	g.root = widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	g.root.AddClass("agents-goal")
	g.root.AppendAligned(g.sign, false, widget.AlignCenter)
	g.root.AppendAligned(says, true, widget.AlignCenter)
	g.root.AppendAligned(c.iconButton(goalAction), false, widget.AlignCenter)
	g.root.AppendAligned(c.iconButton(clearGoalAction), false, widget.AlignCenter)
	g.root.SetVisible(false)
	return g
}

func goalIcon(state agentsapi.GoalState) string {
	switch state {
	case agentsapi.GoalOpen:
		return symbolic.Target
	case agentsapi.GoalMet:
		return symbolic.Check
	case agentsapi.GoalAsks, agentsapi.GoalCancelled, agentsapi.GoalFailed, agentsapi.GoalSpent, agentsapi.GoalUnjudged:
	}
	return symbolic.CirclePause
}

func (g *goalLine) show(now *agentsapi.Goal) {
	if g.now == now {
		return
	}
	g.now = now
	g.root.SetVisible(now != nil)
	if now == nil {
		return
	}
	icon, state := g.c.cfg.Icon(goalIcon(now.State)), locale.T().Get(desk.GoalMessages[now.State])
	icon.SetTooltip(state)
	icon.SetAccessibleName(state)
	g.sign.Clear()
	g.sign.Append(icon, false)
	g.text.SetText(desk.GoalLine(*now))
	g.text.SetTooltip(now.Text)
	g.stands.SetText(desk.GoalStands(*now))
}

// goalField is where a goal is written. Enter sets it.
type goalField struct {
	*widget.TextArea
	set func()
}

// HitTest implements widget.Widget.
func (f *goalField) HitTest(at widget.Point) widget.Widget { return f.HitLeaf(f, at) }

// InterceptKey implements widget.KeyInterceptor.
func (f *goalField) InterceptKey(_ widget.Widget, a widget.KeyAction, mods widget.Mods) bool {
	if a != widget.KeyEnter || mods&widget.ModShift != 0 {
		return false
	}
	f.set()
	return true
}

// askGoal asks what the session is to reach.
func (c *Client) askGoal() {
	var at widget.Boundser = c.page.more
	if line := c.page.talk.composer.goal.root; line.Visible() && c.page.talk.asks.shown == nil {
		at = line
	}
	card, field := c.goalCard()
	c.popover(at, card, field)
}

func (c *Client) goalCard() (*widget.Box, *goalField) {
	t, id := locale.T(), c.open()
	card := c.card(t.Get("agents-goal-ask"))
	card.Append(c.paragraph(styling.Body, desk.GoalMeans(), css.DimLabel), false)
	field := &goalField{TextArea: widget.NewTextArea(c.cfg.Face(styling.Body), 0)}
	field.SetAccessibleName(t.Get("agents-goal-ask"))
	if goal := c.page.talk.composer.goal.now; goal != nil {
		field.SetText(goal.Text)
	}
	field.set = func() {
		if text := strings.TrimSpace(field.Text()); text != "" {
			c.closeCard()
			c.setGoal(id, text)
		}
	}
	card.Append(c.bounded(field, goalH), false)
	set, _ := c.answerButton(symbolic.Target, t.Get("agents-goal-set"), field.set, css.SuggestedAction)
	enable := func() { set.SetEnabled(strings.TrimSpace(field.Text()) != "") }
	field.OnChanged = enable
	enable()
	card.Append(c.buttons(set), false)
	return card, field
}

func (c *Client) setGoal(id agentsapi.SessionID, text string) {
	c.make(func(ctx context.Context) error {
		_, err := c.cfg.Service.SetGoal(ctx, agentsapi.SetGoal{Session: id, Text: text})
		return err
	}, func() {}, func(err error) { c.failed("agents-goal-not-set", err, func() { c.setGoal(id, text) }) })
}

func (c *Client) clearGoal() {
	id := c.open()
	c.make(func(ctx context.Context) error {
		_, err := c.cfg.Service.ClearGoal(ctx, id)
		return err
	}, func() {}, func(err error) { c.failed("agents-goal-not-cleared", err, c.clearGoal) })
}
