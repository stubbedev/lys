package media

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"desktop/feed",
		"desktop/glob",
		"desktop/identity",
		"desktop/service/mpris",
		"lib/atomicfile",
		"lib/buildinfo",
		"lib/mpris2",
		"lib/shellbus",
		"lib/xdg",
		"shell/service/lyrics",
	)
}
