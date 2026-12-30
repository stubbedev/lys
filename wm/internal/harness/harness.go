// Package harness boots the compositor on the headless backend for
// integration tests and drives real clients against it.
package harness

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/lib/wltest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xdisplay"
	"github.com/stubbedev/lys/ui/clienttest"
	"github.com/stubbedev/lys/ui/identity"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/gpu"
	"github.com/stubbedev/lys/wm/internal/ipc"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/render/soft"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/spawn"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/xwayland"
)

type Harness struct {
	t          testing.TB
	RuntimeDir string
	loop       *loop.Loop
	clock      *loop.Manual
	clockMode  clockMode
	skew       time.Duration
	goal       time.Duration
	advances   []advance
	composed   []chan<- struct{}
	display    *server.Display
	backend    *headless.Backend
	compositor *compositor.Compositor
	ipc        *ipc.Server
	ipcPath    string
	trace      *syncBuffer
	xwayland   *xwayland.Server
	spawner    *spawn.Spawner
	xlog       *syncBuffer
	done       chan error
	loopG      atomic.Uint64
	announced  int
	clients    []*Client
}

type clockMode int

const (
	clockFollowsWall clockMode = iota
	clockStepsFrames
	clockHeld
)

type advance struct {
	to      time.Duration
	reached chan struct{}
}

type setup struct {
	open      func(*loop.Loop, func(error)) (*headless.Backend, error)
	configure func(*compositor.Config)
	traced    bool
	xwayland  func(error)
	xIdle     time.Duration
	tray      xwayland.Tray
	beforeRun func(*headless.Backend, *compositor.Compositor) error
}

func Start(t *testing.T, modes ...backend.Mode) *Harness {
	t.Helper()
	return StartWith(t, func(*compositor.Config) {}, modes...)
}

func softBackend(l *loop.Loop, report func(error)) (*headless.Backend, error) {
	return headless.New(l, report), nil
}

func StartWith(t *testing.T, configure func(*compositor.Config), modes ...backend.Mode) *Harness {
	t.Helper()
	return start(t, setup{open: softBackend, configure: configure, traced: true}, modes...)
}

func withCursorPlanes(open func(*loop.Loop, func(error)) (*headless.Backend, error), size image.Point) func(*loop.Loop, func(error)) (*headless.Backend, error) {
	return func(l *loop.Loop, report func(error)) (*headless.Backend, error) {
		b, err := open(l, report)
		if err != nil {
			return nil, err
		}
		return b, b.SetCursorPlanes(size)
	}
}

func StartWithCursorPlanes(t *testing.T, size image.Point, configure func(*compositor.Config), modes ...backend.Mode) *Harness {
	t.Helper()
	return start(t, setup{open: withCursorPlanes(softBackend, size), configure: configure, traced: true}, modes...)
}

func StartInherited(t *testing.T, configure func(*compositor.Config), modes ...backend.Mode) *Harness {
	t.Helper()
	open := func(l *loop.Loop, report func(error)) (*headless.Backend, error) {
		b := headless.New(l, report)
		b.InheritFrames()
		return b, nil
	}
	return start(t, setup{open: open, configure: configure, traced: true}, modes...)
}

func StartUntraced(t *testing.T, modes ...backend.Mode) *Harness {
	t.Helper()
	return StartUntracedWith(t, func(*compositor.Config) {}, modes...)
}

func StartUntracedWith(t *testing.T, configure func(*compositor.Config), modes ...backend.Mode) *Harness {
	t.Helper()
	return start(t, setup{open: softBackend, configure: configure}, modes...)
}

type rendererTurn struct {
	sync.Mutex
	turn   chan struct{}
	holder testing.TB
}

var vulkanTurn = rendererTurn{turn: make(chan struct{}, 1)}

func (r *rendererTurn) hold(t testing.TB) {
	t.Helper()
	r.Lock()
	held := r.holder == t
	r.Unlock()
	if held {
		return
	}
	r.turn <- struct{}{}
	r.Lock()
	r.holder = t
	r.Unlock()
	t.Cleanup(func() {
		r.Lock()
		r.holder = nil
		r.Unlock()
		<-r.turn
	})
}

func vulkanBackend(l *loop.Loop, report func(error)) (*headless.Backend, error) {
	return headless.NewVulkan(l, report)
}

func StartVulkan(t *testing.T, configure func(*compositor.Config), modes ...backend.Mode) *Harness {
	t.Helper()
	vulkanTurn.hold(t)
	testenv.Vulkan(t)
	return start(t, setup{open: vulkanBackend, configure: configure, traced: true}, modes...)
}

func StartInheritedVulkan(t *testing.T, configure func(*compositor.Config), modes ...backend.Mode) *Harness {
	t.Helper()
	vulkanTurn.hold(t)
	testenv.Vulkan(t)
	return start(t, setup{open: inheritedVulkanBackend, configure: configure, traced: true}, modes...)
}

func inheritedVulkanBackend(l *loop.Loop, report func(error)) (*headless.Backend, error) {
	b, err := vulkanBackend(l, report)
	if err != nil {
		return nil, err
	}
	b.InheritFrames()
	return b, nil
}

func StartVulkanWithCursorPlanes(t *testing.T, size image.Point, configure func(*compositor.Config), modes ...backend.Mode) *Harness {
	t.Helper()
	vulkanTurn.hold(t)
	testenv.Vulkan(t)
	return start(t, setup{open: withCursorPlanes(vulkanBackend, size), configure: configure, traced: true}, modes...)
}

const XTransferTimeout = 2 * time.Second

const defaultSleepGrace = 7 * 24 * time.Hour

const defaultXIdleGrace = 7 * 24 * time.Hour

const (
	firstHarnessDisplay = 16
	harnessDisplays     = 16
)

var xwaylandStarts atomic.Int32

const uiClientPrefix = identity.Name + "-"

func StartXwayland(t *testing.T, report func(error), modes ...backend.Mode) *Harness {
	t.Helper()
	return StartXwaylandWith(t, func(*compositor.Config) {}, report, modes...)
}

func StartXwaylandWith(t *testing.T, configure func(*compositor.Config), report func(error), modes ...backend.Mode) *Harness {
	t.Helper()
	return startXwayland(t, setup{open: softBackend, configure: configure, traced: true, xwayland: report, xIdle: defaultXIdleGrace}, modes...)
}

func StartXwaylandTray(t *testing.T, tray xwayland.Tray, report func(error), modes ...backend.Mode) *Harness {
	t.Helper()
	return startXwayland(t, setup{open: softBackend, configure: func(*compositor.Config) {}, traced: true, xwayland: report, xIdle: defaultXIdleGrace, tray: tray}, modes...)
}

func startXwayland(t *testing.T, s setup, modes ...backend.Mode) *Harness {
	t.Helper()
	testenv.Require(t, xwayland.Path(os.Getenv))
	return start(t, s, modes...)
}

func xwaylandDisplay() int {
	return firstHarnessDisplay + int(xwaylandStarts.Add(1))%harnessDisplays
}

func start(t testing.TB, s setup, modes ...backend.Mode) *Harness {
	t.Helper()
	wltest.Headless(t)
	dir := testenv.SocketDir(t)
	h := &Harness{t: t, RuntimeDir: dir, trace: &syncBuffer{}, xlog: &syncBuffer{}, done: make(chan error, 1)}
	t.Cleanup(h.stop)
	var err error
	if h.loop, h.clock, err = loop.NewManual(loop.Monotonic()); err != nil {
		t.Fatalf("harness: %v", err)
	}
	h.clock.Follow(h.wall)
	h.clock.WhenDry(h.dry)
	h.loop.BeforeWait(func() error {
		h.tick()
		for _, c := range h.composed {
			close(c)
		}
		clear(h.composed)
		h.composed = h.composed[:0]
		return nil
	})
	opts := server.Options{Now: time.Now, RuntimeDir: dir, Report: func(err error) { t.Errorf("server reported: %v", err) }}
	if s.traced {
		opts.Trace = h.trace
	}
	if h.display, err = server.New(h.loop, opts); err != nil {
		t.Fatalf("harness: %v", err)
	}
	if h.backend, err = s.open(h.loop, testenv.Report(t)); err != nil {
		t.Fatalf("harness: %v", err)
	}
	for _, m := range modes {
		if _, err := h.backend.AddOutput(m); err != nil {
			t.Fatalf("harness: %v", err)
		}
	}
	if h.spawner, err = spawn.Start(); err != nil {
		t.Fatalf("harness: %v", err)
	}
	cfg := compositor.PlainConfig(testenv.Keymap(t), testenv.Font(t), func(err error) {
		if _, outcome := errors.AsType[compositor.Outcome](err); outcome {
			t.Logf("compositor reported: %v", err)
			return
		}
		t.Errorf("compositor reported: %v", err)
	})
	cfg.Hooks.Spawner = h.spawner
	cfg.Decor.BorderWidth = 0
	cfg.SleepGrace = defaultSleepGrace
	s.configure(&cfg)
	if h.compositor, err = compositor.New(h.loop, h.display, h.backend, cfg); err != nil {
		t.Fatalf("harness: %v", err)
	}
	socket, err := ipc.SocketPath(dir, h.display.Name())
	if err != nil {
		t.Fatalf("harness: %v", err)
	}
	h.ipcPath = socket
	if h.ipc, err = ipc.Listen(h.loop, socket, h.compositor, cfg.Report); err != nil {
		t.Fatalf("harness: %v", err)
	}
	h.ipc.OnWatch(h.compositor)
	h.compositor.OnIPCEvents(h.ipc)
	h.auditIPC()
	if s.xwayland != nil {
		opts := xwayland.Options{Binary: xwayland.Path(os.Getenv), Dir: dir, FirstDisplay: xwaylandDisplay(), Env: os.Environ(), Log: h.xlog, Report: s.xwayland, Listener: h.compositor, TransferTimeout: XTransferTimeout, IdleGrace: s.xIdle, Spawner: h.spawner, Tray: s.tray}
		if h.xwayland, err = xwayland.Listen(h.loop, h.display, opts); err != nil {
			t.Fatalf("harness: %v", err)
		}
		h.compositor.WatchSelection(h.xwayland.SelectionChanged)
		h.compositor.SetDropTarget(h.xwayland)
		h.compositor.WatchWorkArea(h.xwayland.WorkAreaChanged)
		if err := h.compositor.ScaleXwayland(h.xwayland.IsClient); err != nil {
			t.Fatalf("harness: %v", err)
		}
	}
	if s.beforeRun != nil {
		if err := s.beforeRun(h.backend, h.compositor); err != nil {
			t.Fatalf("harness: %v", err)
		}
	}
	go func() {
		h.loopG.Store(goroutineID())
		unpin := gpu.PinThread()
		err := h.loop.Run()
		unpin()
		h.done <- err
	}()
	return h
}

func (h *Harness) stop() {
	for _, c := range h.clients {
		c.kill()
	}
	if h.loop != nil && h.compositor != nil {
		if err := h.loop.Post(func() error {
			h.loop.Stop()
			return nil
		}); err == nil {
			if err := <-h.done; err != nil {
				h.t.Errorf("harness: compositor loop: %v", err)
			}
		}
	}
	var errs []error
	if h.xwayland != nil {
		errs = append(errs, h.xwayland.Close())
	}
	if h.ipc != nil {
		errs = append(errs, h.ipc.Close())
	}
	if h.display != nil {
		errs = append(errs, h.display.Close())
	}
	if h.compositor != nil {
		errs = append(errs, h.compositor.Close())
	}
	if h.spawner != nil {
		errs = append(errs, h.spawner.Close())
	}
	if h.backend != nil {
		errs = append(errs, testenv.CloseDriver(h.backend.Close))
	}
	if h.loop != nil {
		errs = append(errs, h.loop.Close())
	}
	if err := errors.Join(errs...); err != nil {
		h.t.Errorf("harness: teardown: %v", err)
	}
	if h.t.Failed() {
		h.t.Logf("compositor wire trace:\n%s", h.trace.String())
		if log := h.xlog.String(); log != "" {
			h.t.Logf("Xwayland output:\n%s", log)
		}
	}
}

func (h *Harness) wall() time.Duration {
	return loop.Monotonic() + h.skew
}

func (h *Harness) tick() {
	now := h.clock.Now()
	next, timed := h.clock.NextTimer()
	switch {
	case h.goal <= now:
		if !timed || next > now {
			h.release()
		}
	case timed && next <= h.goal:
		h.clock.Set(max(next, now))
	default:
		h.clock.Set(h.goal)
		h.skew = max(h.skew, h.goal-loop.Monotonic())
		h.release()
	}
}

func (h *Harness) dry() {
	for {
		h.tick()
		next, ok := h.clock.NextTimer()
		if ok && next <= h.clock.Now() {
			return
		}
		switch h.clockMode {
		case clockFollowsWall:
			if ok {
				h.clock.WaitAtMost(next - h.clock.Now())
			}
			return
		case clockHeld:
			return
		}
		frame, ok := h.clock.NextFrame()
		if !ok {
			return
		}
		h.goal = max(h.goal, frame)
	}
}

func (h *Harness) Freeze() {
	h.t.Helper()
	h.stopClock(clockStepsFrames)
}

func (h *Harness) Hold() time.Duration {
	h.t.Helper()
	return h.stopClock(clockHeld)
}

func (h *Harness) stopClock(m clockMode) time.Duration {
	h.t.Helper()
	var at time.Duration
	h.Do(func(*headless.Backend, *compositor.Compositor) error {
		h.clockMode = m
		h.clock.Follow(nil)
		at = h.clock.Now()
		return nil
	})
	return at
}

func (h *Harness) doHeld(f func(b *headless.Backend, c *compositor.Compositor, leap func(time.Duration)) error) {
	h.t.Helper()
	h.Do(func(b *headless.Backend, c *compositor.Compositor) error {
		if h.clockMode != clockHeld {
			return errors.New("harness: doHeld on a clock that is not held; Hold it first")
		}
		return f(b, c, func(d time.Duration) { h.clock.Set(h.clock.Now() + max(d, 0)) })
	})
}

func (h *Harness) release() {
	now := h.clock.Now()
	h.advances = slices.DeleteFunc(h.advances, func(a advance) bool {
		if a.to > now {
			return false
		}
		close(a.reached)
		return true
	})
}

func (h *Harness) Advance(d time.Duration) {
	h.t.Helper()
	h.advance(func(now time.Duration) (time.Duration, error) { return now + d, nil })
}

func (h *Harness) AdvanceTo(at time.Duration) {
	h.t.Helper()
	h.advance(func(now time.Duration) (time.Duration, error) {
		if at < now {
			return 0, fmt.Errorf("harness: advance to %v, which the clock passed at %v", at, now)
		}
		return at, nil
	})
}

func (h *Harness) advance(goal func(now time.Duration) (time.Duration, error)) {
	h.t.Helper()
	reached := make(chan struct{})
	hang := time.NewTimer(testenv.HangLimit)
	defer hang.Stop()
	var to time.Duration
	h.Do(func(*headless.Backend, *compositor.Compositor) error {
		var err error
		if to, err = goal(h.clock.Now()); err != nil {
			return err
		}
		h.goal = max(h.goal, to)
		h.advances = append(h.advances, advance{to: to, reached: reached})
		return nil
	})
	select {
	case <-reached:
	case <-hang.C:
		h.t.Fatalf("harness: the compositor loop did not reach %v on its clock within %v", to, testenv.HangLimit)
	case err := <-h.done:
		h.done <- err
		h.t.Fatalf("harness: compositor loop ended before reaching %v on its clock: %v", to, err)
	}
}

func (h *Harness) Now() time.Duration {
	h.t.Helper()
	var now time.Duration
	h.Do(func(*headless.Backend, *compositor.Compositor) error {
		now = h.loop.Now()
		return nil
	})
	return now
}

func (h *Harness) Ended() error {
	h.t.Helper()
	err := waittest.For(h.t, h.done, "the compositor loop to end")
	h.done <- nil
	return err
}

func (h *Harness) Do(f func(b *headless.Backend, c *compositor.Compositor) error) {
	h.t.Helper()
	if goroutineID() == h.loopG.Load() {
		panic("harness: Do called on the compositor loop, from inside a Do or Eventually function; it would wait on the loop it runs on forever")
	}
	started, result := make(chan struct{}), make(chan error, 1)
	hang := time.NewTimer(testenv.HangLimit)
	defer hang.Stop()
	if err := h.loop.Post(func() error {
		close(started)
		result <- f(h.backend, h.compositor)
		return nil
	}); err != nil {
		h.t.Fatalf("harness: post to the compositor loop: %v", err)
	}
	if err := h.awaitStart(started, hang.C); err != nil {
		h.t.Fatal(err)
	}
	if err := <-result; err != nil {
		h.t.Fatal(err)
	}
}

func (h *Harness) DoComposed(f func(b *headless.Backend, c *compositor.Compositor) error) {
	h.t.Helper()
	composed := make(chan struct{})
	hang := time.NewTimer(testenv.HangLimit)
	defer hang.Stop()
	h.Do(func(b *headless.Backend, c *compositor.Compositor) error {
		h.composed = append(h.composed, composed)
		return f(b, c)
	})
	select {
	case <-composed:
	case <-hang.C:
		h.t.Fatalf("harness: the compositor loop did not compose within %v", testenv.HangLimit)
	}
}

func (h *Harness) awaitStart(started <-chan struct{}, hang <-chan time.Time) error {
	select {
	case <-started:
		return nil
	default:
	}
	select {
	case <-started:
		return nil
	case <-hang:
		return fmt.Errorf("harness: the compositor loop did not start a Do within %v", testenv.HangLimit)
	case err := <-h.done:
		h.done <- err
		return fmt.Errorf("harness: compositor loop ended: %w", err)
	}
}

func (h *Harness) Eventually(what string, cond func(b *headless.Backend, c *compositor.Compositor) bool) {
	h.t.Helper()
	waittest.Until(h.t, h.onLoop(cond), what)
}

func (h *Harness) EventuallySlow(what string, cond func(b *headless.Backend, c *compositor.Compositor) bool) {
	h.t.Helper()
	waittest.UntilSlow(h.t, h.onLoop(cond), what)
}

func (h *Harness) onLoop(cond func(b *headless.Backend, c *compositor.Compositor) bool) func() bool {
	return func() bool {
		h.t.Helper()
		var ok bool
		h.Do(func(b *headless.Backend, c *compositor.Compositor) error {
			ok = cond(b, c)
			return nil
		})
		return ok
	}
}

func (h *Harness) Rendered(i int) *soft.Buffer {
	h.t.Helper()
	var o *headless.Output
	var before uint64
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		outputs := b.Outputs()
		if i >= len(outputs) {
			return fmt.Errorf("harness: no output %d of %d", i, len(outputs))
		}
		o, before = outputs[i], outputs[i].Frames()
		return o.ScheduleFrame()
	})
	h.stepHeldTo(func(*headless.Backend, *compositor.Compositor) bool { return o.Frames() > before })
	h.Eventually(fmt.Sprintf("a new frame on output %d", i), func(*headless.Backend, *compositor.Compositor) bool {
		return o.Frames() > before
	})
	return h.Snapshot(i)
}

func (h *Harness) stepHeldTo(done func(b *headless.Backend, c *compositor.Compositor) bool) {
	h.t.Helper()
	waittest.Until(h.t, func() bool {
		h.t.Helper()
		var next time.Duration
		var step bool
		h.Do(func(b *headless.Backend, c *compositor.Compositor) error {
			var err error
			next, step, err = h.heldStep(done(b, c))
			return err
		})
		if !step {
			return true
		}
		h.AdvanceTo(next)
		return false
	}, "frames on the held clock to finish")
}

func (h *Harness) heldStep(done bool) (time.Duration, bool, error) {
	switch {
	case h.clockMode != clockHeld || done:
		return 0, false, nil
	case h.loop.Composing():
		return h.clock.Now(), true, nil
	}
	next, ok := h.clock.NextFrame()
	if !ok {
		return 0, false, errors.New("harness: waiting for a frame on a held clock with no frame timer armed")
	}
	return max(next, h.clock.Now()), true, nil
}

func (h *Harness) Snapshot(i int) *soft.Buffer {
	h.t.Helper()
	var snap *soft.Buffer
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		outputs := b.Outputs()
		if i >= len(outputs) {
			return fmt.Errorf("harness: no output %d of %d", i, len(outputs))
		}
		var err error
		snap, err = outputs[i].Snapshot()
		return err
	})
	return snap
}

func (h *Harness) Socket() string {
	return filepath.Join(h.RuntimeDir, h.display.Name())
}

func (h *Harness) Wakeups() int {
	h.t.Helper()
	var n int
	h.Do(func(*headless.Backend, *compositor.Compositor) error {
		n = h.loop.Wakeups()
		return nil
	})
	return n
}

func (h *Harness) Busy() time.Duration {
	h.t.Helper()
	var d time.Duration
	h.Do(func(*headless.Backend, *compositor.Compositor) error {
		d = h.loop.Busy()
		return nil
	})
	return d
}

func (h *Harness) IPCSocket() string {
	return h.ipcPath
}

func (h *Harness) Trace() string {
	return h.trace.String()
}

type Client struct {
	cmd    *exec.Cmd
	output syncBuffer
	exited chan error
}

func (h *Harness) Run(binary string, args ...string) *Client {
	h.t.Helper()
	return h.RunOn(h.RuntimeDir, h.display.Name(), binary, args...)
}

func (h *Harness) xSocket() string {
	return filepath.Join(h.RuntimeDir, xdisplay.SocketDirName, h.xwayland.Display().SocketName())
}

func (h *Harness) RunX(binary string, args ...string) *Client {
	h.t.Helper()
	return h.run(h.RuntimeDir, h.display.Name(), []string{xdisplay.Env + "=" + h.xSocket()}, binary, args...)
}

func (h *Harness) RunOn(runtimeDir, display, binary string, args ...string) *Client {
	h.t.Helper()
	return h.run(runtimeDir, display, nil, binary, args...)
}

func (h *Harness) run(runtimeDir, display string, env []string, binary string, args ...string) *Client {
	h.t.Helper()
	cmd := exec.CommandContext(context.Background(), h.binary(binary), args...)
	socket, err := ipc.SocketPath(runtimeDir, display)
	if err != nil {
		h.t.Fatalf("harness: %v", err)
	}
	cmd.Env = append(append(os.Environ(), xdg.RuntimeDirEnv+"="+runtimeDir, wldisplay.Env+"="+display, wmipc.SocketEnv+"="+socket), env...)
	c := &Client{cmd: cmd, exited: make(chan error, 1)}
	cmd.Stdout, cmd.Stderr = &c.output, &c.output
	if err := cmd.Start(); err != nil {
		h.t.Fatalf("harness: start %s: %v", binary, err)
	}
	go func() { c.exited <- cmd.Wait() }()
	h.t.Cleanup(func() {
		if h.t.Failed() {
			h.t.Logf("harness: %s printed:\n%s", filepath.Base(cmd.Path), c.output.String())
		}
	})
	h.clients = append(h.clients, c)
	return c
}

func (h *Harness) binary(name string) string {
	h.t.Helper()
	if !strings.HasPrefix(name, uiClientPrefix) {
		return testenv.Require(h.t, name)
	}
	path, err := clienttest.Path(name)
	if err != nil {
		h.t.Fatalf("harness: %v", err)
	}
	return path
}

func (c *Client) Output() string {
	return c.output.String()
}

func (c *Client) Wait(t *testing.T) string {
	t.Helper()
	err := waittest.ForSlow(t, c.exited, filepath.Base(c.cmd.Path)+" to exit")
	c.exited <- err
	if err != nil {
		t.Fatalf("harness: %s failed: %v\n%s", filepath.Base(c.cmd.Path), err, c.output.String())
	}
	return c.output.String()
}

func (c *Client) Expect(t *testing.T, text string) string {
	t.Helper()
	var printed string
	waittest.UntilSlow(t, func() bool {
		t.Helper()
		out := c.output.String()
		if i := strings.Index(out, text); i >= 0 {
			printed = out[i:]
			return true
		}
		select {
		case err := <-c.exited:
			c.exited <- err
			t.Fatalf("harness: %s exited (%v) before printing %q:\n%s", filepath.Base(c.cmd.Path), err, text, out)
		default:
		}
		return false
	}, fmt.Sprintf("%s to print %q", filepath.Base(c.cmd.Path), text))
	return printed
}

func (c *Client) kill() {
	select {
	case err := <-c.exited:
		c.exited <- err
	default:
		_ = c.cmd.Process.Kill()
		c.exited <- <-c.exited
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (h *Harness) auditIPC() {
	said := false
	h.compositor.OnStateChange(func() {
		said = true
		h.announced++
		h.ipc.Changed()
	})
	seen := ipc.NewFollower(h.compositor)
	seen.CatchUp()
	h.loop.BeforeWait(func() error {
		if events := seen.AppendChanges(nil); len(events) > 0 && !said {
			h.t.Errorf("harness: the compositor changed what IPC watchers see without saying so: %#v", events)
		}
		said = false
		return nil
	})
}

func goroutineID() uint64 {
	var buf [32]byte
	n := runtime.Stack(buf[:], false)
	var id uint64
	for _, b := range bytes.TrimPrefix(buf[:n], []byte("goroutine ")) {
		if b < '0' || b > '9' {
			break
		}
		id = id*10 + uint64(b-'0')
	}
	return id
}
