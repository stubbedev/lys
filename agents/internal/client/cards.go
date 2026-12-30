package client

import (
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// cardW is the width of what opens over the window, in pixels at scale 1.
const cardW = 440

// card is what opens over the window, under a heading.
func (c *Client) card(heading string) *widget.Box {
	box := widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceMD), c.cfg.Space(tokens.SpaceMD))
	box.AddClass("agents-card")
	box.SetSizeRequest(c.cfg.Px(cardW), 0)
	box.SetAccessibleName(heading)
	box.Append(c.paragraph(styling.Body, heading, css.Heading), false)
	return box
}

// popover shows content in a popover at a widget with the keyboard on focus, nil
// for its first control. It replaces the one that is open.
func (c *Client) popover(at widget.Boundser, content, focus widget.Widget) {
	c.closeCard()
	c.allowed = nil
	var closed bool
	dismiss, err := c.cfg.Host.Popover(app.PopoverConfig{
		Anchor: at, Content: content, Align: app.PopoverStart, Gap: widget.PopoverGap(), Focus: focus,
		OnClosed: func() { closed = true },
	})
	if err != nil {
		c.cfg.Log.Printf("agents: %v", err)
		return
	}
	c.closeCard = func() {
		if !closed {
			closed = true
			dismiss()
		}
	}
}

// buttons is a row of buttons that wraps where there is no room.
func (c *Client) buttons(all ...control) *widget.FlowBox {
	gap := c.cfg.Space(tokens.SpaceSM)
	row := widget.NewWrapBox(gap, gap, widget.JustifyStart)
	for _, b := range all {
		row.Append(b)
	}
	return row
}

// check is a choice with what it means, "" for nothing more.
func (c *Client) check(label, description string) *widget.CheckButton {
	text := widget.NewBox(widget.Column, 0, 0)
	text.Append(c.paragraph(styling.Body, label), false)
	if description != "" {
		text.Append(c.paragraph(styling.Caption, description, css.Caption, css.DimLabel), false)
	}
	check := widget.NewCheckButton(false)
	check.SetChild(text)
	check.SetAccessibleName(label)
	return check
}

// exactly shows text letter by letter, to be selected but not changed.
func (c *Client) exactly(text, name string) *widget.TextArea {
	area := widget.NewTextArea(c.cfg.Face(styling.Body), 0)
	area.AddClass("agents-exact", widgets.CodeLineClass)
	area.SetText(text)
	area.SetReadOnly(true)
	area.SetAccessibleName(name)
	return area
}

// exact is exactly what is asked about, which scrolls when it is long.
func (c *Client) exact(text string) widget.Widget {
	return c.bounded(c.exactly(text, locale.T().Get("agents-exact")), askedH)
}

// bounded has w scroll where it is taller than most, in pixels at scale 1.
func (c *Client) bounded(w widget.Widget, most int) *widget.Scroll {
	scroll := widget.NewScroll(w)
	scroll.VerticalOnly, scroll.FillX, scroll.ShowBars = true, true, true
	scroll.SetMaxContentHeight(c.cfg.Px(most))
	return scroll
}
