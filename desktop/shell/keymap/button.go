package keymap

import (
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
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

// MenuButton has the actions of groups in a menu, done at the widget at, or at
// the button for nil.
func MenuButton[C any](m widgets.Metrics, t *i18n.Loader, c C, name string, at widget.Widget, groups ...[]Action[C]) *widget.Button {
	b := iconButton(m, symbolic.Ellipsis, name, name)
	if at == nil {
		at = b
	}
	b.OnClick = func() {
		widget.OpenMenu(b, b, m.Face(styling.Body), Items(t, c, at, groups...), widget.MenuOptions{Gap: widget.PopoverGap()})
	}
	return b
}
