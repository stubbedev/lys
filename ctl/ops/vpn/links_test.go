package vpn

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClient(t *testing.T) {
	opstest.RequireLinks(t,
		"desktop/desktopentry",
		"desktop/feed",
		"desktop/identity",
		"desktop/mime",
		"desktop/opener",
		"desktop/portal/permissions",
		"desktop/resources/symbolic",
		"desktop/service/network",
		"desktop/service/network/internal/nmbus",
		"desktop/service/network/openconnect",
		"desktop/service/network/secrets",
		"desktop/shlex",
		"desktop/spawn",
		"lib/atomicfile",
		"lib/filemagic",
		"lib/fileuri",
		"lib/i18n",
		"lib/inotify",
		"lib/isolation",
		"lib/logind",
		"lib/mediatype",
		"lib/networkmanager",
		"lib/portalrequest",
		"lib/posixlocale",
		"lib/shellbus",
		"lib/systemd1",
		"lib/urischeme",
		"lib/userdb",
		"shell/service/vpnipc",
	)
}
