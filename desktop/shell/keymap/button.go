package keymap

import (
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func iconButton(m widgets.Metrics, icon, name, tip string) *widget.Button {
	b := widget.NewButton(m.Icon(icon), 0, 0)
	b.AddClass(css.Ghost, css.Icon, css.Small)
	b.SetTooltip(tip)
	b.SetAccessibleName(name)
	return b
}

// Button is a's icon, which does it when clicked and leaves the keyboard where
// it is.
func Button[C any](m widgets.Metrics, t *i18n.Loader, c C, a Action[C]) *widget.Button {
	b := iconButton(m, a.Icon, a.Title(t), a.Tooltip(t))
	b.SetFocusOnClick(false)
	b.OnClick = func() { a.Run(c, b) }
	return b
}

// ItemsAt are the actions of groups for a MenuButton, done at the button.
func ItemsAt[C any](t *i18n.Loader, c C, groups ...[]Action[C]) func(b *widget.Button) []widget.MenuItem {
	return func(b *widget.Button) []widget.MenuItem { return Items(t, c, b, groups...) }
}

// MenuButton has items in a menu behind icon, which are asked for as it opens.
func MenuButton(m widgets.Metrics, icon, name string, items func(b *widget.Button) []widget.MenuItem) *widget.Button {
	b := iconButton(m, icon, name, name)
	b.OnClick = func() {
		widget.OpenMenu(b, b, m.Face(styling.Body), items(b), widget.MenuOptions{Gap: widget.PopoverGap()})
	}
	return b
}
