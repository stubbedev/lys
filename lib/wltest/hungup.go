package wltest

import (
	"errors"
	"net"

	"golang.org/x/sys/unix"
)

// HungUp reports whether err is a write to a client that is gone, which a
// test's end makes of any client: EPIPE, ECONNRESET for one that left with
// something unread, or the connection closed on this side.
func HungUp(err error) bool {
	return errors.Is(err, unix.EPIPE) || errors.Is(err, unix.ECONNRESET) || errors.Is(err, net.ErrClosed)
}
