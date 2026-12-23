package wallpaper

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"desktop/service/wallpaper/wallpapermode",
		"lib/shellbus",
		"shell/service/wallpaperipc",
	)
}
