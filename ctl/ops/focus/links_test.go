package focus

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"desktop/daytime",
		"lib/inotify",
		"lib/shellbus",
		"lib/timerfd",
		"lib/wallclock",
		"shell/service/focusipc",
	)
}
