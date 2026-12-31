package calendar

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"calendar/calendarapi",
		"calendar/quickadd",
		"desktop/desktopentry",
		"desktop/identity",
		"desktop/mime",
		"desktop/opener",
		"desktop/portal/permissions",
		"desktop/resources/symbolic",
		"desktop/shlex",
		"desktop/spawn",
		"desktop/terminal",
		"lib/atomicfile",
		"lib/backoff",
		"lib/contentline",
		"lib/filemagic",
		"lib/fileuri",
		"lib/foldtext",
		"lib/ical",
		"lib/isolation",
		"lib/itemsync",
		"lib/itemsync/standing",
		"lib/link",
		"lib/livedb",
		"lib/mediatype",
		"lib/portalrequest",
		"lib/shellbus",
		"lib/systemd1",
		"lib/timerfd",
		"lib/urischeme",
		"lib/wallclock",
	)
}
