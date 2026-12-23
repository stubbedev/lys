package idle

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"desktop/service/idleinhibit/inhibitduration",
		"lib/inotify",
		"lib/shellbus",
		"lib/wallclock",
		"shell/service/idleinhibitipc",
	)
}
