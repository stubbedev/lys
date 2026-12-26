package wltest

import (
	"errors"
	"net"

	"github.com/stubbedev/lys/lib/peergone"
)

// HungUp reports whether err is a write to a client that is gone, which a
// test's end makes of any client: its end closed, or the connection on this
// side.
func HungUp(err error) bool {
	return peergone.Is(err) || errors.Is(err, net.ErrClosed)
}
