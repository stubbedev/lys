package main

import (
	"errors"
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

const (
	idleNice         = 19
	ioprioWhoProcess = 1
	ioprioClassIdle  = 3
	ioprioClassShift = 13
)

func lowerPriority() error {
	var errs []error
	for range 3 {
		entries, err := os.ReadDir("/proc/self/task")
		if err != nil {
			return err
		}
		for _, e := range entries {
			tid, err := strconv.Atoi(e.Name())
			if err != nil {
				continue
			}
			if err := unix.Setpriority(unix.PRIO_PROCESS, tid, idleNice); err != nil && !errors.Is(err, unix.ESRCH) {
				errs = append(errs, err)
			}
			if _, _, errno := unix.Syscall(unix.SYS_IOPRIO_SET, ioprioWhoProcess, uintptr(tid), ioprioClassIdle<<ioprioClassShift); errno != 0 && errno != unix.ESRCH {
				errs = append(errs, errno)
			}
		}
	}
	return errors.Join(errs...)
}
