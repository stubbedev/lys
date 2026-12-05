// Package threadprio raises the thread a frame loop or an input loop runs
// on above the session's other work: to nice -10, or to SCHED_RR behind a
// guard that drops it back whenever it runs a slice of RLIMIT_RTTIME
// without blocking, directly where the rtprio and nice limits allow it and
// through rtkit where they do not. Every raise resets in forked children
// and is given back by Raised.Restore.
package threadprio

import (
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/rtkit"
	"github.com/stubbedev/lys/lib/threadprio/internal/sched"
)

// LoopNice is the nice value of a thread raised without SCHED_RR.
const (
	LoopNice = -10

	rtChecksPerLimit = 10

	rtRegainFirstWait = time.Second
	rtRegainMostWait  = time.Minute
)

// ErrNormalPriority is the error of a raise that left the thread at the
// priority it had.
var ErrNormalPriority = errors.New("keeps its normal priority, as it needs an rtprio or nice limit (packaging/limits.d/90-lys-wm.conf), CAP_SYS_NICE or rtkit")

// FullUtil is the minimum utilisation clamp of a raised thread: the
// whole of a performance core.
const FullUtil = 1024

// ErrNoUtilClamp is the error of a raise whose thread the kernel would
// not clamp to full utilisation, so it may run on an efficiency core.
var ErrNoUtilClamp = errors.New("may run on an efficiency core, as the kernel refused it a minimum utilisation clamp")

// Thread names the thread a raise is for, in what the raise reports.
type Thread string

// Hand runs job on the raised thread's own loop, as what.
type Hand func(what string, job func() error)

// Say reports a line about a raised thread's priority.
type Say func(line string)

// Level is what a raise reached.
type Level uint8

// The levels, from the thread's own priority up.
const (
	Normal Level = iota
	Nice
	NiceThroughRtkit
	Realtime
	RealtimeThroughRtkit
)

// String names the scheduling l stands for.
func (l Level) String() string {
	switch l {
	case Normal:
		return "normal priority"
	case Nice:
		return fmt.Sprintf("nice %d", LoopNice)
	case NiceThroughRtkit:
		return fmt.Sprintf("nice %d through rtkit", LoopNice)
	case Realtime:
		return "SCHED_RR"
	case RealtimeThroughRtkit:
		return "SCHED_RR through rtkit"
	}
	panic(fmt.Sprintf("threadprio: level %d is none of Normal, Nice, NiceThroughRtkit, Realtime and RealtimeThroughRtkit", uint8(l)))
}

// Raised is a raise of the calling thread: its level and how to give it
// back.
type Raised struct {
	Level   Level
	restore func() error
	yield   func()
}

// Restore gives the thread back the scheduling it had before the raise
// and stops the raise's guard. It runs on the raised thread.
func (r Raised) Restore() error { return r.restore() }

// Yield drops a guarded SCHED_RR thread to normal priority for work
// that may run long without blocking, such as a shader compile; the
// thread retakes SCHED_RR from its loop through the raise's Hand.
func (r Raised) Yield() { r.yield() }

func keepRealtime() {}

type realtime func(tid int, priority uint32) error

func schedRR(tid int, priority uint32) error {
	rr := unix.SchedAttr{Size: unix.SizeofSchedAttr, Policy: unix.SCHED_RR, Priority: priority, Flags: unix.SCHED_FLAG_RESET_ON_FORK}
	if err := unix.SchedSetAttr(tid, &rr, 0); err != nil {
		return fmt.Errorf("SCHED_RR %d for thread %d: %w", priority, tid, err)
	}
	return nil
}

func throughRtkit(systemBus string) realtime {
	return func(tid int, priority uint32) error {
		kit, err := rtkit.Open(systemBus)
		if err != nil {
			return err
		}
		return errors.Join(kit.Realtime(tid, priority), kit.Close())
	}
}

type raising struct {
	name Thread
	tid  int
	was  unix.SchedAttr
}

type utilClamp func(tid int, min uint32) error

func (name Thread) begin() (raising, error) {
	tid := unix.Gettid()
	was, err := sched.Of(tid)
	if err != nil {
		return raising{}, fmt.Errorf("%s %w: %w", name, ErrNormalPriority, err)
	}
	return raising{name: name, tid: tid, was: was}, nil
}

func unraised() Raised {
	return Raised{Level: Normal, restore: func() error { return nil }, yield: keepRealtime}
}

func (r raising) giveBack() error {
	if err := sched.Set(r.tid, r.was); err != nil {
		return fmt.Errorf("give %s back its scheduling: %w", r.name, err)
	}
	return nil
}

func (r raising) raised(level Level, stop func(), yield func()) Raised {
	return Raised{Level: level, yield: yield, restore: func() error {
		stop()
		return r.giveBack()
	}}
}

// Nice raises the calling thread to LoopNice directly, never through
// rtkit, so it opens no bus connection and cannot block on one, and
// clamps its minimum utilisation to full, so the scheduler places it on
// a performance core; a clamp the kernel refuses adds ErrNoUtilClamp to
// the error and leaves the rest of the raise. Its caller keeps the
// thread locked to its goroutine until Restore. A refusal returns
// ErrNormalPriority with the reason, with a Raised at Normal whose
// Restore still holds.
func (name Thread) Nice() (Raised, error) {
	return name.raise(sched.SetUtilMin, func(r raising) (Raised, error) { return r.nice(nil, nil) })
}

// Realtime raises and clamps the calling thread as Nice does, but to
// SCHED_RR first, directly or through rtkit on systemBus, under a guard
// that hands its regains to hand and reports through say whenever
// RLIMIT_RTTIME is finite, and to LoopNice where SCHED_RR is refused.
func (name Thread) Realtime(systemBus string, hand Hand, say Say) (Raised, error) {
	return name.raise(sched.SetUtilMin, func(r raising) (Raised, error) { return r.realtimeLadder(systemBus, hand, say) })
}

func (name Thread) raise(clamp utilClamp, ladder func(raising) (Raised, error)) (Raised, error) {
	r, err := name.begin()
	if err != nil {
		return unraised(), err
	}
	raised, err := ladder(r)
	if clampErr := clamp(r.tid, FullUtil); clampErr != nil {
		return raised, errors.Join(err, fmt.Errorf("%s %w: %w", name, ErrNoUtilClamp, clampErr))
	}
	restore := raised.restore
	raised.restore = func() error {
		return errors.Join(restore(), clamp(r.tid, r.was.Util_min))
	}
	return raised, err
}

func (r raising) realtimeLadder(systemBus string, hand Hand, say Say) (Raised, error) {
	guardRaise := func(guard int) error {
		direct := schedRR(guard, sched.GuardRTPriority)
		if direct == nil {
			return nil
		}
		if kitErr := throughRtkit(systemBus)(guard, sched.GuardRTPriority); kitErr != nil {
			return errors.Join(direct, kitErr)
		}
		return nil
	}
	var errs []error
	for _, rt := range []struct {
		level Level
		raise realtime
	}{
		{Realtime, schedRR},
		{RealtimeThroughRtkit, throughRtkit(systemBus)},
	} {
		stop, yield, err := r.realtime(rt.raise, guardRaise, hand, say)
		if err == nil {
			return r.raised(rt.level, stop, yield), nil
		}
		errs = append(errs, err)
	}
	return r.nice(errs, func(tid int) error {
		kit, err := rtkit.Open(systemBus)
		if err != nil {
			return err
		}
		return errors.Join(kit.HighPriority(tid, LoopNice), kit.Close())
	})
}

func (r raising) nice(errs []error, throughRtkit func(tid int) error) (Raised, error) {
	nice := unix.SchedAttr{Size: unix.SizeofSchedAttr, Policy: unix.SCHED_NORMAL, Nice: LoopNice, Flags: unix.SCHED_FLAG_RESET_ON_FORK}
	niceErr := unix.SchedSetAttr(r.tid, &nice, 0)
	if niceErr == nil {
		return r.raised(Nice, func() {}, keepRealtime), nil
	}
	errs = append(errs, fmt.Errorf("nice %d: %w", LoopNice, niceErr))
	if throughRtkit != nil {
		kitErr := throughRtkit(r.tid)
		if kitErr == nil {
			return r.raised(NiceThroughRtkit, func() {}, keepRealtime), nil
		}
		errs = append(errs, kitErr)
	}
	return r.raised(Normal, func() {}, keepRealtime), fmt.Errorf("%s %w: %w", r.name, ErrNormalPriority, errors.Join(errs...))
}

func (r raising) realtime(raise realtime, guardRaise func(guard int) error, hand Hand, say Say) (stop func(), yield func(), err error) {
	if err := raise(r.tid, sched.LoopRTPriority); err != nil {
		return nil, nil, err
	}
	var limit unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_RTTIME, &limit); err != nil {
		return nil, nil, errors.Join(fmt.Errorf("read RLIMIT_RTTIME: %w", err), sched.Set(r.tid, r.was))
	}
	if limit.Max == unix.RLIM_INFINITY {
		return func() {}, keepRealtime, nil
	}
	stop, yield, err = startRTGuard(r.name, r.tid, rtBudget(limit.Max), func() error { return raise(r.tid, sched.LoopRTPriority) }, guardRaise, hand, say)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("%s may not run at SCHED_RR unguarded under a hard RLIMIT_RTTIME of %d µs: %w", r.name, limit.Max, err), sched.Set(r.tid, r.was))
	}
	return stop, yield, nil
}

func rtBudget(hardMicros uint64) time.Duration {
	return time.Duration(hardMicros/rtChecksPerLimit) * time.Microsecond //nolint:gosec // a finite RLIMIT_RTTIME in µs over ten fits a Duration
}
