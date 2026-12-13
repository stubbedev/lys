package settings

import (
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/settings/internal/locale"
)

const treemanBinary = "treeman"

func treemanNote(k *kit) widget.Widget {
	t := locale.T()
	box := gapBox(widget.Column)
	box.Append(k.note(t.Get("settings-treeman-about"), "settings-section-description"), false)
	if k.parts.treeman {
		return box
	}
	box.Append(wrapped(k.label(t.Get("settings-treeman-missing"), css.Caption, css.Warning)), false)
	return box
}
