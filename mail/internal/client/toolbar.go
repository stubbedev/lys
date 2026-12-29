package client

import (
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// quietButton is a small button without a frame, which leaves the keyboard where
// it is.
func quietButton(content widget.Widget, tip string, do func()) *widget.Button {
	b := widget.NewButton(content, 0, 0)
	b.AddClass(css.Ghost, css.Small)
	b.SetTooltip(tip)
	b.SetAccessibleName(tip)
	b.SetFocusOnClick(false)
	b.OnClick = do
	return b
}

func iconButton(icon *widget.Icon, tip string, do func()) *widget.Button {
	b := quietButton(icon, tip, do)
	b.AddClass(css.Icon)
	return b
}

func (c *Client) openMenu(from *widget.Button, items []widget.MenuItem) {
	widget.OpenMenu(from, from, c.cfg.Face(styling.Body), items, widget.MenuOptions{Gap: widget.PopoverGap()})
}

func (c *Client) labelledButton(a action) *widget.Button {
	b := widget.NewButton(widget.NewButtonContent(c.cfg.Face(styling.Body), a.Icon, a.Title(locale.T())), 0, 0)
	b.SetTooltip(a.Tooltip(locale.T()))
	b.SetAccessibleName(a.Title(locale.T()))
	b.OnClick = func() { a.Run(c, b) }
	return b
}

// toolbar is the bar over a pane: what leads, its title, and what it offers.
func (c *Client) toolbar(lead *widget.Button, title *widget.Label, offers ...*widget.Button) *widget.Box {
	bar := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceXS), c.cfg.Space(tokens.SpaceSM))
	bar.AddClass("pane-toolbar", css.Toolbar)
	bar.AppendAligned(lead, false, widget.AlignCenter)
	title.AddClass("pane-title")
	title.SetEllipsize(widget.EllipsizeEnd)
	bar.AppendAligned(title, true, widget.AlignCenter)
	for _, b := range offers {
		bar.AppendAligned(b, false, widget.AlignCenter)
	}
	return bar
}

// strip is a line under a bar: words, and a button about them.
func (c *Client) strip(class string, words *widget.Label, b *widget.Button) *widget.Box {
	pad := c.cfg.Space(tokens.SpaceSM)
	line := widget.NewBox(widget.Row, pad, 0)
	line.AddClass(class)
	line.SetPadding(render.Insets{Left: pad + c.cfg.Space(tokens.SpaceXS), Right: pad})
	line.AppendAligned(words, true, widget.AlignCenter)
	line.AppendAligned(b, false, widget.AlignCenter)
	return line
}
