// Package procwait waits for the end of a process that is no child of this
// one, such as a service that was asked to quit.
package procwait

import (
	"context"
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/intconv"
)

// Process is one process for as long as it is held, whatever its pid is
// reused for.
type Process struct {
	pid   int
	pidfd int
}

// Open is the process with the id pid, for the caller to Close;
// os.ErrProcessDone when there is none.
func Open(pid int) (*Process, error) {
	pidfd, err := unix.PidfdOpen(pid, 0)
	if errors.Is(err, unix.ESRCH) {
		err = os.ErrProcessDone
	}
	if err != nil {
		return nil, fmt.Errorf("open process %d: %w", pid, err)
	}
	return &Process{pid: pid, pidfd: pidfd}, nil
}

// Wait returns once the process has ended, or with why ctx did before.
func (p *Process) Wait(ctx context.Context) error {
	ended, end, err := os.Pipe()
	if err != nil {
		return fmt.Errorf("wait for process %d to end: %w", p.pid, err)
	}
	defer func() { _ = ended.Close() }()
	defer func() { _ = end.Close() }()
	defer context.AfterFunc(ctx, func() { _ = end.Close() })()
	fds := []unix.PollFd{
		{Fd: intconv.Must[int32](p.pidfd), Events: unix.POLLIN},
		{Fd: intconv.Must[int32](ended.Fd()), Events: unix.POLLIN},
	}
	for {
		_, err := unix.Poll(fds, -1)
		switch {
		case errors.Is(err, unix.EINTR):
		case err != nil:
			return fmt.Errorf("wait for process %d to end: %w", p.pid, err)
		case fds[0].Revents != 0:
			return nil
		default:
			return fmt.Errorf("process %d still runs: %w", p.pid, context.Cause(ctx))
		}
	}
}

// Close lets the process go.
func (p *Process) Close() error {
	if err := unix.Close(p.pidfd); err != nil {
		return fmt.Errorf("let process %d go: %w", p.pid, err)
	}
	return nil
}
