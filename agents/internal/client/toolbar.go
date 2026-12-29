package client

import (
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func (c *Client) iconButton(a action) *widget.Button {
	return keymap.Button(c.cfg.Metrics, locale.T(), c, a)
}

func (c *Client) label(role styling.TextRole, text string, classes ...string) *widget.Label {
	l := widget.NewLabel(c.cfg.Face(role), text, 0)
	l.AddClass(classes...)
	return l
}

// paragraph is a label that takes as many lines as it needs.
func (c *Client) paragraph(role styling.TextRole, text string, classes ...string) *widget.Label {
	l := c.label(role, text, classes...)
	l.SetWrap(true)
	return l
}

func (c *Client) button(text string, do func(), classes ...string) *widget.Button {
	b := widget.NewButton(c.label(styling.Body, text), 0, 0)
	b.AddClass(classes...)
	b.OnClick = do
	return b
}

func (c *Client) toolbar() *widget.Box {
	bar := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceXS), c.cfg.Space(tokens.SpaceSM))
	bar.AddClass("pane-toolbar", css.Toolbar)
	return bar
}
