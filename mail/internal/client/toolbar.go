package client

import (
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func (c *Client) iconButton(a action, icon *widget.Icon) *widget.Button {
	b := widget.NewButton(icon, 0, 0)
	b.AddClass(css.Ghost, css.Icon, css.Small)
	b.SetTooltip(a.tooltip())
	b.SetAccessibleName(a.tooltip())
	b.OnClick = func() { a.do(c, b) }
	return b
}

func (c *Client) actionButton(a action) *widget.Button { return c.iconButton(a, c.cfg.icon(a.icon)) }

func (c *Client) labelledButton(a action) *widget.Button {
	b := widget.NewButton(widget.NewButtonContent(c.cfg.face(styling.Body), a.icon, a.title()), 0, 0)
	b.SetTooltip(a.tooltip())
	b.SetAccessibleName(a.title())
	b.OnClick = func() { a.do(c, b) }
	return b
}

func (c *Client) suggestedButton(a action) *widget.Button {
	b := c.labelledButton(a)
	b.AddClass(css.SuggestedAction)
	return b
}

func (c *Client) toolbar(groups ...[]*widget.Button) *widget.Box {
	bar := widget.NewBox(widget.Row, c.cfg.space(tokens.SpaceSM), c.cfg.space(tokens.SpaceSM))
	bar.AddClass("mail-toolbar", css.Toolbar)
	last := len(groups) - 1
	for i, g := range groups {
		switch {
		case i == last:
			bar.Append(widget.NewSpacer(0, 0), true)
		case i > 0:
			bar.AppendAligned(widget.NewSeparator(widget.Vertical), false, widget.AlignFill)
		}
		group := widget.NewBox(widget.Row, c.cfg.space(tokens.Space2XS), 0)
		group.AddClass("mail-toolbar-group")
		for _, b := range g {
			group.AppendAligned(b, false, widget.AlignCenter)
		}
		bar.AppendAligned(group, false, widget.AlignCenter)
	}
	return bar
}
