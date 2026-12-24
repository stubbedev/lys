// Package idleprio gives a thread the lowest priorities there are, for
// work that must not slow anything else.
package idleprio

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

const (
	lowestNice       = 19
	ioprioWhoProcess = 1
	ioprioClassIdle  = 3
	ioprioClassShift = 13
)

// Lower gives the thread tid nice 19 and the idle I/O class, which
// reads only when nothing else does. A program the thread starts
// inherits both. The error is unix.ESRCH when the thread has ended.
func Lower(tid int) error {
	nice := unix.Setpriority(unix.PRIO_PROCESS, tid, lowestNice)
	var io error
	if _, _, errno := unix.Syscall(unix.SYS_IOPRIO_SET, ioprioWhoProcess, uintptr(tid), ioprioClassIdle<<ioprioClassShift); errno != 0 {
		io = errno
	}
	if err := errors.Join(nice, io); err != nil {
		return fmt.Errorf("lower thread %d's priority: %w", tid, err)
	}
	return nil
}
