// Package peergone tells a socket whose other end has left from one that
// failed.
package peergone

import (
	"errors"

	"golang.org/x/sys/unix"
)

// Is reports whether err is a read or a write on a socket whose peer has
// closed it: EPIPE, or ECONNRESET where the peer left something unread. A
// read that ended in order is the reader's io.EOF and not told here.
func Is(err error) bool {
	return errors.Is(err, unix.EPIPE) || errors.Is(err, unix.ECONNRESET)
}
