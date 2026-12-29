package app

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
		"desktop/resources/symbolic",
		"desktop/shlex",
		"desktop/spawn",
		"desktop/terminal",
		"lib/atomicfile",
		"lib/filemagic",
		"lib/fileuri",
		"lib/isolation",
		"lib/link",
		"lib/livedb",
		"lib/mediatype",
		"lib/portalrequest",
		"lib/systemd1",
		"lib/urischeme",
	)
}
