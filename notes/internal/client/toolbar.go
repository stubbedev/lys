package client

import (
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func (c *Client) iconButton(a action) *widget.Button {
	return keymap.Button(c.cfg.Metrics, locale.T(), c, a)
}

func (c *Client) toolbar() *widget.Box {
	bar := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceXS), c.cfg.Space(tokens.SpaceSM))
	bar.AddClass("pane-toolbar", css.Toolbar)
	return bar
}
