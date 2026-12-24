package notification

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClients(t *testing.T) {
	opstest.RequireLinks(t,
		"ctl/identity",
		"desktop/daytime",
		"desktop/identity",
		"desktop/service/notifications/notifymodel",
		"desktop/service/notifications/notifypolicy",
		"lib/desktopnotify",
		"lib/fdnotify",
		"lib/shellbus",
		"shell/service/notificationsipc",
	)
}
