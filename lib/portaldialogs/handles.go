package portaldialogs

import (
	"strconv"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Handles names the requests one connection makes of the dialogs: base,
// the connection's unique name as a portal handle spells it, and a
// serial. A bus never gives a unique name out twice, so no two requests
// share a handle, from this process or one that ran before it: the
// dialogs take a Dismiss for a handle they have not seen yet to be for a
// request still on its way.
type Handles struct {
	prefix string
	serial atomic.Uint64
}

// NewHandles names conn's requests under base.
func NewHandles(conn *dbus.Conn, base string) *Handles {
	return &Handles{prefix: base + "/" + portalrequest.HandleSender(conn.Names()[0]) + "/"}
}

// Next is the handle of a new request.
func (h *Handles) Next() string {
	return h.prefix + strconv.FormatUint(h.serial.Add(1), 10)
}
