package client

import (
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// pulse is the line over the field while the agent works: what it is at, for
// how long and what it wrote.
type pulse struct {
	c    *Client
	root *widget.Box
	dots *widget.Box
	text *widget.Label
	now  *seen
	// at is when the line last told the time, and stop leaves off telling it.
	at   time.Time
	stop func()
}

func newPulse(c *Client) *pulse {
	p := &pulse{c: c, dots: widgets.NewPulse(c.cfg.Metrics), text: c.label(styling.Caption, "", css.Caption, css.DimLabel, css.Numeric), stop: func() {}}
	p.text.SetEllipsize(widget.EllipsizeEnd)
	p.root = widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceSM), 0)
	p.root.AddClass("agents-pulse")
	p.root.AppendAligned(p.dots, false, widget.AlignCenter)
	p.root.AppendAligned(p.text, true, widget.AlignCenter)
	p.root.SetVisible(false)
	return p
}

// show shows what goes on in a session, nothing where nothing
// does or the user is asked. While the service is away it shows that instead.
func (p *pulse) show(now *seen) {
	p.stop()
	p.now, p.at = now, time.Time{}
	p.root.SetVisible(now != nil && now.Turn != nil && (now.away || len(now.Approvals)+len(now.Forms) == 0))
	p.dots.SetVisible(now != nil && !now.away)
	p.tick()
}

// tick tells the time, and again as long as it goes by.
func (p *pulse) tick() {
	now := p.c.cfg.now()
	if !p.root.Visible() || !now.After(p.at) {
		return
	}
	p.at = now
	if p.now.away {
		p.text.SetText(locale.T().Get("agents-lost"))
		return
	}
	p.text.SetText(atWorkFor(&p.now.View, now))
	p.stop = p.c.cfg.Host.After(time.Second, p.tick)
}

// atWorkFor is what the turn of v is at, how long it has taken and how much it
// wrote.
func atWorkFor(v *agentsapi.View, now time.Time) string {
	t := locale.T()
	said := []string{goesOn(v)}
	if took := duration(t, now.Sub(v.Turn.Started)); !v.Turn.Started.IsZero() && took != "" {
		said = append(said, took)
	}
	if wrote := wroteSince(v); wrote > 0 {
		said = append(said, tokensInShort(t, wrote))
	}
	return strings.Join(said, " · ")
}

// tokensInShort is n tokens, in thousands from the first on.
func tokensInShort(t *i18n.Loader, n int64) string {
	if n < 1000 {
		return t.Get("agents-tokens", i18n.Str("count", t.Integer(n)))
	}
	return t.Get("agents-tokens-thousands", i18n.Str("count", t.Decimal(float64(n)/1000, 1)))
}

// wroteSince is how many tokens the model wrote in the turn of v.
func wroteSince(v *agentsapi.View) (n int64) {
	for _, m := range slices.Backward(v.Messages) {
		if m.Kind == agentsapi.KindPrompt {
			break
		}
		if m.Finish != nil {
			n += m.Finish.Usage.Output
		}
	}
	return n
}
