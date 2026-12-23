// Package timerfd arms kernel timers for an instant of the wall clock or of
// the boot clock, both of which pass while the machine sleeps. The timers of
// the runtime do not count a suspend, so a deadline on one of them comes late
// by however long the machine slept.
package timerfd

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// ErrClockSet is Wait finding that the wall clock jumped, set by someone or
// moved on by a suspend, since a Realtime timer was armed: what it was armed
// for is to be worked out and armed again.
var ErrClockSet = errors.New("the wall clock was set")

// Boot is an instant of the boot clock: how long the machine has been up,
// asleep or not. Unlike the wall clock nothing sets it.
type Boot time.Duration

// Add is the instant d after b.
func (b Boot) Add(d time.Duration) Boot { return b + Boot(d) }

func (b Boot) String() string { return time.Duration(b).String() + " after boot" }

// SinceBoot is the boot clock's time now. Reading it fails only on a kernel
// without the clock, on which nothing here works.
func SinceBoot() Boot {
	var now unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &now); err != nil {
		panic(fmt.Sprintf("timerfd: read CLOCK_BOOTTIME: %v", err))
	}
	return Boot(now.Nano())
}

// Clock is a clock of the kernel whose instants are of type I.
type Clock[I any] struct {
	name  string
	id    int
	flags int
	now   func() I
	nanos func(I) int64
}

var (
	// Realtime is the wall clock. A jump of it wakes a timer on it early,
	// with ErrClockSet.
	Realtime = Clock[time.Time]{name: "wall clock", id: unix.CLOCK_REALTIME, flags: unix.TFD_TIMER_CANCEL_ON_SET, now: time.Now, nanos: time.Time.UnixNano}
	// Boottime is the boot clock. A deadline that passes in a suspend fires
	// on the resume.
	Boottime = Clock[Boot]{name: "boot clock", id: unix.CLOCK_BOOTTIME, now: SinceBoot, nanos: func(b Boot) int64 { return int64(b) }}
)

// Timer is one timer on a clock. Arming and closing it is safe while a
// goroutine waits on it; one goroutine waits at a time.
type Timer[I any] struct {
	clock   Clock[I]
	file    *os.File
	conn    syscall.RawConn
	expired [8]byte
}

// New makes a timer on clock, not armed.
func New[I any](clock Clock[I]) (*Timer[I], error) {
	fd, err := unix.TimerfdCreate(clock.id, unix.TFD_CLOEXEC|unix.TFD_NONBLOCK)
	if err != nil {
		return nil, fmt.Errorf("create a timer on the %s: %w", clock.name, err)
	}
	file := os.NewFile(uintptr(fd), "timerfd")
	conn, err := file.SyscallConn()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("create a timer on the %s: %w", clock.name, err), file.Close())
	}
	return &Timer[I]{clock: clock, file: file, conn: conn}, nil
}

// Arm has the timer fire once at at, or at once if that has passed,
// in place of what it was armed for.
func (t *Timer[I]) Arm(at I) error { return t.ArmEvery(at, 0) }

// ArmEvery has the timer fire at first and every period after it, in place
// of what it was armed for. Firings missed before a Wait are one.
func (t *Timer[I]) ArmEvery(first I, period time.Duration) error {
	// A value of zero disarms the timer, and a negative one is refused.
	spec := unix.ItimerSpec{
		Value:    unix.NsecToTimespec(max(t.clock.nanos(first), 1)),
		Interval: unix.NsecToTimespec(period.Nanoseconds()),
	}
	if err := t.set(&spec); err != nil {
		return fmt.Errorf("arm a timer on the %s for %v: %w", t.clock.name, first, err)
	}
	return nil
}

// Disarm has the timer fire no more; a firing that already happened stays
// for Wait.
func (t *Timer[I]) Disarm() error {
	if err := t.set(&unix.ItimerSpec{}); err != nil {
		return fmt.Errorf("disarm a timer on the %s: %w", t.clock.name, err)
	}
	return nil
}

func (t *Timer[I]) set(spec *unix.ItimerSpec) error {
	var set error
	if err := t.conn.Control(func(fd uintptr) {
		set = unix.TimerfdSettime(int(fd), unix.TFD_TIMER_ABSTIME|t.clock.flags, spec, nil)
	}); err != nil {
		return err
	}
	return set
}

// Wait returns nil once the timer fires, ErrClockSet once a jump of the wall
// clock wakes it, and os.ErrClosed once it is closed.
func (t *Timer[I]) Wait() error {
	switch _, err := t.file.Read(t.expired[:]); {
	case err == nil:
		return nil
	case errors.Is(err, unix.ECANCELED):
		return ErrClockSet
	default:
		return fmt.Errorf("wait for a timer on the %s: %w", t.clock.name, err)
	}
}

// Close frees the timer and ends a Wait.
func (t *Timer[I]) Close() error { return t.file.Close() }
