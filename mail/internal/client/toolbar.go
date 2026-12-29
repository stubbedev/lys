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

// wordedButton is a button of an action with an icon and words, which goes
// without the words where there is no room for them.
type wordedButton struct {
	*widget.Button
	content *widget.ButtonContent
	words   string
}

func (c *Client) wordedButton(a action) *wordedButton {
	words := a.Title(locale.T())
	b := &wordedButton{content: widget.NewButtonContent(c.cfg.Face(styling.Body), a.Icon, words), words: words}
	b.Button = widget.NewButton(b.content, 0, 0)
	b.SetTooltip(a.Tooltip(locale.T()))
	b.SetAccessibleName(words)
	b.OnClick = func() { a.Run(c, b.Button) }
	return b
}

func (b *wordedButton) show(words bool) {
	if b.HasClass(css.Icon) == !words {
		return
	}
	b.SetClass(css.Icon, !words)
	if words {
		b.content.SetLabel(b.words)
		return
	}
	b.content.SetLabel("")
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
