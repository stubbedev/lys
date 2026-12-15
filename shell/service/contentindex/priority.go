package contentindex

import (
	"errors"
	"fmt"
	"runtime"

	"golang.org/x/sys/unix"
)

// The lowest priorities a thread can take: nice 19, and the idle I/O
// class, which reads only when nothing else does.
const (
	idleNice         = 19
	ioprioWhoProcess = 1
	ioprioClassIdle  = 3
	ioprioClassShift = 13
)

// atLowestPriority locks the calling goroutine to its thread and runs
// the thread at the lowest CPU and I/O priority for good: the goroutine
// never unlocks it, so the thread ends with the goroutine rather than go
// back to the runtime slowed. A program it starts inherits the priority.
func atLowestPriority() error {
	runtime.LockOSThread()
	tid := unix.Gettid()
	nice := unix.Setpriority(unix.PRIO_PROCESS, tid, idleNice)
	var io error
	if _, _, errno := unix.Syscall(unix.SYS_IOPRIO_SET, ioprioWhoProcess, uintptr(tid), ioprioClassIdle<<ioprioClassShift); errno != 0 {
		io = errno
	}
	if err := errors.Join(nice, io); err != nil {
		return fmt.Errorf("lower thread %d's priority: %w", tid, err)
	}
	return nil
}
