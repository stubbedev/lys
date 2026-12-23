package media

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"desktop/feed",
		"desktop/glob",
		"desktop/service/mpris",
		"lib/mpris2",
		"lib/shellbus",
	)
}
