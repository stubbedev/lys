package file

import (
	"testing"

	"github.com/stubbedev/lys/ctl/ops/opstest"
)

func TestLinksOnlyItsClients(t *testing.T) {
	opstest.RequireLinks(t,
		"desktop/desktopentry",
		"desktop/feed",
		"desktop/filemanager",
		"desktop/fileops",
		"desktop/identity",
		"desktop/mime",
		"desktop/mounttable",
		"desktop/mtp",
		"desktop/mtp/ptp",
		"desktop/mtp/usb",
		"desktop/opener",
		"desktop/portal/permissions",
		"desktop/shlex",
		"desktop/spawn",
		"desktop/terminal",
		"desktop/vfs",
		"desktop/vfs/davfs",
		"desktop/vfs/ftpfs",
		"desktop/vfs/mtpfs",
		"desktop/vfs/netfs",
		"desktop/vfs/passwords",
		"desktop/vfs/sftpfs",
		"desktop/vfs/smbfs",
		"lib/atomicfile",
		"lib/dirent",
		"lib/fileuri",
		"lib/i18n",
		"lib/inotify",
		"lib/intconv",
		"lib/isolation",
		"lib/procstat",
		"lib/recentfiles",
		"lib/shellbus",
		"lib/systemd1",
		"lib/udevmonitor",
		"lib/xdg",
		"secrets/client",
		"secrets/secretbus",
		"secrets/transport",
		"shell/service/fileindex",
		"shell/service/mtp",
		"shell/service/udisks",
	)
}
