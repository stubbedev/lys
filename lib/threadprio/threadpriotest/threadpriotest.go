// Package threadpriotest stands a fake rtkit in for tests of threads that
// threadprio raises, granting SCHED_BATCH where rtkit would grant SCHED_RR,
// as an unprivileged test may move a thread to SCHED_BATCH but not to
// SCHED_RR.
package threadpriotest

import (
	"errors"
	"fmt"
	"runtime"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/rtkit/rtkittest"
	"github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/threadprio/internal/sched"
)

// LoopRTPriority and GuardRTPriority are the SCHED_RR priorities a raise
// asks rtkit for, for the thread and for its guard.
const (
	LoopRTPriority  = sched.LoopRTPriority
	GuardRTPriority = sched.GuardRTPriority
)

// Request is a SCHED_RR request the stand-in rtkit granted, with the
// policy the thread had before it.
type Request struct {
	TID      int
	Priority int64
	Policy   uint32
}

// OnOwnThread runs job on a thread of its own, which ends with it.
func OnOwnThread[T any](job func() T) T {
	out := make(chan T, 1)
	go func() {
		runtime.LockOSThread()
		out <- job()
	}()
	return <-out
}

// ScheduleOf reads the policy, real-time priority and nice value of
// thread tid.
func ScheduleOf(tid int) (unix.SchedAttr, error) { return sched.Of(tid) }

func demotionUnavailable(start uint32, probe error) (reason string, err error) {
	switch {
	case probe == nil:
		return "", nil
	case !errors.Is(probe, unix.EPERM):
		return "", fmt.Errorf("probe a move from policy %d to SCHED_BATCH: %w", start, probe)
	case start == unix.SCHED_IDLE:
		return "this thread starts under SCHED_IDLE (a nix-daemon with daemonCPUSchedPolicy idle), which an unprivileged thread without an RLIMIT_NICE allowance cannot leave for SCHED_NORMAL", nil
	default:
		return fmt.Sprintf("this thread may not move from policy %d to SCHED_BATCH or SCHED_NORMAL: %v", start, probe), nil
	}
}

// RequireStandIn skips the test where a thread may not move to
// SCHED_BATCH, which the stand-in rtkit grants for SCHED_RR.
func RequireStandIn(t testing.TB) {
	t.Helper()
	type probe struct {
		reason string
		err    error
	}
	p := OnOwnThread(func() probe {
		start, err := unix.SchedGetAttr(0, 0)
		if err != nil {
			return probe{err: fmt.Errorf("read this thread's policy: %w", err)}
		}
		reason, err := demotionUnavailable(start.Policy, sched.SetPolicyKeepingNice(unix.Gettid(), unix.SCHED_BATCH))
		return probe{reason, err}
	})
	if p.err != nil {
		t.Fatal(p.err)
	}
	if p.reason != "" {
		t.Skip(p.reason)
	}
}

// WithLimit sets the soft limit of resource to soft until the test ends,
// skipping it where the hard limit is lower.
func WithLimit(t testing.TB, resource int, soft uint64) {
	t.Helper()
	var was unix.Rlimit
	if err := unix.Getrlimit(resource, &was); err != nil {
		t.Fatalf("read resource limit %d: %v", resource, err)
	}
	if soft > was.Max {
		t.Skipf("the hard limit of resource %d is %d, below %d", resource, was.Max, soft)
	}
	if err := unix.Setrlimit(resource, &unix.Rlimit{Cur: soft, Max: was.Max}); err != nil {
		t.Fatalf("set the soft limit of resource %d to %d: %v", resource, soft, err)
	}
	t.Cleanup(func() {
		if err := unix.Setrlimit(resource, &was); err != nil {
			t.Errorf("restore resource limit %d to %+v: %v", resource, was, err)
		}
	})
}

// WithoutNiceAllowance takes away the RLIMIT_NICE allowance until the
// test ends, skipping it where CAP_SYS_NICE makes that allowance moot.
func WithoutNiceAllowance(t testing.TB) {
	t.Helper()
	hdr := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var data [2]unix.CapUserData
	if err := unix.Capget(&hdr, &data[0]); err != nil {
		t.Fatalf("read this process's capabilities: %v", err)
	}
	if data[unix.CAP_SYS_NICE/32].Effective&(1<<(unix.CAP_SYS_NICE%32)) != 0 {
		t.Skip("this process holds CAP_SYS_NICE, which no RLIMIT_NICE bounds")
	}
	WithLimit(t, unix.RLIMIT_NICE, 0)
}

// WithoutRTPrio takes away the RLIMIT_RTPRIO allowance until the test
// ends.
func WithoutRTPrio(t testing.TB) {
	t.Helper()
	WithLimit(t, unix.RLIMIT_RTPRIO, 0)
}

// RtkitStandingInWithBatch serves an rtkit that grants SCHED_RR at
// LoopRTPriority and GuardRTPriority as SCHED_BATCH and sends each grant
// on asked.
func RtkitStandingInWithBatch(t testing.TB) (bus string, asked <-chan Request) {
	t.Helper()
	requests := make(chan Request, 16)
	return rtkittest.Serve(t, func(req rtkittest.Request) *dbus.Error {
		if req.Method != rtkittest.Realtime || (req.Value != LoopRTPriority && req.Value != GuardRTPriority) {
			return dbus.MakeFailedError(fmt.Errorf("the fake rtkit grants SCHED_RR %d and %d only, not %+v", LoopRTPriority, GuardRTPriority, req))
		}
		attr, err := unix.SchedGetAttr(req.TID, 0)
		if err != nil {
			return dbus.MakeFailedError(fmt.Errorf("read the policy of thread %d: %w", req.TID, err))
		}
		if err := sched.SetPolicyKeepingNice(req.TID, unix.SCHED_BATCH); err != nil {
			return dbus.MakeFailedError(fmt.Errorf("stand SCHED_BATCH in for SCHED_RR: %w", err))
		}
		requests <- Request{req.TID, req.Value, attr.Policy}
		return nil
	}), requests
}
