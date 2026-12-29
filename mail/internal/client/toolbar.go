package client

import (
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func (c *Client) iconButton(a action, icon *widget.Icon) *widget.Button {
	b := widget.NewButton(icon, 0, 0)
	b.AddClass(css.Ghost, css.Icon, css.Small)
	b.SetTooltip(a.Tooltip(locale.T()))
	b.SetAccessibleName(a.Tooltip(locale.T()))
	b.OnClick = func() { a.Run(c, b) }
	return b
}

func (c *Client) actionButton(a action) *widget.Button { return c.iconButton(a, c.cfg.Icon(a.Icon)) }

func (c *Client) labelledButton(a action) *widget.Button {
	b := widget.NewButton(widget.NewButtonContent(c.cfg.Face(styling.Body), a.Icon, a.Title(locale.T())), 0, 0)
	b.SetTooltip(a.Tooltip(locale.T()))
	b.SetAccessibleName(a.Title(locale.T()))
	b.OnClick = func() { a.Run(c, b) }
	return b
}

func (c *Client) toolbar(groups ...[]*widget.Button) *widget.Box {
	bar := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceSM), c.cfg.Space(tokens.SpaceSM))
	bar.AddClass("mail-toolbar", css.Toolbar)
	last := len(groups) - 1
	for i, g := range groups {
		switch {
		case i == last:
			bar.Append(widget.NewSpacer(0, 0), true)
		case i > 0:
			bar.AppendAligned(widget.NewSeparator(widget.Vertical), false, widget.AlignFill)
		}
		group := widget.NewBox(widget.Row, c.cfg.Space(tokens.Space2XS), 0)
		group.AddClass("mail-toolbar-group")
		for _, b := range g {
			group.AppendAligned(b, false, widget.AlignCenter)
		}
		bar.AppendAligned(group, false, widget.AlignCenter)
	}
	return bar
}
