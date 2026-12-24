// Package volumename names the volumes that have no label, in the language
// of the desktop.
package volumename

import (
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/udisks"
)

// Localized names v by its size, in the decimal units drives are sold in,
// as GVfs does.
func Localized(v udisks.Volume) string { return in(shelllocale.Desktop(), v) }

func in(l *i18n.Loader, v udisks.Volume) string {
	unsized, sized := "volume-unnamed", "volume-unnamed-sized"
	if v.Locked {
		unsized, sized = "volume-encrypted", "volume-encrypted-sized"
	}
	if v.Size == 0 {
		return l.Get(unsized)
	}
	return l.Get(sized, i18n.Str("size", l.DecimalByteSize(v.Size)))
}
