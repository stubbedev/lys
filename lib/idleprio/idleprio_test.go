package idleprio

import (
	"errors"
	"math"
	"runtime"
	"testing"

	"golang.org/x/sys/unix"
)

func TestLowerGivesTheThreadTheLowestPriorities(t *testing.T) {
	type priorities struct {
		nice, io int
		err      error
	}
	got := make(chan priorities)
	go func() {
		runtime.LockOSThread()
		tid := unix.Gettid()
		err := Lower(tid)
		nice, niceErr := unix.Getpriority(unix.PRIO_PROCESS, tid)
		io, _, errno := unix.Syscall(unix.SYS_IOPRIO_GET, ioprioWhoProcess, uintptr(tid), 0)
		if errno != 0 {
			err = errors.Join(err, errno)
		}
		got <- priorities{nice: 20 - nice, io: int(io >> ioprioClassShift), err: errors.Join(err, niceErr)}
	}()
	if p := <-got; p.err != nil || p.nice != 19 || p.io != ioprioClassIdle {
		t.Errorf("the thread is at nice %d and I/O class %d, %v; want nice 19 and class %d", p.nice, p.io, p.err, ioprioClassIdle)
	}
}

func TestLowerSaysThatTheThreadHasEnded(t *testing.T) {
	if err := Lower(math.MaxInt32); !errors.Is(err, unix.ESRCH) {
		t.Errorf("a thread that is not there gave %v, want ESRCH", err)
	}
}
