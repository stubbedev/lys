// Package powerbus is the system bus name the lys-power daemon serves
// each of its interfaces under, every one at an object of its own.
package powerbus

import (
	"errors"

	"github.com/stubbedev/lys/lib/dbusx"
)

// Program is the daemon's executable.
const Program = "lys-power"

// Name is lys-power's one name on the system bus.
const Name = "dev.stubbe.lys.Power1"

// Absent reports a call that failed because there is nothing to answer
// it: lys-power is not running, or runs without the policy the interface
// is for, as on a machine without the hardware.
func Absent(err error) bool {
	return errors.Is(err, dbusx.ErrNotRunning) || errors.Is(err, dbusx.ErrUnavailable)
}
