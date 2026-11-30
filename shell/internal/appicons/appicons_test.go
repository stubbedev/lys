package appicons

import (
	"testing"

	"github.com/stubbedev/lys/desktop/icons"
)

func TestTheDefaultIconsAreBundled(t *testing.T) {
	for _, e := range Default {
		if !icons.Bundled(e.Icon) {
			t.Errorf("%s maps to %s, which lys does not bundle", e.Pattern, e.Icon)
		}
	}
}
