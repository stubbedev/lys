package daemon

import (
	"context"
	"crypto/rand"
	"fmt"
	"image"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/drm"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/vtconsole/vtconsoletest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/splash/internal/key"
	"github.com/stubbedev/lys/splash/internal/kms"
	"github.com/stubbedev/lys/splash/internal/protocol"
	"github.com/stubbedev/lys/splash/internal/server"
	"github.com/stubbedev/lys/splash/internal/theme"
)

type fakeScreen struct {
	frame    kms.Frame
	scale    int
	mu       sync.Mutex
	presents []image.Rectangle
	keep     bool
	shown    []byte
	vblank   bool
	flipping bool
	pending  bool
	flying   []byte
}

func newScreen(size image.Point) *fakeScreen {
	return &fakeScreen{frame: kms.Frame{Pix: make([]byte, size.X*size.Y*4), Stride: size.X * 4, Size: size}, scale: 1}
}

func (s *fakeScreen) Name() string     { return "Virtual-1" }
func (s *fakeScreen) Frame() kms.Frame { return s.frame }
func (s *fakeScreen) Scale() int       { return s.scale }

func (s *fakeScreen) Present(d kms.Damage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var bounds image.Rectangle
	for _, r := range d.Rects() {
		bounds = bounds.Union(r)
	}
	s.presents = append(s.presents, bounds)
	if !s.vblank {
		s.show(s.frame.Pix)
		return nil
	}
	s.pending = true
	if !s.flipping {
		s.flip()
	}
	return nil
}

func (s *fakeScreen) Shown() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.flipping && !s.pending
}

func (s *fakeScreen) flip() {
	s.flying = append(s.flying[:0], s.frame.Pix...)
	s.flipping, s.pending = true, false
}

func (s *fakeScreen) landed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.flipping {
		return
	}
	s.flipping = false
	s.show(s.flying)
	if s.pending {
		s.flip()
	}
}

func (s *fakeScreen) show(pix []byte) {
	if s.keep {
		s.shown = append(s.shown[:0], pix...)
	}
}

func (s *fakeScreen) picture() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.shown)
}

type fakeDisplay struct {
	mu          sync.Mutex
	screens     []Screen
	closed      bool
	retained    bool
	deactivated bool
	closeErr    error
	onDeactive  func()
	events      chan kms.Event
	removed     atomic.Int32
	vblank      bool
	vblanks     atomic.Int32
	awaiting    bool
	looks       atomic.Int32
}

func (d *fakeDisplay) Events() <-chan kms.Event { return d.events }

func (d *fakeDisplay) Handle(kms.Event) (bool, error) {
	if d.vblank {
		for _, s := range d.Screens() {
			s.(*fakeScreen).landed()
		}
		d.vblanks.Add(1)
		return false, nil
	}
	d.removed.Add(1)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.screens = nil
	return true, nil
}

func (d *fakeDisplay) Screens() []Screen {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.screens
}

func (d *fakeDisplay) LookForMonitor() { d.looks.Add(1) }

func (d *fakeDisplay) AwaitingNative() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.awaiting
}

func (d *fakeDisplay) await(native bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.awaiting = native
}

func (d *fakeDisplay) Deactivate() error {
	if d.onDeactive != nil {
		d.onDeactive()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.deactivated = true
	return nil
}

func (d *fakeDisplay) Reactivate() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.deactivated = false
	return nil
}

func (d *fakeDisplay) Close() error { return d.close(false) }

func (d *fakeDisplay) CloseRetained() error { return d.close(true) }

func (d *fakeDisplay) close(retained bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed, d.retained = true, retained
	return d.closeErr
}

type fakeVT struct {
	input     chan []byte
	reading   chan struct{}
	mu        sync.Mutex
	graphics  bool
	restored  string
	reclaims  int
	caps      bool
	capsReads int
	out       strings.Builder
	takeOver  func() error
}

func newVT() *fakeVT {
	return &fakeVT{input: make(chan []byte), reading: make(chan struct{}, 1)}
}

func (v *fakeVT) Read(b []byte) (int, error) {
	select {
	case v.reading <- struct{}{}:
	default:
	}
	in, ok := <-v.input
	if !ok {
		return 0, os.ErrClosed
	}
	return copy(b, in), nil
}

func (v *fakeVT) Write(b []byte) (int, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.out.Write(b)
}

func (v *fakeVT) Rows() (int, error) { return 3, nil }

func (v *fakeVT) Reclaim() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.reclaims++
	v.graphics = false
	return nil
}

func (v *fakeVT) CapsLock() (bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.capsReads++
	return v.caps, nil
}

func (v *fakeVT) setCaps(on bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.caps = on
}

func (v *fakeVT) reads() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.capsReads
}

func (v *fakeVT) reclaimed() (int, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.reclaims, v.graphics
}

func (v *fakeVT) Graphics() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.graphics = true
	return nil
}

func (v *fakeVT) Text() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.graphics = false
	return nil
}

func (v *fakeVT) TakeOverConsole() error { return v.takeOver() }

func (v *fakeVT) release(how string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.restored == "" {
		v.restored = how
		close(v.input)
	}
	return nil
}

func (v *fakeVT) Restore() error { return v.release("restore") }
func (v *fakeVT) Leave() error   { return v.release("leave") }

func (v *fakeVT) how() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.restored
}

type run struct {
	socket   string
	display  *fakeDisplay
	vt       *fakeVT
	cancel   context.CancelFunc
	done     chan error
	roots    chan string
	duration string
	console  *fakeConsole
	d        *daemon
	frames   *lastFrames
	unbinds  atomic.Int32
}

// EndDeferral finds a console that took over at boot.
func (*run) EndDeferral(func() error, func(time.Duration) <-chan time.Time) error { return nil }

func (r *run) UnbindFramebuffer() ([]string, error) {
	if r.unbinds.Add(1) > 1 {
		return nil, nil
	}
	return []string{"vtcon1"}, nil
}

func keepNoFrame(splashframe.LastFrame) error { return nil }

func forgetNoFrame() error { return nil }

type lastFrames struct {
	mu        sync.Mutex
	saved     []splashframe.LastFrame
	forgotten int
}

func (l *lastFrames) save(f splashframe.LastFrame) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.saved = append(l.saved, f)
	return nil
}

func (l *lastFrames) forget() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.forgotten++
	return nil
}

func (l *lastFrames) state() ([]splashframe.LastFrame, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.saved), l.forgotten
}

// vtSettled returns once what the loop has handled so far has reached the VT.
func (r *run) vtSettled(t *testing.T) {
	t.Helper()
	r.call(t, protocol.Ping{}, protocol.Ack{})
	if r.vt == nil {
		return
	}
	reached := make(chan struct{})
	r.d.term.vtq.do(func(Terminal) error {
		close(reached)
		return nil
	})
	waittest.For(t, reached, "the VT queue to get there")
}

func listen(t *testing.T, socket string) *server.Server {
	t.Helper()
	srv, err := server.Listen(socket, uint32(os.Getuid()), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

type setup struct {
	mode      Mode
	noVT      bool
	screens   int
	size      image.Point
	chroot    func(string) error
	duration  string
	save      func(string, time.Duration) error
	log       *slog.Logger
	loadBoot  func(string) (time.Duration, error)
	loadTheme func(string) (theme.Theme, error)
	keymap    func() (string, error)
	theme     *theme.Theme
	clock     Clock
	keep      bool
	scale     int
	bgrt      *splashframe.BGRT
	vblank    bool
	// deferred is a kernel whose framebuffer console takes over the VTs with
	// takeOver, nil for one where it did at boot.
	deferred *vtconsoletest.Kernel
	takeOver func() error
}

type laterClock struct {
	SystemClock
	mu    sync.Mutex
	ahead time.Duration
}

func (c *laterClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Add(c.ahead)
}

func (c *laterClock) skip(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ahead += d
}

func stillTheme() *theme.Theme {
	th := theme.Default()
	th.ReducedMotion = true
	return &th
}

func saveUnsynced(path string, d time.Duration) error {
	return os.WriteFile(path, encodeBootDuration(d), 0o600)
}

func start(t *testing.T, s setup) *run {
	t.Helper()
	r := &run{socket: "@lys-splash-daemon-test-" + rand.Text(), display: &fakeDisplay{events: make(chan kms.Event, 1), vblank: s.vblank}, done: make(chan error, 1), roots: make(chan string, 4), duration: s.duration, console: newConsole(), frames: &lastFrames{}}
	if r.duration == "" {
		r.duration = filepath.Join(t.TempDir(), "boot-duration")
	}
	size := s.size
	if size == (image.Point{}) {
		size = image.Pt(320, 240)
	}
	for range s.screens {
		screen := newScreen(size)
		screen.keep, screen.vblank = s.keep, s.vblank
		if s.scale != 0 {
			screen.scale = s.scale
		}
		r.display.screens = append(r.display.screens, screen)
	}
	var vt Terminal
	if !s.noVT {
		r.vt = newVT()
		vt = r.vt
	}
	chroot := s.chroot
	if chroot == nil {
		chroot = func(dir string) error {
			r.roots <- dir
			return nil
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	r.cancel = cancel
	log := s.log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	save := s.save
	if save == nil {
		save = saveUnsynced
	}
	load := s.loadBoot
	if load == nil {
		load = LoadBootDuration
	}
	loadTheme := s.loadTheme
	if loadTheme == nil {
		loadTheme = func(string) (theme.Theme, error) { return theme.Default(), nil }
	}
	keymap := s.keymap
	if keymap == nil {
		keymap = func() (string, error) { return "", nil }
	}
	th := theme.Default()
	if s.theme != nil {
		th = *s.theme
	}
	clock := s.clock
	if clock == nil {
		clock = SystemClock{}
	}
	var consoles VTConsoles = r
	if s.deferred != nil {
		consoles = s.deferred
		r.vt.takeOver = s.takeOver
	}
	started := make(chan *daemon, 1)
	cfg := Config{started: func(d *daemon) { started <- d }, BGRT: s.bgrt, LoadKeymap: keymap, Mode: s.mode, Server: listen(t, r.socket), Chroot: chroot, BootDuration: r.duration, LoadBootDuration: load, SaveBootDuration: save, LoadTheme: loadTheme, RasterizeLogo: theme.RasterizeLogo, SaveLastFrame: r.frames.save, ForgetLastFrame: r.frames.forget, VTConsoles: consoles, Clock: clock, Log: log}
	go func() {
		r.done <- Run(ctx, cfg, th, Devices{Display: r.display, VT: vt, Console: r.console})
	}()
	r.d = <-started
	t.Cleanup(func() {
		cancel()
		waittest.For(t, r.done, "Run to return after its context ended")
	})
	dialListening(t, r.socket).Close()
	return r
}

func dialListening(t *testing.T, socket string) net.Conn {
	t.Helper()
	var c net.Conn
	waittest.Until(t, func() bool {
		var err error
		c, err = net.Dial("unix", socket)
		return err == nil
	}, "the daemon to listen on "+socket)
	return c
}

func (r *run) typeKeys(s string) {
	<-r.vt.reading
	r.vt.input <- []byte(s)
	<-r.vt.reading
	r.vt.reading <- struct{}{}
}

func (r *run) dial(t *testing.T) net.Conn {
	t.Helper()
	c, err := net.Dial("unix", r.socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	if err := c.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return c
}

func (r *run) send(t *testing.T, c net.Conn, reqs ...protocol.Request) {
	t.Helper()
	var wire []byte
	for _, req := range reqs {
		var err error
		if wire, err = protocol.AppendRequest(wire, req); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.Write(wire); err != nil {
		t.Fatal(err)
	}
}

func expect(t *testing.T, c net.Conn, want protocol.Response) {
	t.Helper()
	got, err := protocol.ReadResponse(c)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("response %#v, want %#v", got, want)
	}
}

func (r *run) call(t *testing.T, req protocol.Request, want protocol.Response) {
	t.Helper()
	c := r.dial(t)
	r.send(t, c, req)
	expect(t, c, want)
}

func (r *run) finished(t *testing.T) error {
	t.Helper()
	err := waittest.For(t, r.done, "Run to return")
	r.done <- err
	return err
}

func TestPingAndHasActiveVT(t *testing.T) {
	t.Parallel()
	r := start(t, setup{screens: 1})
	r.call(t, protocol.Ping{}, protocol.Ack{})
	r.call(t, protocol.HasActiveVT{}, protocol.Ack{})
	noVT := start(t, setup{noVT: true})
	noVT.call(t, protocol.HasActiveVT{}, protocol.Nak{})
}

func TestPasswordTypedThenCached(t *testing.T) {
	t.Parallel()
	r := start(t, setup{screens: 1})
	c := r.dial(t)
	r.send(t, c, protocol.Password{Prompt: "Disk:"}, protocol.Ping{})
	expect(t, c, protocol.Ack{})
	r.typeKeys("hunter2\r")
	expect(t, c, protocol.Answer{Data: []byte("hunter2")})
	r.call(t, protocol.CachedPassword{}, protocol.MultipleAnswers{Answers: [][]byte{[]byte("hunter2")}})
}

func TestNoKeyboardMeansNoAnswer(t *testing.T) {
	t.Parallel()
	r := start(t, setup{noVT: true, screens: 1})
	r.call(t, protocol.Password{Prompt: "Disk:"}, protocol.NoAnswer{})
	r.call(t, protocol.Question{Prompt: "Go?"}, protocol.NoAnswer{})
	r.call(t, protocol.WatchKeystroke{}, protocol.NoAnswer{})
}

func TestDeactivateDropsKeys(t *testing.T) {
	t.Parallel()
	r := start(t, setup{screens: 1})
	c := r.dial(t)
	r.send(t, c, protocol.Password{Prompt: "Disk:"}, protocol.Deactivate{})
	expect(t, c, protocol.Ack{})
	r.typeKeys("lost\r")
	r.call(t, protocol.Reactivate{}, protocol.Ack{})
	r.typeKeys("kept\r")
	expect(t, c, protocol.Answer{Data: []byte("kept")})
	r.display.mu.Lock()
	defer r.display.mu.Unlock()
	if r.display.deactivated {
		t.Error("the display is still deactivated")
	}
}

func TestMessageRedrawsOnlyItsLine(t *testing.T) {
	t.Parallel()
	r := start(t, setup{screens: 1, theme: stillTheme()})
	r.call(t, protocol.PauseProgress{}, protocol.Ack{})
	s := r.display.screens[0].(*fakeScreen)
	s.mu.Lock()
	before := len(s.presents)
	first := s.presents[0]
	s.mu.Unlock()
	if first != (image.Rectangle{Max: image.Pt(320, 240)}) {
		t.Errorf("the first frame presented %v, want all of it", first)
	}
	r.call(t, protocol.ShowMessage{Text: "Unlocking"}, protocol.Ack{})
	s.mu.Lock()
	presents := slices.Clone(s.presents)
	s.mu.Unlock()
	if len(presents) != before+1 {
		t.Fatalf("%d presents after the message, want one more than %d", len(presents), before)
	}
	if last := presents[len(presents)-1]; last.Dy() >= 240 || last.Empty() {
		t.Errorf("the message presented %v, want its line only", last)
	}
	r.vtSettled(t)
	r.vt.mu.Lock()
	defer r.vt.mu.Unlock()
	if !r.vt.graphics {
		t.Error("the VT is not in graphics mode under a graphical splash")
	}
}

func TestTextFallback(t *testing.T) {
	t.Parallel()
	r := start(t, setup{})
	r.call(t, protocol.ShowMessage{Text: "Starting"}, protocol.Ack{})
	c := r.dial(t)
	r.send(t, c, protocol.Password{Prompt: "Disk:"}, protocol.Ping{})
	expect(t, c, protocol.Ack{})
	r.typeKeys("pw\r")
	expect(t, c, protocol.Answer{Data: []byte("pw")})
	r.vtSettled(t)
	r.vt.mu.Lock()
	out := r.vt.out.String()
	r.vt.mu.Unlock()
	if !strings.Contains(out, "Starting\r\n") || !strings.Contains(out, "Disk: ") || strings.Contains(out, "pw") {
		t.Errorf("the text splash wrote %q", out)
	}
}

func TestTheVTStaysInGraphicsUntilTheNativeDriversCardReplacesTheFirmwares(t *testing.T) {
	t.Parallel()
	r := start(t, setup{screens: 1})
	r.call(t, protocol.ShowMessage{Text: "Starting"}, protocol.Ack{})
	r.vtSettled(t)
	if _, graphics := r.vt.reclaimed(); !graphics {
		t.Fatal("the VT is in text with a screen to draw on")
	}
	r.display.await(true)
	r.display.events <- kms.Event{}
	r.awaitRemovals(t, 1)
	r.vtSettled(t)
	r.vt.mu.Lock()
	out := r.vt.out.String()
	r.vt.mu.Unlock()
	if _, graphics := r.vt.reclaimed(); !graphics || out != "" {
		t.Errorf("awaiting the native driver's card: graphics %v and the VT got %q, want graphics and nothing written", graphics, out)
	}
	r.display.await(false)
	r.display.events <- kms.Event{}
	r.awaitRemovals(t, 2)
	r.vtSettled(t)
	r.vt.mu.Lock()
	out = r.vt.out.String()
	r.vt.mu.Unlock()
	if _, graphics := r.vt.reclaimed(); graphics || !strings.Contains(out, "Starting") {
		t.Errorf("once no native card came: graphics %v and the VT got %q, want the text splash", graphics, out)
	}
}

func TestNewRoot(t *testing.T) {
	t.Parallel()
	r := start(t, setup{screens: 1})
	r.call(t, protocol.NewRoot{Dir: "/sysroot"}, protocol.Ack{})
	if got := <-r.roots; got != "/sysroot" {
		t.Errorf("switched into %q", got)
	}
	failing := start(t, setup{screens: 1, chroot: func(string) error { return os.ErrPermission }})
	failing.call(t, protocol.NewRoot{Dir: "/sysroot"}, protocol.Nak{})
}

func TestQuitPaths(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		mode    Mode
		quit    *protocol.Quit
		screens int
		retain  bool
		vt      string
		console string
	}{
		{"quit", Boot, &protocol.Quit{}, 1, false, "restore", "restore"},
		{"quit retaining", Boot, &protocol.Quit{Retain: true}, 1, true, "leave", "leave"},
		{"quit retaining in text", Boot, &protocol.Quit{Retain: true}, 0, true, "restore", "leave"},
		{"SIGTERM at boot", Boot, nil, 1, false, "restore", "restore"},
		{"SIGTERM at reboot", Reboot, nil, 1, true, "leave", "leave"},
		{"SIGTERM at shutdown", Shutdown, nil, 1, true, "leave", "leave"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := start(t, setup{mode: tc.mode, screens: tc.screens})
			pending := r.dial(t)
			r.send(t, pending, protocol.Password{Prompt: "Disk:"}, protocol.Ping{})
			expect(t, pending, protocol.Ack{})
			if tc.quit != nil {
				r.call(t, *tc.quit, protocol.Ack{})
			} else {
				r.cancel()
			}
			if err := r.finished(t); err != nil {
				t.Fatal(err)
			}
			expect(t, pending, protocol.NoAnswer{})
			if !r.display.closed || r.display.retained != tc.retain {
				t.Errorf("display closed %v retained %v, want retained %v", r.display.closed, r.display.retained, tc.retain)
			}
			if got := r.vt.how(); got != tc.vt {
				t.Errorf("the VT was given back by %q, want %q", got, tc.vt)
			}
			if got, _ := r.console.released(); got != tc.console {
				t.Errorf("the console was given back by %q, want %q", got, tc.console)
			}
			if _, err := net.Dial("unix", r.socket); err == nil {
				t.Error("the socket still listens after the quit")
			}
		})
	}
}

func TestQuitWithoutCloseFB(t *testing.T) {
	t.Parallel()
	r := start(t, setup{screens: 1})
	r.display.mu.Lock()
	r.display.closeErr = fmt.Errorf("kms: release: %w", drm.ErrNoCloseFB)
	r.display.mu.Unlock()
	r.call(t, protocol.Quit{Retain: true}, protocol.Ack{})
	if err := r.finished(t); err != nil {
		t.Errorf("a kernel without CLOSEFB failed the quit: %v", err)
	}
}

func TestPanicRestoresTheVT(t *testing.T) {
	t.Parallel()
	display := &fakeDisplay{onDeactive: func() { panic("handler bug") }}
	display.screens = []Screen{newScreen(image.Pt(64, 64))}
	vt := newVT()
	socket := "@lys-splash-daemon-test-" + rand.Text()
	cfg := Config{Server: listen(t, socket), Chroot: func(string) error { return nil }, LoadBootDuration: LoadBootDuration, LoadKeymap: func() (string, error) { return "", nil }, RasterizeLogo: theme.RasterizeLogo, SaveLastFrame: keepNoFrame, ForgetLastFrame: forgetNoFrame, Clock: SystemClock{}, Log: slog.New(slog.DiscardHandler)}
	panicked := make(chan any, 1)
	go func() {
		defer func() { panicked <- recover() }()
		_ = Run(t.Context(), cfg, theme.Default(), Devices{Display: display, VT: vt})
	}()
	c := dialListening(t, socket)
	defer c.Close()
	wire, _ := protocol.AppendRequest(nil, protocol.Deactivate{})
	if _, err := c.Write(wire); err != nil {
		t.Fatal(err)
	}
	if waittest.For(t, panicked, "the panic to surface") == nil {
		t.Fatal("Run returned without the panic")
	}
	if vt.how() != "restore" || !display.closed || display.retained {
		t.Errorf("after a panic: VT %q, display closed %v retained %v", vt.how(), display.closed, display.retained)
	}
}

func TestNeedsReexec(t *testing.T) {
	t.Parallel()
	tests := []struct {
		mode               Mode
		argv0              string
		initrd             bool
		closeBeforeRemoval bool
		want               bool
	}{
		{Boot, "/bin/lys-splash", true, false, true},
		{Boot, "@/bin/lys-splash", true, false, false},
		{Boot, "/bin/lys-splash", false, false, false},
		{Updates, "/bin/lys-splash", true, false, false},
		{Shutdown, "/bin/lys-splash", false, false, true},
		{Reboot, "/bin/lys-splash", false, false, true},
		{Kexec, "/bin/lys-splash", true, false, true},
		{Reboot, "@/bin/lys-splash", false, false, false},
		{Boot, "/bin/lys-splash", true, true, true},
		{Shutdown, "/bin/lys-splash", false, true, false},
		{Reboot, "/bin/lys-splash", false, true, false},
		{Kexec, "/bin/lys-splash", false, true, false},
	}
	for _, tc := range tests {
		if got := NeedsReexec(tc.mode, tc.argv0, tc.initrd, tc.closeBeforeRemoval); got != tc.want {
			t.Errorf("NeedsReexec(%v, %q, %v, %v) = %v", tc.mode, tc.argv0, tc.initrd, tc.closeBeforeRemoval, got)
		}
	}
}

func TestParseMode(t *testing.T) {
	t.Parallel()
	for _, m := range []Mode{Boot, Shutdown, Reboot, Kexec, Updates} {
		if got, err := ParseMode(m.String()); err != nil || got != m {
			t.Errorf("ParseMode(%q) = %v, %v", m, got, err)
		}
	}
	if _, err := ParseMode("suspend"); err == nil {
		t.Error("an unknown mode parsed")
	}
}

func TestTheVTIsReclaimedOnceTheRootIsWritableAndOnReactivate(t *testing.T) {
	t.Parallel()
	r := start(t, setup{screens: 1})
	r.call(t, protocol.SystemInitialized{}, protocol.Ack{})
	r.vtSettled(t)
	if n, graphics := r.vt.reclaimed(); n != 1 || !graphics {
		t.Errorf("after the root became writable the VT was reclaimed %d times, graphics %v; want once, in graphics", n, graphics)
	}
	r.call(t, protocol.Deactivate{}, protocol.Ack{})
	r.call(t, protocol.Reactivate{}, protocol.Ack{})
	r.vtSettled(t)
	if n, graphics := r.vt.reclaimed(); n != 2 || !graphics {
		t.Errorf("after reactivate the VT was reclaimed %d times, graphics %v; want twice, in graphics", n, graphics)
	}
}

func TestTypedKeysAreZeroed(t *testing.T) {
	t.Parallel()
	for _, inactive := range []bool{false, true} {
		d := &daemon{inactive: inactive, display: &fakeDisplay{}}
		keys := []key.Key{{Kind: key.Char, Rune: 's'}, {Kind: key.Enter}}
		if err := d.typed(keys); err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(keys, func(k key.Key) bool { return k != key.Key{} }) {
			t.Errorf("inactive %v: the keys typed are left in memory: %v", inactive, keys)
		}
	}
}

func (r *run) presents() int {
	screen := r.display.screens[0].(*fakeScreen)
	screen.mu.Lock()
	defer screen.mu.Unlock()
	return len(screen.presents)
}

func (r *run) presentsAfter(t *testing.T, from int) {
	t.Helper()
	waittest.Until(t, func() bool { return r.presents() > from }, fmt.Sprintf("the screen to present past %d presents", from))
}

func (r *run) advances(t *testing.T) {
	t.Helper()
	r.presentsAfter(t, r.presents())
}

const (
	turn        = theme.Frames * FrameInterval
	stillWindow = turn
)

func (r *run) holdsStill(t *testing.T, what string) {
	t.Helper()
	from := r.presents()
	time.Sleep(stillWindow)
	if got := r.presents(); got != from {
		t.Errorf("%s presented %d frames", what, got-from)
	}
}

func TestThrobberStopsWhileHiddenAndResumes(t *testing.T) {
	t.Parallel()
	r := start(t, setup{mode: Boot, screens: 1})
	r.advances(t)
	r.call(t, protocol.HideSplash{}, protocol.Ack{})
	r.holdsStill(t, "a hidden splash")
	r.call(t, protocol.ShowSplash{}, protocol.Ack{})
	r.advances(t)
}

func TestAPromptAnimatesAndTheThrobberResumes(t *testing.T) {
	t.Parallel()
	r := start(t, setup{mode: Boot, screens: 1, size: image.Pt(1280, 800)})
	r.advances(t)
	c := r.dial(t)
	r.send(t, c, protocol.Password{Prompt: "Disk:"}, protocol.Ping{})
	expect(t, c, protocol.Ack{})
	r.advances(t)
	r.typeKeys("hunter2\r")
	expect(t, c, protocol.Answer{Data: []byte("hunter2")})
	r.advances(t)
}

func TestAPromptHoldsStillWhileHiddenOrPaused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		halt, resume protocol.Request
	}{
		{"hidden", protocol.HideSplash{}, protocol.ShowSplash{}},
		{"paused", protocol.PauseProgress{}, protocol.ResumeProgress{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := start(t, setup{mode: Boot, screens: 1, theme: stillTheme()})
			c := r.dial(t)
			r.send(t, c, protocol.Password{Prompt: "Disk:"}, protocol.Ping{})
			expect(t, c, protocol.Ack{})
			r.advances(t)
			r.call(t, tc.halt, protocol.Ack{})
			r.holdsStill(t, "a "+tc.name+" prompt")
			r.call(t, tc.resume, protocol.Ack{})
			r.advances(t)
		})
	}
}

func TestAClientThatStopsReadingLeavesTheLoopRunning(t *testing.T) {
	t.Parallel()
	r := start(t, setup{screens: 1})
	stalled := r.dial(t)
	pings := make([]protocol.Request, 5000)
	for i := range pings {
		pings[i] = protocol.Ping{}
	}
	r.send(t, stalled, pings...)
	for range 50 {
		r.call(t, protocol.Ping{}, protocol.Ack{})
	}
	acks := 0
	for {
		if _, err := protocol.ReadResponse(stalled); err != nil {
			break
		}
		acks++
	}
	if acks >= len(pings) {
		t.Errorf("the client that stopped reading got all %d replies, want its connection dropped", acks)
	}
}

func TestAStalledDiskLeavesTheThrobberTurning(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	boots, themes := make(chan struct{}, 4), make(chan struct{}, 4)
	loadBoot := func(string) (time.Duration, error) {
		boots <- struct{}{}
		<-release
		return time.Minute, nil
	}
	loadTheme := func(string) (theme.Theme, error) {
		themes <- struct{}{}
		<-release
		return theme.Default(), nil
	}
	r := start(t, setup{mode: Boot, screens: 1, loadBoot: loadBoot, loadTheme: loadTheme})
	<-boots
	r.call(t, protocol.NewRoot{Dir: "/sysroot"}, protocol.Ack{})
	<-boots
	reloading := r.dial(t)
	r.send(t, reloading, protocol.Reload{})
	<-themes
	for range 3 {
		r.advances(t)
		r.call(t, protocol.Ping{}, protocol.Ack{})
	}
	close(release)
	expect(t, reloading, protocol.Ack{})
}

func TestReloadsDuringALoadShareTheNextOne(t *testing.T) {
	t.Parallel()
	entered, release := make(chan struct{}, 8), make(chan struct{}, 8)
	var loads atomic.Int32
	r := start(t, setup{screens: 1, loadTheme: func(string) (theme.Theme, error) {
		loads.Add(1)
		entered <- struct{}{}
		<-release
		return theme.Default(), nil
	}})
	first := r.dial(t)
	r.send(t, first, protocol.Reload{})
	<-entered
	later := make([]net.Conn, 3)
	for i := range later {
		later[i] = r.dial(t)
		r.send(t, later[i], protocol.Reload{})
		r.send(t, later[i], protocol.Ping{})
		expect(t, later[i], protocol.Ack{})
	}
	release <- struct{}{}
	expect(t, first, protocol.Ack{})
	<-entered
	release <- struct{}{}
	for _, c := range later {
		expect(t, c, protocol.Ack{})
	}
	if got := loads.Load(); got != 2 {
		t.Errorf("%d loads for four reloads, want one running and one more for those that came during it", got)
	}
}

type stoppedVT struct {
	*fakeVT
	entered chan struct{}
	release chan struct{}
	writes  atomic.Int32
	onLoop  atomic.Int32
	loop    atomic.Uint64
}

func (v *stoppedVT) Write(b []byte) (int, error) {
	v.writes.Add(1)
	if testbuild.GoroutineID() == v.loop.Load() {
		v.onLoop.Add(1)
	}
	select {
	case v.entered <- struct{}{}:
	default:
	}
	<-v.release
	return v.fakeVT.Write(b)
}

func TestAStoppedTerminalLeavesTheLoopRunning(t *testing.T) {
	v := &stoppedVT{fakeVT: newVT(), entered: make(chan struct{}, 1), release: make(chan struct{})}
	q := newVTQueue(v, slog.New(slog.DiscardHandler))
	v.loop.Store(testbuild.GoroutineID())
	if _, err := q.Write([]byte("first")); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, v.entered, "the queue to write")
	chunk := make([]byte, 4096)
	passes := 0
	for range 2 * maxPendingVTBytes / len(chunk) {
		if _, err := q.Write(chunk); err != nil {
			t.Fatal(err)
		}
		passes++
	}
	q.do(Terminal.Graphics)
	if want := 2 * maxPendingVTBytes / len(chunk); passes != want {
		t.Errorf("%d loop passes during the stall, want %d", passes, want)
	}
	if got := v.onLoop.Load(); got != 0 {
		t.Errorf("%d VT writes on the loop's goroutine", got)
	}
	if got := v.writes.Load(); got != 1 {
		t.Errorf("%d writes reached the stopped terminal, want the one blocked", got)
	}
	q.mu.Lock()
	pending := q.bytes
	q.mu.Unlock()
	if pending > maxPendingVTBytes {
		t.Errorf("%d bytes queued past the bound of %d", pending, maxPendingVTBytes)
	}
	close(v.release)
	q.drain(time.After(5 * time.Second))
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.graphics {
		t.Error("a mode change queued after dropped text was lost")
	}
	if !strings.HasPrefix(v.out.String(), "first") {
		t.Errorf("the VT got %q first", v.out.String()[:min(16, v.out.Len())])
	}
}

func TestAStoppedTerminalDoesNotHoldTheQuit(t *testing.T) {
	v := &stoppedVT{fakeVT: newVT(), entered: make(chan struct{}, 1), release: make(chan struct{})}
	defer close(v.release)
	q := newVTQueue(v, slog.New(slog.DiscardHandler))
	if _, err := q.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	<-v.entered
	timeout := make(chan time.Time)
	close(timeout)
	q.drain(timeout)
}

func TestTypingLooksForAMonitorOnlyWhileTheSplashIsActive(t *testing.T) {
	display := &fakeDisplay{}
	d := &daemon{display: display}
	for _, step := range []struct {
		inactive bool
		want     int32
	}{{false, 1}, {true, 1}} {
		d.inactive = step.inactive
		if err := d.typed(nil); err != nil {
			t.Fatal(err)
		}
		if got := display.looks.Load(); got != step.want {
			t.Errorf("inactive %t: %d looks, want %d", step.inactive, got, step.want)
		}
	}
}
