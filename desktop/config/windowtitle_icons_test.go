package config

import (
	"testing"

	"github.com/stubbedev/lys/desktop/icons"
)

func TestTheWindowTitlesBuiltinIconsAreBundled(t *testing.T) {
	for _, m := range WindowTitleBuiltinIcons {
		if !icons.Bundled(m.Icon) {
			t.Errorf("%s maps to %s, which lys does not bundle", m.Pattern, m.Icon)
		}
	}
}
