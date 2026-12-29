package client

import (
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func (c *Client) iconButton(a action) *widget.Button {
	b := widget.NewButton(c.cfg.Icon(a.Icon), 0, 0)
	b.AddClass(css.Ghost, css.Icon, css.Small)
	b.SetTooltip(a.Tooltip(locale.T()))
	b.SetAccessibleName(a.Title(locale.T()))
	b.SetFocusOnClick(false)
	b.OnClick = func() { a.Run(c, b) }
	return b
}

func (c *Client) toolbar() *widget.Box {
	bar := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceXS), c.cfg.Space(tokens.SpaceSM))
	bar.AddClass("agents-toolbar", css.Toolbar)
	return bar
}
