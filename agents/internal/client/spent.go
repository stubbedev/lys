package client

import (
	"context"
	"math/big"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// spent says how full the context of the session is and what it cost, and more
// of both when it is pressed.
type spent struct {
	c      *Client
	button *widget.Button
	ring   *widget.ProgressRing
	now    *agentsapi.View
}

func newSpent(c *Client) *spent {
	u := &spent{c: c, ring: widgets.SmallRing()}
	u.ring.AddClass("agents-context")
	u.button = widget.NewButton(widgets.Center(u.ring), 0, 0)
	u.button.AddClass(css.Ghost, css.Icon, css.Small)
	u.button.OnClick = func() { c.popover(u.button, u.card(), nil) }
	u.button.SetVisible(false)
	return u
}

func (u *spent) show(now *agentsapi.View) {
	u.now = now
	var said []string
	t, s := locale.T(), now.Session
	if s.Context > 0 && s.Window > 0 {
		u.ring.SetValue(float64(s.Context) / float64(s.Window))
		said = append(said, t.Get("agents-context-full", i18n.Int("percent", min(100, (s.Context*100+s.Window/2)/s.Window))))
	}
	switch {
	case s.Cost > 0:
		said = append(said, cost(t, s.Spending))
	case s.Unpriced() > 0:
		said = append(said, t.Get("agents-cost")+": "+cost(t, s.Spending))
	}
	text := strings.Join(said, " · ")
	u.button.SetVisible(text != "")
	u.button.SetAccessibleName(t.Get("agents-spent") + ": " + text)
	u.button.SetTooltip(text)
}

// cost is what was spent as far as that is known.
func cost(t *i18n.Loader, s agentsapi.Spending) string {
	switch unknown := s.Unpriced() > 0; {
	case s.Cost == 0 && unknown:
		return t.Get("agents-cost-unknown")
	case s.Cost == 0:
		return t.Get("agents-cost-flat")
	case unknown:
		return t.Get("agents-cost-over", i18n.Str("cost", dollars(t, s.Cost)))
	default:
		return dollars(t, s.Cost)
	}
}

const cent = agentsapi.Dollar / 100

// dollars is an amount to the cent, and less than one as that.
func dollars(t *i18n.Loader, m agentsapi.Money) string {
	message := "agents-dollars"
	if m < cent {
		m, message = cent, "agents-dollars-under"
	}
	return t.Get(message, i18n.Str("amount", t.FixedDecimal(big.NewRat(int64(m), int64(agentsapi.Dollar)), 2)))
}

func (u *spent) card() widget.Widget {
	c, t, s := u.c, locale.T(), u.now.Session
	card := c.card(t.Get("agents-spent"))
	tell := func(message, value, detail string) {
		one := widget.NewBox(widget.Column, 0, 0)
		line := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceMD), 0)
		line.Append(c.label(styling.Body, t.Get(message)), true)
		line.Append(c.label(styling.Body, value, css.Numeric), false)
		one.Append(line, false)
		if detail != "" {
			one.Append(c.paragraph(styling.Caption, detail, css.Caption, css.DimLabel), false)
		}
		card.Append(one, false)
	}
	tokensOf := func(n int64) string { return t.Get("agents-tokens", i18n.Str("count", t.Integer(n))) }
	if s.Context > 0 {
		value := tokensOf(s.Context)
		if s.Window > 0 {
			value = t.Get("agents-tokens-of", i18n.Str("count", t.Integer(s.Context)), i18n.Str("most", t.Integer(s.Window)))
		}
		tell("agents-context", value, t.Get("agents-context-detail"))
	}
	if s.Usage.Total() > 0 {
		detail := "agents-cost-detail"
		if s.Unpriced() > 0 {
			detail = "agents-cost-unknown-detail"
		}
		tell("agents-cost", cost(t, s.Spending), t.Get(detail))
	}
	tell("agents-read-new", tokensOf(s.Usage.Input+s.Usage.CacheWrite), "")
	tell("agents-read-again", tokensOf(s.Usage.CacheRead), t.Get("agents-read-again-detail"))
	tell("agents-wrote", tokensOf(s.Usage.Output), "")
	if s.Context > 0 && rested(c, nil) {
		var fold func()
		fold = func() {
			c.closeCard()
			c.make(func(ctx context.Context) error {
				_, err := c.cfg.Service.Compact(ctx, agentsapi.Compact{Session: s.ID})
				return err
			}, func() {}, func(err error) { c.failed("agents-fold-failed", err, fold) })
		}
		card.Append(c.buttons(c.button(t.Get("agents-fold"), fold, css.Secondary)), false)
	}
	return card
}
