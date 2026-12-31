package client

import (
	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// changedW is the width of the panel of what a session changed, in pixels at
// scale 1.
const changedW = 420

// changed is what the session did to files: the lines that came and went in the
// header, and the differences in a panel beside the conversation.
type changed struct {
	c           *Client
	button      *widget.Button
	plus, minus *widget.Label
	panel       *widget.Box
	list        *widget.Box
	close       *widget.Button
	rows        *widgets.BoxRows[difference, string]
	files       []changedFile
	// read are the messages that files are those of.
	read []agentsapi.Message
	open bool
	// beside is what the panel stands beside, and alone that it takes the place
	// of that instead.
	beside *widget.Box
	alone  bool
}

func newChanged(c *Client) *changed {
	t, cfg := locale.T(), c.cfg
	d := &changed{c: c, plus: c.label(styling.Caption, "", "agents-added", css.Numeric), minus: c.label(styling.Caption, "", "agents-removed", css.Numeric)}
	inner := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	inner.AppendAligned(d.plus, false, widget.AlignCenter)
	inner.AppendAligned(d.minus, false, widget.AlignCenter)
	d.button = widget.NewButton(inner, 0, 0)
	d.button.AddClass("agents-changed", css.Ghost, css.Small)
	d.button.SetFocusOnClick(false)
	d.button.OnClick = func() { d.show(!d.open) }
	d.button.SetVisible(false)

	head := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	head.SetPadding(render.Insets{Left: cfg.Space(tokens.SpaceMD), Right: cfg.Space(tokens.SpaceSM), Top: cfg.Space(tokens.SpaceSM), Bottom: cfg.Space(tokens.SpaceSM)})
	head.AppendAligned(c.label(styling.Body, t.Get("agents-changes")), true, widget.AlignCenter)
	d.close = widget.NewButton(cfg.Icon(symbolic.X), 0, 0)
	d.close.AddClass(css.Ghost, css.Icon, css.Small)
	d.close.SetAccessibleName(t.Get("agents-close"))
	d.close.SetTooltip(t.Get("agents-close"))
	d.close.OnClick = func() { d.show(false) }
	head.AppendAligned(d.close, false, widget.AlignCenter)
	d.list = widget.NewBox(widget.Column, cfg.Space(tokens.SpaceLG), 0)
	d.rows = widgets.NewBoxRows(d.list, func(r difference) string { return r.path }, func(r difference) widget.Widget { return c.difference(r.name, r.edits...) })
	side := cfg.Space(tokens.SpaceMD)
	d.list.SetPadding(render.Insets{Left: side, Right: side, Bottom: side})
	scroll := widget.NewScroll(d.list)
	scroll.VerticalOnly, scroll.FillX, scroll.FillY, scroll.ShowBars, scroll.Overlay = true, true, true, true, true
	d.panel = widget.NewBox(widget.Column, 0, 0)
	d.panel.AddClass("agents-changes")
	d.panel.SetAccessibleName(t.Get("agents-changes"))
	d.panel.SetSizeRequest(cfg.Px(changedW), 0)
	d.panel.Append(head, false)
	d.panel.Append(scroll, true)
	d.panel.SetVisible(false)
	return d
}

// difference is what a file is shown with, by its name in the project.
type difference struct {
	path, name string
	edits      []agentsapi.Detail
}

// become takes what the session changed as it stands in now, nil for none.
func (d *changed) become(now *agentsapi.View) {
	var messages []agentsapi.Message
	if now != nil {
		messages = now.Messages
	}
	same := changeTheSame(messages, d.read)
	d.read = messages
	if same {
		return
	}
	d.files = changes(messages)
	added, removed := 0, 0
	for _, f := range d.files {
		added, removed = added+f.added, removed+f.removed
	}
	plus, minus := widgets.ChangedLines(added, removed)
	d.plus.SetText(plus)
	d.minus.SetText(minus)
	d.button.SetVisible(len(d.files) > 0)
	said := locale.T().Get("agents-changes") + ": " + plus + " " + minus
	d.button.SetAccessibleName(said)
	d.button.SetTooltip(said)
	if len(d.files) == 0 {
		d.show(false)
	} else if d.open {
		d.lay()
	}
}

func (d *changed) show(on bool) {
	if on == d.open {
		return
	}
	d.open = on
	d.place()
	d.button.SetClass("on", on)
	if on {
		d.lay()
	} else {
		d.rows.Become(nil)
	}
}

func (d *changed) place() {
	d.panel.SetVisible(d.open)
	d.beside.SetVisible(!d.open || !d.alone)
}

func (d *changed) lay() {
	c := d.c
	var rows []difference
	if s, ok := c.page.session(); ok {
		for _, f := range d.files {
			rows = append(rows, difference{path: f.path, name: c.projects.Short(s, f.path, c.cfg.Home), edits: f.edits})
		}
	}
	d.rows.Become(rows)
}
