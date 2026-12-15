package bar

import (
	"log"

	"github.com/stubbedev/lys/desktop/vfs/mtpfs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"

	"github.com/stubbedev/lys/shell/service/mtp"
)

func startMTP(session *dbus.Conn) (func(), *mtp.Client) {
	if session == nil {
		return func() {}, nil
	}
	release, err := mtp.NewDaemon(mtpfs.USB).Export(session)
	if err != nil {
		log.Printf("mtp: daemon: %v", err)
		return func() {}, nil
	}
	return release, mtp.NewClient(session)
}
