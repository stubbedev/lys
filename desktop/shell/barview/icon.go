package barview

import (
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/config"
)

// IconPx is the bar's icon size in logical pixels; the label height
// scales around it.
const IconPx = 16

// Icon builds the theme icon a module shows beside its label, in its
// state; nil when the module shows none or the name is empty. The glyph
// is the bar button's image: its color and size come from the
// stylesheet (--bar-btn-icon-color, --bar-btn-icon-size). The concrete
// return type keeps nil checks honest: a nil *widget.Icon never hides
// inside a non-nil interface.
func Icon(icon config.IconConfig) *widget.Icon {
	if !icon.Show || icon.Name == "" {
		return nil
	}
	return ChoiceIcon(icon.IconChoice, IconPx)
}

// ChoiceIcon builds the theme icon choice names at px, in its state.
func ChoiceIcon(choice config.IconChoice, px int) *widget.Icon {
	icon := widget.NewThemeIcon(choice.Name, px)
	icon.SetIconState(string(choice.State))
	return icon
}

// IconSetter is an icon a module moves to another choice: the bar's
// *widget.Icon.
type IconSetter interface {
	SetThemeName(name string)
	SetIconState(state string)
}

// ShowIcon moves icon to choice: its name, then its state. On the same
// name only the state changes, so a stateful icon animates to it; a new
// name starts the new icon in the state.
func ShowIcon(icon IconSetter, choice config.IconChoice) {
	icon.SetThemeName(choice.Name)
	icon.SetIconState(string(choice.State))
}
