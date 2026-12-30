package client

import (
	"time"

	"github.com/stubbedev/lys/agents/desk"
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
	now  *desk.Seen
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
func (p *pulse) show(now *desk.Seen) {
	p.stop()
	p.now, p.at = now, time.Time{}
	p.root.SetVisible(now != nil && now.Pulse(p.c.cfg.now()) != "")
	p.dots.SetVisible(now != nil && !now.Away)
	p.tick()
}

// tick tells the time, and again as long as it goes by.
func (p *pulse) tick() {
	now := p.c.cfg.now()
	if !p.root.Visible() || !now.After(p.at) {
		return
	}
	p.at = now
	p.text.SetText(p.now.Pulse(now))
	if p.now.Away {
		return
	}
	p.stop = p.c.cfg.Host.After(time.Second, p.tick)
}
