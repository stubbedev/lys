package idle

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"desktop/identity",
		"desktop/service/idleinhibit/inhibitduration",
		"lib/inotify",
		"lib/shellbus",
		"lib/timerfd",
		"lib/wallclock",
		"shell/service/idleinhibitipc",
	)
}
