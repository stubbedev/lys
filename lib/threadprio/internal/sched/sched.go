// Package sched reads and sets a thread's scheduling policy, real-time
// priority and nice value, always resetting them in the children it forks.
package sched

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// LoopRTPriority is the SCHED_RR priority of a raised thread,
// GuardRTPriority that of the guard watching it.
const (
	LoopRTPriority  = 1
	GuardRTPriority = LoopRTPriority + 1
)

// Of reads the policy, real-time priority and nice value of thread tid.
func Of(tid int) (unix.SchedAttr, error) {
	attr, err := unix.SchedGetAttr(tid, 0)
	if err != nil {
		return unix.SchedAttr{}, fmt.Errorf("read the scheduling of thread %d: %w", tid, err)
	}
	prio, err := unix.Getpriority(unix.PRIO_PROCESS, tid)
	if err != nil {
		return unix.SchedAttr{}, fmt.Errorf("read the nice value of thread %d: %w", tid, err)
	}
	return unix.SchedAttr{Size: unix.SizeofSchedAttr, Policy: attr.Policy, Priority: attr.Priority, Nice: int32(20 - prio)}, nil //nolint:gosec // getpriority returns 20 minus a nice value in [-20, 19]
}

// Set moves thread tid to attr, resetting it in the children it forks.
func Set(tid int, attr unix.SchedAttr) error {
	attr.Flags = unix.SCHED_FLAG_RESET_ON_FORK
	if err := unix.SchedSetAttr(tid, &attr, 0); err != nil {
		return fmt.Errorf("move thread %d to policy %d, priority %d, nice %d: %w", tid, attr.Policy, attr.Priority, attr.Nice, err)
	}
	return nil
}

// SetPolicyKeepingNice moves thread tid to policy at real-time priority
// 0, keeping its nice value.
func SetPolicyKeepingNice(tid int, policy uint32) error {
	attr, err := Of(tid)
	if err != nil {
		return err
	}
	attr.Policy, attr.Priority = policy, 0
	return Set(tid, attr)
}
