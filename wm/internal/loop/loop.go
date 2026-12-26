// Package loop is the single-threaded event loop that owns compositor state.
package loop

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/signal"
	"slices"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

type Events uint32

const (
	Readable Events = unix.EPOLLIN
	Writable Events = unix.EPOLLOUT
	Hangup   Events = unix.EPOLLHUP | unix.EPOLLRDHUP
	Error    Events = unix.EPOLLERR
	Edge     Events = unix.EPOLLET
	OneShot  Events = unix.EPOLLONESHOT
)

var ErrClosed = errors.New("loop: closed")

var errWatched = errors.New("already watched by a source that has not been removed")

type token uint64

func (t token) event(events Events) unix.EpollEvent {
	return unix.EpollEvent{Events: uint32(events), Fd: int32(uint32(t)), Pad: int32(uint32(t >> 32))} //nolint:gosec // packs the token into epoll's 64-bit data union
}

func tokenOf(ev *unix.EpollEvent) token {
	return token(uint32(ev.Fd)) | token(uint32(ev.Pad))<<32 //nolint:gosec // unpacks the token from epoll's 64-bit data union
}

type source struct {
	fd      int
	owner   fdOwner
	handler func(Events) error
}

type Loop struct {
	epfd     int
	sources  map[token]*source
	watched  map[int]token
	next     token
	events   []unix.EpollEvent
	pending  []unix.EpollEvent
	idle     []func() error
	running  []func() error
	compose  []func() error
	composed []func() error
	before   []func() error
	flush    []func() error
	stopped  bool
	closed   bool
	wakeups  int
	manual   *Manual
	timers   []*Timer
	due      []*Timer
	seq      uint64
	noPwait2 bool
	timeout  unix.Timespec
	busy     time.Duration
	read     time.Duration

	mailboxFD int
	mu        sync.Mutex
	posted    []func() error
	received  []func() error
	shut      bool

	signals []*signalSource
}

func New() (*Loop, error) {
	epfd, err := unix.EpollCreate1(unix.EPOLL_CLOEXEC)
	if err != nil {
		return nil, fmt.Errorf("loop: epoll_create1: %w", err)
	}
	l := &Loop{epfd: epfd, sources: map[token]*source{}, watched: map[int]token{}, events: make([]unix.EpollEvent, 64)}
	efd, err := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
	if err != nil {
		_ = unix.Close(epfd)
		return nil, fmt.Errorf("loop: eventfd: %w", err)
	}
	l.mailboxFD = efd
	if _, err := l.add(efd, loopOwnsFD, Readable, l.drainMailbox); err != nil {
		_ = unix.Close(efd)
		_ = unix.Close(epfd)
		return nil, err
	}
	return l, nil
}

type Manual struct {
	loop   *Loop
	now    time.Duration
	follow func() time.Duration
	dry    func()
	block  time.Duration
}

func NewManual(start time.Duration) (*Loop, *Manual, error) {
	l, err := New()
	if err != nil {
		return nil, nil, err
	}
	l.manual = &Manual{loop: l, now: start}
	return l, l.manual, nil
}

func (m *Manual) Now() time.Duration {
	if m.follow != nil {
		m.now = max(m.now, m.follow())
	}
	return m.now
}

func (m *Manual) Follow(source func() time.Duration) {
	m.Now()
	m.follow = source
}

func (m *Manual) Set(now time.Duration) {
	m.now = now
}

func (m *Manual) NextTimer() (time.Duration, bool) {
	return m.loop.nextDeadline(anyTimer)
}

func (m *Manual) NextFrame() (time.Duration, bool) {
	return m.loop.nextDeadline(func(t *Timer) bool { return t.kind == frameTimer })
}

func (m *Manual) WhenDry(f func()) {
	m.dry = f
}

func (m *Manual) WaitAtMost(d time.Duration) {
	m.block = max(d, 0)
}

func (l *Loop) Virtual() bool {
	return l.manual != nil
}

func (l *Loop) Now() time.Duration {
	if l.manual != nil {
		return l.manual.Now()
	}
	return Monotonic()
}

func (l *Loop) deadline(d time.Duration) time.Duration {
	if l.manual != nil {
		return l.manual.Now() + max(d, 0)
	}
	return Monotonic() + max(d, 1)
}

type fdOwner uint8

const (
	callerOwnsFD fdOwner = iota
	loopOwnsFD
)

func (l *Loop) add(fd int, owner fdOwner, events Events, handler func(Events) error) (token, error) {
	if l.closed {
		return 0, ErrClosed
	}
	if _, ok := l.watched[fd]; ok {
		return 0, fmt.Errorf("loop: add fd %d: %w", fd, errWatched)
	}
	l.next++
	t := l.next
	ev := t.event(events)
	if err := unix.EpollCtl(l.epfd, unix.EPOLL_CTL_ADD, fd, &ev); err != nil {
		return 0, fmt.Errorf("loop: add fd %d: %w", fd, err)
	}
	l.sources[t] = &source{fd: fd, owner: owner, handler: handler}
	l.watched[fd] = t
	return t, nil
}

func (l *Loop) modify(t token, events Events) error {
	s, ok := l.sources[t]
	if !ok {
		return ErrClosed
	}
	ev := t.event(events)
	if err := unix.EpollCtl(l.epfd, unix.EPOLL_CTL_MOD, s.fd, &ev); err != nil {
		return fmt.Errorf("loop: modify fd %d: %w", s.fd, err)
	}
	return nil
}

func (l *Loop) remove(t token) error {
	s, ok := l.sources[t]
	if !ok {
		return nil
	}
	delete(l.sources, t)
	delete(l.watched, s.fd)
	var errs []error
	if err := unix.EpollCtl(l.epfd, unix.EPOLL_CTL_DEL, s.fd, nil); err != nil && !errors.Is(err, unix.EBADF) && !errors.Is(err, unix.ENOENT) {
		errs = append(errs, fmt.Errorf("loop: remove fd %d: %w", s.fd, err))
	}
	if s.owner == loopOwnsFD {
		if err := unix.Close(s.fd); err != nil {
			errs = append(errs, fmt.Errorf("loop: close fd %d: %w", s.fd, err))
		}
	}
	return errors.Join(errs...)
}

type Source struct {
	loop  *Loop
	token token
}

func (l *Loop) AddFD(fd int, events Events, handler func(Events) error) (*Source, error) {
	t, err := l.add(fd, callerOwnsFD, events, handler)
	if err != nil {
		return nil, err
	}
	return &Source{loop: l, token: t}, nil
}

func (l *Loop) Once(fd int, handler func() error) error {
	var t token
	var err error
	t, err = l.add(fd, loopOwnsFD, Readable, func(Events) error {
		return errors.Join(l.remove(t), handler())
	})
	if err != nil {
		return errors.Join(err, unix.Close(fd))
	}
	return nil
}

func (s *Source) Modify(events Events) error {
	return s.loop.modify(s.token, events)
}

func (s *Source) Remove() error {
	return s.loop.remove(s.token)
}

type Timer struct {
	loop    *Loop
	handler func() error
	at      time.Duration
	seq     uint64
	armed   bool
	kind    timerKind
	removed bool
}

type timerKind uint8

const (
	plainTimer timerKind = iota
	frameTimer
	afterReadTimer
)

func (l *Loop) AddTimer(handler func() error) (*Timer, error) {
	if l.closed {
		return nil, ErrClosed
	}
	t := &Timer{loop: l, handler: handler}
	l.timers = append(l.timers, t)
	return t, nil
}

func (t *Timer) Arm(d time.Duration) error {
	return t.arm(d, plainTimer)
}

func (t *Timer) ArmFrame(d time.Duration) error {
	return t.arm(d, frameTimer)
}

// ArmAfterRead arms t to fire only once a read of the fds the loop waited on
// began at or after its deadline, so what a stalled dispatch left queued on
// another fd lands first.
func (t *Timer) ArmAfterRead(d time.Duration) error {
	return t.arm(d, afterReadTimer)
}

func (t *Timer) arm(d time.Duration, kind timerKind) error {
	if t.removed {
		return ErrClosed
	}
	l := t.loop
	l.seq++
	t.at, t.seq, t.armed, t.kind = l.deadline(d), l.seq, true, kind
	return nil
}

func (t *Timer) Disarm() error {
	if t.removed {
		return ErrClosed
	}
	t.armed = false
	return nil
}

func (t *Timer) Remove() error {
	if t == nil || t.removed {
		return nil
	}
	t.removed, t.armed = true, false
	l := t.loop
	if i := slices.Index(l.timers, t); i >= 0 {
		l.timers = slices.Delete(l.timers, i, i+1)
	}
	return nil
}

func anyTimer(*Timer) bool {
	return true
}

func (l *Loop) nextDeadline(of func(*Timer) bool) (time.Duration, bool) {
	var next time.Duration
	found := false
	for _, t := range l.timers {
		if t.armed && of(t) && (!found || t.at < next) {
			next, found = t.at, true
		}
	}
	return next, found
}

func (l *Loop) fireTimers() (bool, error) {
	now := l.Now()
	l.due = l.due[:0]
	for _, t := range l.timers {
		if t.armed && t.at <= now && (t.kind != afterReadTimer || l.read >= t.at) {
			l.due = append(l.due, t)
		}
	}
	if len(l.due) == 0 {
		return false, nil
	}
	slices.SortFunc(l.due, func(a, b *Timer) int { return cmp.Compare(a.seq, b.seq) })
	for i, t := range l.due {
		l.due[i] = nil
		if !t.armed || t.at > now || l.stopped {
			continue
		}
		t.armed = false
		if err := t.handler(); err != nil {
			return true, err
		}
	}
	return true, nil
}

//go:linkname entersyscallblock runtime.entersyscallblock
func entersyscallblock()

//go:linkname exitsyscall runtime.exitsyscall
func exitsyscall()

// blockingSyscall6 gives the processor up as it enters the kernel. An
// ordinary syscall leaves that to the runtime's sysmon, which wakes some
// 57 times over the 10ms before it does, for every wait of an idle loop.
// Nothing between the two calls may grow the stack.
//
//go:nosplit
func blockingSyscall6(trap, a1, a2, a3, a4, a5, a6 uintptr) (uintptr, unix.Errno) {
	entersyscallblock()
	r, _, errno := unix.RawSyscall6(trap, a1, a2, a3, a4, a5, a6)
	exitsyscall()
	return r, errno
}

func shortSyscall6(trap, a1, a2, a3, a4, a5, a6 uintptr) (uintptr, unix.Errno) {
	r, _, errno := unix.Syscall6(trap, a1, a2, a3, a4, a5, a6)
	return r, errno
}

// sysmonRetake is how long the runtime leaves the processor with a
// syscall (runtime/proc.go, retake): a shorter wait keeps it.
const sysmonRetake = 10 * time.Millisecond

func (l *Loop) wait(block time.Duration) (int, error) {
	call := blockingSyscall6
	if block >= 0 && block < sysmonRetake {
		call = shortSyscall6
	}
	events := uintptr(unsafe.Pointer(&l.events[0])) //nolint:gosec // the kernel fills the loop's events during the call
	if !l.noPwait2 {
		var timeout uintptr
		if block >= 0 {
			l.timeout = unix.NsecToTimespec(block.Nanoseconds())
			timeout = uintptr(unsafe.Pointer(&l.timeout)) //nolint:gosec // the kernel reads the loop's timeout during the call
		}
		n, errno := call(unix.SYS_EPOLL_PWAIT2, uintptr(l.epfd), events, uintptr(len(l.events)), timeout, 0, 0)
		if errno != unix.ENOSYS {
			return waited(n, errno)
		}
		l.noPwait2 = true
	}
	ms := -1
	if block >= 0 {
		ms = int((block + time.Millisecond - 1) / time.Millisecond)
	}
	return waited(call(unix.SYS_EPOLL_PWAIT, uintptr(l.epfd), events, uintptr(len(l.events)), uintptr(ms), 0, 0))
}

func waited(n uintptr, errno unix.Errno) (int, error) {
	if errno != 0 {
		return 0, errno
	}
	return int(n), nil
}

type signalSource struct {
	loop *Loop
	ch   chan os.Signal
	stop chan struct{}
	done chan struct{}
}

func (l *Loop) AddSignals(handler func(os.Signal) error, sigs ...os.Signal) error {
	if l.closed {
		return ErrClosed
	}
	s := &signalSource{loop: l, ch: make(chan os.Signal, len(sigs)), stop: make(chan struct{}), done: make(chan struct{})}
	signal.Notify(s.ch, sigs...)
	go func() {
		defer close(s.done)
		for {
			select {
			case sig := <-s.ch:
				l.Hand("signal "+sig.String(), func() error { return handler(sig) })
			case <-s.stop:
				return
			}
		}
	}()
	l.signals = append(l.signals, s)
	return nil
}

func (s *signalSource) remove() {
	if i := slices.Index(s.loop.signals, s); i >= 0 {
		s.loop.signals = slices.Delete(s.loop.signals, i, i+1)
		signal.Stop(s.ch)
		close(s.stop)
		<-s.done
	}
}

func (l *Loop) Post(f func() error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.shut {
		return ErrClosed
	}
	wake := len(l.posted) == 0
	l.posted = append(l.posted, f)
	if !wake {
		return nil
	}
	one := [8]byte{1}
	if _, err := unix.Write(l.mailboxFD, one[:]); err != nil && !errors.Is(err, unix.EAGAIN) {
		l.posted[0] = nil
		l.posted = l.posted[:0]
		return fmt.Errorf("loop: wake mailbox fd %d: %w", l.mailboxFD, err)
	}
	return nil
}

func (l *Loop) Hand(what string, f func() error) {
	if err := l.Post(f); err != nil && !errors.Is(err, ErrClosed) {
		panic(fmt.Errorf("loop: hand %s back to the loop: %w", what, err))
	}
}

func (l *Loop) drainMailbox(Events) error {
	var buf [8]byte
	if _, err := unix.Read(l.mailboxFD, buf[:]); err != nil && !errors.Is(err, unix.EAGAIN) {
		return fmt.Errorf("loop: read mailbox: %w", err)
	}
	l.mu.Lock()
	l.received, l.posted = l.posted, l.received[:0]
	l.mu.Unlock()
	for i, f := range l.received {
		l.received[i] = nil
		if err := f(); err != nil {
			return err
		}
	}
	return nil
}

func (l *Loop) Idle(f func() error) {
	l.idle = append(l.idle, f)
}

func (l *Loop) runIdle() error {
	if l.stopped {
		return nil
	}
	l.running, l.idle = l.idle, l.running[:0]
	for i, f := range l.running {
		l.running[i] = nil
		if err := f(); err != nil {
			return err
		}
	}
	return nil
}

func (l *Loop) Compose(f func() error) {
	l.compose = append(l.compose, f)
}

func (l *Loop) Composing() bool {
	return len(l.compose) > 0
}

func (l *Loop) runCompose() error {
	if len(l.compose) == 0 || l.stopped {
		return nil
	}
	n, err := l.wait(0)
	if err != nil && !errors.Is(err, unix.EINTR) {
		return fmt.Errorf("loop: epoll_wait before composing: %w", err)
	}
	l.pending = l.events[:max(n, 0)]
	if err := l.dispatch(); err != nil {
		return err
	}
	if err := l.runIdle(); err != nil {
		return err
	}
	l.composed, l.compose = l.compose, l.composed[:0]
	for i, f := range l.composed {
		l.composed[i] = nil
		if err := f(); err != nil {
			return err
		}
	}
	return nil
}

func (l *Loop) BeforeWait(f func() error) {
	l.before = append(l.before, f)
}

func (l *Loop) BeforeIdle(f func() error) {
	l.flush = append(l.flush, f)
}

func (l *Loop) flushBeforeIdle() error {
	if len(l.idle) == 0 && len(l.compose) == 0 || l.stopped {
		return nil
	}
	for _, f := range l.flush {
		if err := f(); err != nil {
			return err
		}
	}
	return nil
}

func (l *Loop) Wakeups() int {
	return l.wakeups
}

func (l *Loop) Busy() time.Duration {
	return l.busy
}

func (l *Loop) Stop() {
	l.stopped = true
}

func (l *Loop) Run() error {
	if l.closed {
		return ErrClosed
	}
	l.stopped = false
	woke := Monotonic()
	defer func() { l.busy += Monotonic() - woke }()
	for !l.stopped {
		if err := l.flushBeforeIdle(); err != nil {
			return err
		}
		if err := l.runIdle(); err != nil {
			return err
		}
		if err := l.runCompose(); err != nil {
			return err
		}
		for _, f := range l.before {
			if err := f(); err != nil {
				return err
			}
		}
		if l.stopped {
			break
		}
		l.busy += Monotonic() - woke
		n, err := l.poll()
		woke = Monotonic()
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return fmt.Errorf("loop: epoll_wait: %w", err)
		}
		l.pending = l.events[:n]
		if err := l.dispatch(); err != nil {
			return err
		}
		fired, err := l.fireTimers()
		if n > 0 || fired {
			l.wakeups++
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (l *Loop) poll() (int, error) {
	if l.manual != nil {
		return l.pollManual()
	}
	block := time.Duration(-1)
	if len(l.idle) > 0 || len(l.compose) > 0 {
		block = 0
	} else if at, ok := l.nextDeadline(anyTimer); ok {
		block = max(at-Monotonic(), 0)
	}
	return l.wait(block)
}

func (l *Loop) runnable() bool {
	if len(l.idle) > 0 || len(l.compose) > 0 {
		return true
	}
	at, ok := l.nextDeadline(anyTimer)
	return ok && at <= l.manual.Now()
}

func (l *Loop) pollManual() (int, error) {
	n, err := l.wait(0)
	if n != 0 || err != nil || l.runnable() {
		return n, err
	}
	l.manual.block = -1
	if l.manual.dry != nil {
		l.manual.dry()
	}
	if l.stopped || l.runnable() {
		return 0, nil
	}
	return l.wait(l.manual.block)
}

func (l *Loop) dispatch() error {
	l.read = l.Now()
	for len(l.pending) > 0 && !l.stopped {
		ev := &l.pending[0]
		l.pending = l.pending[1:]
		s, ok := l.sources[tokenOf(ev)]
		if !ok {
			continue
		}
		if err := s.handler(Events(ev.Events)); err != nil {
			return err
		}
	}
	return nil
}

func (l *Loop) Close() error {
	if l.closed {
		return nil
	}
	l.mu.Lock()
	l.shut = true
	l.mu.Unlock()
	for len(l.signals) > 0 {
		l.signals[0].remove()
	}
	var errs []error
	for _, t := range slices.Clone(l.timers) {
		errs = append(errs, t.Remove())
	}
	for _, t := range slices.Sorted(maps.Keys(l.sources)) {
		errs = append(errs, l.remove(t))
	}
	l.closed = true
	if err := unix.Close(l.epfd); err != nil {
		errs = append(errs, fmt.Errorf("loop: close epoll fd %d: %w", l.epfd, err))
	}
	return errors.Join(errs...)
}
