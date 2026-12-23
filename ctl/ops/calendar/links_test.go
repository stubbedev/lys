package calendar

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"desktop/desktopentry",
		"desktop/identity",
		"desktop/mime",
		"desktop/opener",
		"desktop/portal/permissions",
		"desktop/shlex",
		"desktop/spawn",
		"desktop/terminal",
		"lib/atomicfile",
		"lib/fileuri",
		"lib/i18n",
		"lib/inotify",
		"lib/isolation",
		"lib/portalrequest",
		"lib/shellbus",
		"lib/systemd1",
		"lib/timerfd",
		"lib/wallclock",
		"lib/xdg",
		"shell/service/calendaripc",
	)
}
