// Package daemon is the splash process: it serves plymouthd's protocol,
// draws the theme on every output or as text on the VT, answers prompts from
// the keyboard and follows the protocol's lifecycle from boot to quit.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/drm"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/sdnotify"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/splash/internal/ask"
	"github.com/stubbedev/lys/splash/internal/console"
	"github.com/stubbedev/lys/splash/internal/key"
	"github.com/stubbedev/lys/splash/internal/kms"
	"github.com/stubbedev/lys/splash/internal/protocol"
	"github.com/stubbedev/lys/splash/internal/server"
	"github.com/stubbedev/lys/splash/internal/theme"
)

// FrameInterval is how long one of the throbber's phases lasts.
const FrameInterval = time.Second / 30

// fadeFrameFloor is the least time between two frames of a fade. A fade
// otherwise draws its next frame once the last one is on every screen, one
// per vblank, its progress read from the clock.
const fadeFrameFloor = time.Second / 240

// A screen whose frame fails to reach the display is tried again after a wait
// that doubles from the first to the last, so a lost master or a broken driver
// costs neither a commit per frame nor a log record per frame.
const (
	firstPresentRetry = 50 * time.Millisecond
	lastPresentRetry  = 2 * time.Second
)

const capsLockPoll = 250 * time.Millisecond

// Screen is one output the splash draws on.
type Screen interface {
	Name() string
	Frame() kms.Frame
	Scale() int
	Present(damage kms.Damage) error
	// Shown says the last presented frame is on screen.
	Shown() bool
}

// Display is every graphical output; with no Screens the splash is text on
// the VT, unless the display is AwaitingNative.
type Display interface {
	Events() <-chan kms.Event
	// Handle applies e and says whether the set of screens or AwaitingNative
	// changed.
	Handle(e kms.Event) (bool, error)
	Screens() []Screen
	// AwaitingNative says a native driver's card is about to replace the
	// firmware framebuffer's that showed the last screen. The VT stays in
	// graphics mode meanwhile: the kernel's console sets its mode on the new
	// framebuffer and draws only on a VT in text mode.
	AwaitingNative() bool
	Deactivate() error
	Reactivate() error
	Close() error
	// CloseRetained is Close leaving the last frame on screen.
	CloseRetained() error
}

// Terminal is the VT the splash took over.
type Terminal interface {
	Graphics() error
	Text() error
	Rows() (int, error)
	Reclaim() error
	CapsLock() (bool, error)
	Read(b []byte) (int, error)
	Write(b []byte) (int, error)
	Restore() error
	Leave() error
}

// Console is the console's output, captured while the splash shows so the
// kernel console does not draw over it, and shown as the boot messages.
type Console interface {
	Read(b []byte) (int, error)
	// Restore gives the console back and writes lines to it.
	Restore(lines []string) error
	// Leave gives the console back without writing to it.
	Leave() error
}

// Devices are what the splash shows on and reads from. VT is nil on a
// kernel without VTs, and Console nil when the console's output could not
// be captured.
type Devices struct {
	Display Display
	VT      Terminal
	Console Console
}

// KMS adapts a kms.Display to Display.
type KMS struct {
	*kms.Display
	outputs []*kms.Output
	screens []Screen
}

// Screens are the display's lit outputs; the list is built again only when
// they change, and a change gives a new list rather than altering this one.
func (k *KMS) Screens() []Screen {
	outs := k.Outputs()
	if slices.Equal(outs, k.outputs) {
		return k.screens
	}
	s := make([]Screen, len(outs))
	for i, o := range outs {
		s[i] = o
	}
	k.outputs, k.screens = outs, s
	return s
}

// SwitchRoot chroots into dir and changes to its root directory, so that
// after the switch out of the initrd the splash's paths resolve in the real
// root rather than the freed initramfs.
func SwitchRoot(dir string) error {
	if err := unix.Chroot(dir); err != nil {
		return fmt.Errorf("daemon: chroot into %s: %w", dir, err)
	}
	if err := unix.Chdir("/"); err != nil {
		return fmt.Errorf("daemon: change to / in %s: %w", dir, err)
	}
	return nil
}

// Config is how the daemon runs.
type Config struct {
	Mode Mode
	// ThemePath is the theme.yaml that Reload reads again.
	ThemePath string
	// Server is where the protocol is served, listening already; Run
	// serves it and closes it.
	Server *server.Server
	// Notify is the systemd notify socket, empty without a supervisor.
	Notify string
	// Chroot switches into the new root, as `R` asks.
	Chroot func(dir string) error
	// BootDuration is the file a boot reads the previous boot's duration
	// from, for its progress, and records its own in if it came through the
	// switch to a real root that became writable: BootDurationFile.
	BootDuration     string
	LoadBootDuration func(path string) (time.Duration, error)
	SaveBootDuration func(path string, d time.Duration) error
	// LoadTheme reads the theme Reload shows.
	LoadTheme func(path string) (theme.Theme, error)
	// BGRT is the firmware's logo, nil when it left none, which the first
	// theme and every theme Reload reads draw.
	BGRT *splashframe.BGRT
	// RasterizeLogo draws the logo for a scale in a colour off the loop.
	RasterizeLogo             func(scale int, c render.Color) (*theme.LogoRaster, error)
	SaveLastFrame             func(splashframe.LastFrame) error
	ForgetLastFrame           func() error
	UnbindFramebufferConsoles func() ([]string, error)
	LoadKeymap                func() (string, error)
	Clock                     Clock
	Log                       *slog.Logger
	// started hands a test the daemon as Run makes it.
	started func(*daemon)
}

// previousBoot is what reading the previous boot's duration found.
type previousBoot struct {
	total time.Duration
	err   error
}

// rasterizedLogo is the logo for a scale, ready or failed.
type rasterizedLogo struct {
	scale int
	logo  *theme.LogoRaster
	err   error
}

// themeLoad is what reading the theme found, for the Reload calls waiting on it.
type themeLoad struct {
	calls    []*server.Call
	renderer *theme.Renderer
	units    bool
	hints    bool
	err      error
}

// drawnScreen is what a screen shows and how its failing frames are retried: a
// zero wait means its last frame reached the display.
type drawnScreen struct {
	state   theme.State
	size    image.Point
	scale   int
	logo    image.Rectangle
	wait    time.Duration
	retryAt time.Time
}

type event struct {
	call     *server.Call
	hangup   *server.Conn
	keys     []key.Key
	output   []byte
	previous *previousBoot
	theme    *themeLoad
	logo     *rasterizedLogo
	keymap   *keymapLoad
}

type leave struct {
	deactivations []*server.Call
	quits         []*server.Call
	// holds are quits retaining the splash in a stopping mode: answered
	// once the group is gone, while the splash stays until the power goes.
	holds []*server.Call
	stop  bool
}

// ends says the leave ends the splash once the group is gone.
func (l *leave) ends() bool {
	return len(l.quits) > 0 || l.stop
}

type keymapLoad struct {
	serial uint64
	name   string
	err    error
}

type daemon struct {
	cfg      Config
	display  Display
	vt       Terminal
	vtq      *vtQueue
	console  Console
	messages console.Scrollback
	details  bool
	renderer *theme.Renderer
	units    bool
	hints    bool
	keymap   string
	keymaps  uint64
	state    theme.State
	screens  []Screen
	drawn    map[Screen]drawnScreen
	settled  theme.State
	stale    bool
	shown    *theme.State
	inText   theme.State
	graphics bool
	paused   bool
	inactive bool
	asker    ask.Asker
	askedAt  time.Time
	// announced is the question last drawn, without the answer typed so far;
	// held says the picture last came to rest and has not moved since.
	announced theme.Prompt
	held      bool
	inbox     chan event
	done      chan struct{}
	quitted   bool
	started   time.Time
	previous  time.Duration
	switched  bool
	writable  bool
	// reloads wait for the next theme load, reloading says one is running.
	reloads   []*server.Call
	reloading bool
	// looping says the frame loop runs, so a logo is rasterized off it; logos
	// are the scales asked for since the renderer changed, true while one is on
	// its way and false once it failed.
	looping bool
	logos   map[int]bool
	// The timer is armed for the next change of the picture, counted from
	// phaseAt, the start of the phase showing, or for retryAt, the first retry
	// of a failing screen. ticking says the animation is running and rearm that
	// the deadline has to be worked out again.
	timer   Timer
	phaseAt time.Time
	retryAt time.Time
	// fadeAt is the time up to which the fade's progress is applied, zero
	// with none running; fadeWake is when its next frame is due while the
	// screens wait for nothing, zero when a flip wakes the loop for it.
	fadeAt      time.Time
	fadeWake    time.Time
	ticking     bool
	rearm       bool
	capsWatched bool
	capsAt      time.Time
	leave       *leave
	untilReset  bool
}

// Run serves the splash until a quit request or ctx ends. ctx ending is a
// SIGTERM: it quits as a quit request without retain would, except in the
// shutdown, reboot and kexec modes, where the frame stays until the power
// goes. In those modes a quit retaining the splash, which systemd-shutdown's
// last step sends to a splash it spared, fades the group out and keeps the
// splash running with the frame on screen. Whatever ends Run, a panic in a handler included, gives the VT back
// and releases the display and the console.
func Run(ctx context.Context, cfg Config, t theme.Theme, dev Devices) (err error) {
	r, err := theme.NewRenderer(t, cfg.BGRT)
	if err != nil {
		return errors.Join(err, cfg.Server.Close())
	}
	d := &daemon{
		cfg:      cfg,
		display:  dev.Display,
		vt:       dev.VT,
		console:  dev.Console,
		renderer: r,
		units:    t.Units,
		hints:    t.PromptHints,
		drawn:    map[Screen]drawnScreen{},
		inbox:    make(chan event, 16),
		done:     make(chan struct{}),
		state:    theme.State{Updating: cfg.Mode.updates()},
		started:  cfg.Clock.Now(),
		timer:    cfg.Clock.NewTimer(),
	}
	d.state = r.Intro(d.state)
	if cfg.started != nil {
		cfg.started(d)
	}
	if cfg.Mode.boots() {
		d.loadPrevious()
	}
	d.loadKeymap()
	defer func() {
		if !d.quitted {
			err = errors.Join(err, d.quit(), d.recordDuration())
		}
	}()
	served := make(chan error, 1)
	go func() { served <- cfg.Server.Serve(d) }()
	defer func() {
		close(d.done)
		err = errors.Join(err, cfg.Server.Close(), <-served)
	}()
	if d.vt != nil {
		d.vtq = newVTQueue(d.vt, cfg.Log)
		go d.readKeys()
	}
	if d.console != nil {
		go d.readConsole()
	}
	if err := d.redraw(); err != nil {
		cfg.Log.Warn("drawing the first frame", "err", err)
	}
	if err := sdnotify.Notify(cfg.Notify, "READY=1"); err != nil {
		return err
	}
	cfg.Log.Info("showing the splash", "mode", cfg.Mode, "pid", os.Getpid())
	return d.loop(ctx)
}

// loadPrevious reads the previous boot's duration off the loop, since the
// disk may stall; previousLoaded applies it.
func (d *daemon) loadPrevious() {
	go func() {
		total, err := d.cfg.LoadBootDuration(d.cfg.BootDuration)
		d.post(event{previous: &previousBoot{total: total, err: err}})
	}()
}

func (d *daemon) previousLoaded(p *previousBoot) {
	if d.previous > 0 {
		return
	}
	switch err := p.err; {
	case errors.Is(err, fs.ErrNotExist):
		d.cfg.Log.Info("no previous boot to measure progress by", "file", d.cfg.BootDuration)
	case err != nil:
		d.cfg.Log.Warn("showing no boot progress", "err", err)
	default:
		d.previous, d.rearm = p.total, true
		d.estimate(d.cfg.Clock.Now())
	}
}

// tick is the channel of the next change of the animation or retry of a failing
// screen, nil with neither: the timer only ever wakes the loop for a picture
// that differs or a frame still to show.
func (d *daemon) tick() <-chan time.Time {
	animating := d.animating()
	if animating != d.ticking {
		d.ticking, d.rearm = animating, true
		if animating {
			d.phaseAt = d.cfg.Clock.Now()
		}
	}
	if !animating && d.retryAt.IsZero() && d.capsAt.IsZero() && d.fadeWake.IsZero() {
		if d.rearm {
			d.rearm = false
			d.timer.Stop()
		}
		return nil
	}
	if d.rearm {
		d.rearm = false
		d.timer.Reset(d.untilNextChange())
	}
	return d.timer.C()
}

func (d *daemon) untilNextChange() time.Duration {
	next := d.retryAt
	if !d.capsAt.IsZero() {
		next = earliest(next, d.capsAt)
	}
	if !d.fadeWake.IsZero() {
		next = earliest(next, d.fadeWake)
	}
	if d.ticking {
		if n := d.phasesToNextPicture(); n > 0 {
			next = earliest(next, d.phaseAt.Add(time.Duration(n)*FrameInterval))
		}
		if f := d.nextFill(); f > 0 {
			next = earliest(next, d.started.Add(fillAt(f, d.previous)))
		}
	}
	return max(next.Sub(d.cfg.Clock.Now()), 0)
}

// earliest is the sooner of a and b, a being zero when there is none.
func earliest(a, b time.Time) time.Time {
	if a.IsZero() || b.Before(a) {
		return b
	}
	return a
}

func (d *daemon) step() {
	now := d.cfg.Clock.Now()
	d.rearm = true
	if !d.retryAt.IsZero() && !now.Before(d.retryAt) {
		d.stale = true
	}
	if !d.ticking {
		return
	}
	phases := now.Sub(d.phaseAt) / FrameInterval
	d.phaseAt = d.phaseAt.Add(phases * FrameInterval)
	if d.paused {
		return
	}
	d.state = d.state.Advance(int(phases))
	d.estimate(now)
}

// stepFade moves a running fade on by the time since its last frame, once
// that frame is on every screen and at least fadeFrameFloor ago. The timer
// wakes the loop fadeFrameFloor after a frame, for screens that show a frame
// at once; a frame still flipping waits for its flip instead.
func (d *daemon) stepFade() {
	if !d.state.Fading() || !d.showsPicture() {
		d.fadeAt = time.Time{}
		d.wakeFadeAt(time.Time{})
		return
	}
	now := d.cfg.Clock.Now()
	if d.fadeAt.IsZero() {
		d.fadeAt = now
	}
	if !d.framesShown() {
		d.wakeFadeAt(time.Time{})
		return
	}
	if due := d.fadeAt.Add(fadeFrameFloor); now.Before(due) {
		d.wakeFadeAt(due)
		return
	}
	d.state = d.state.AdvanceFade(now.Sub(d.fadeAt))
	d.fadeAt = now
	d.wakeFadeAt(now.Add(fadeFrameFloor))
}

func (d *daemon) wakeFadeAt(t time.Time) {
	if !t.Equal(d.fadeWake) {
		d.fadeWake, d.rearm = t, true
	}
}

func (d *daemon) bootClockRuns() bool {
	return d.previous > 0 && !d.state.Updating && !d.state.Prompt.Kind.Asks()
}

func (d *daemon) nextFill() theme.Fill {
	if d.paused || !d.bootClockRuns() {
		return 0
	}
	var f theme.Fill
	for _, shown := range d.drawn {
		g := d.renderer.NextFill(d.state, shown.size, shown.scale)
		if g > 0 && g <= lastBootFill && (f == 0 || g < f) {
			f = g
		}
	}
	return f
}

func (d *daemon) estimate(now time.Time) {
	if d.bootClockRuns() {
		d.state.Progress = d.state.Progress.At(bootFill(now.Sub(d.started), d.previous))
	}
}

func (d *daemon) phasesToNextPicture() int {
	if d.paused {
		return 0
	}
	n := 0
	for _, shown := range d.drawn {
		m := d.renderer.PhasesToNextPicture(d.state, shown.size, shown.scale)
		if m > 0 && (n == 0 || m < n) {
			n = m
		}
	}
	return n
}

func (d *daemon) showPrompt(p theme.Prompt) {
	was := d.state.Prompt.Kind.Asks()
	d.state = d.state.WithPrompt(p)
	is := p.Kind.Asks()
	switch {
	case is && !was:
		d.askedAt = d.cfg.Clock.Now()
	case was && !is:
		d.started = d.started.Add(d.cfg.Clock.Now().Sub(d.askedAt))
	}
}

// announcePrompt logs each question once it is drawn, the moment keys typed
// start to answer it.
func (d *daemon) announcePrompt() {
	asked := d.settled.Prompt
	asked.Shown = ""
	if asked == d.announced {
		return
	}
	d.announced = asked
	if !asked.Kind.Asks() {
		return
	}
	d.cfg.Log.Info("showing a prompt", "kind", asked.Kind, "text", asked.Text, "retry", asked.Retry)
}

// still says every screen shows the picture the splash holds: drawn, its
// flip landed, and nothing on it left to animate.
func (d *daemon) still() bool {
	if !d.showsPicture() || d.stale || d.state != d.settled || d.state.Fading() || d.animating() || len(d.drawn) != len(d.screens) {
		return false
	}
	for _, s := range d.screens {
		if shown, ok := d.drawn[s]; !ok || shown.wait > 0 || !s.Shown() {
			return false
		}
	}
	return true
}

// announceStill logs each time the picture comes to rest on every screen.
func (d *daemon) announceStill() {
	still := d.still()
	if still && !d.held {
		d.cfg.Log.Info("the picture holds still", "outputs", len(d.screens))
	}
	d.held = still
}

func (d *daemon) loop(ctx context.Context) error {
	defer d.timer.Stop()
	d.looping = true
	d.stepFade()
	stopped := ctx.Done()
	for {
		var reply func() error
		var err error
		typed := false
		select {
		case <-stopped:
			stopped = nil
			if !d.cfg.Mode.Stopping() {
				return errors.Join(d.quit(), d.recordDuration())
			}
			d.leaveFor(func(l *leave) { l.stop = true })
		case e := <-d.inbox:
			switch {
			case e.call != nil:
				q, quit := e.call.Request.(protocol.Quit)
				switch {
				case quit && !q.Retain:
					return errors.Join(d.quit(), e.call.Reply(protocol.Ack{}), d.recordDuration())
				case quit && d.cfg.Mode.Stopping():
					d.cfg.Log.Info("fading the status group out for the reset", "mode", d.cfg.Mode)
					d.leaveFor(func(l *leave) { l.holds = append(l.holds, e.call) })
				case quit:
					d.leaveFor(func(l *leave) { l.quits = append(l.quits, e.call) })
				default:
					reply, err = d.request(e.call)
				}
			case e.hangup != nil:
				d.asker.HangUp(e.hangup)
			case e.output != nil:
				err = d.output(e.output)
			case e.previous != nil:
				d.previousLoaded(e.previous)
			case e.theme != nil:
				reply, err = d.themeLoaded(e.theme)
			case e.logo != nil:
				err = d.logoRasterized(e.logo)
			case e.keymap != nil:
				d.keymapLoaded(e.keymap)
			default:
				typed = true
				err = d.typed(e.keys)
			}
			d.showPrompt(d.asker.Prompt())
		case e := <-d.displayEvents():
			var changed bool
			changed, err = d.display.Handle(e)
			d.stale = d.stale || changed
			if flip, ok := errors.AsType[*kms.FlipError](err); ok {
				d.presentFailed(flip.Output, d.drawn[flip.Output])
				d.nextRetry()
			}
		case <-d.tick():
			d.step()
		}
		d.followCapsLock(typed)
		if d.graphics && !d.details {
			d.state = d.renderer.Crossfade(d.settled, d.state)
		}
		d.stepFade()
		if d.state != d.settled {
			d.rearm = true
		}
		if d.stale || d.state != d.settled {
			err = errors.Join(err, d.redraw())
			d.stepFade()
		}
		d.announcePrompt()
		d.announceStill()
		if reply != nil {
			err = errors.Join(err, reply())
		}
		if d.leave != nil && d.left() {
			done, lerr := d.finishLeave()
			if done {
				return errors.Join(err, lerr)
			}
			err = errors.Join(err, lerr)
		}
		if err != nil {
			d.cfg.Log.Warn("handling an event", "err", err)
		}
	}
}

func (d *daemon) displayEvents() <-chan kms.Event {
	if d.untilReset {
		return nil
	}
	return d.display.Events()
}

func (d *daemon) post(e event) {
	select {
	case d.inbox <- e:
	case <-d.done:
	}
}

// Request implements server.Handler, handing the call to the loop.
func (d *daemon) Request(c *server.Call) {
	d.post(event{call: c})
}

// HangUp implements server.Handler, handing the hang-up to the loop.
func (d *daemon) HangUp(c *server.Conn) {
	d.post(event{hangup: c})
}

func (d *daemon) readKeys() {
	var dec key.Decoder
	defer dec.Forget()
	buf := make([]byte, 256)
	defer clear(buf)
	for {
		n, err := d.vt.Read(buf)
		if err != nil {
			d.stopped("reading the keyboard", err)
			return
		}
		keys := dec.Decode(nil, buf[:n])
		clear(buf[:n])
		d.post(event{keys: keys})
	}
}

func (d *daemon) readConsole() {
	buf := make([]byte, 4096)
	for {
		n, err := d.console.Read(buf)
		if err != nil {
			d.stopped("capturing the console", err)
			return
		}
		d.post(event{output: slices.Clone(buf[:n])})
	}
}

func (d *daemon) stopped(what string, err error) {
	select {
	case <-d.done:
	default:
		if !errors.Is(err, os.ErrClosed) {
			d.cfg.Log.Error("stopped "+what, "err", err)
		}
	}
}

func (d *daemon) output(b []byte) error {
	if _, err := d.messages.Write(b); err != nil {
		return err
	}
	if !d.details || d.vt == nil {
		return nil
	}
	_, err := d.vtq.Write(b)
	return err
}

func (d *daemon) typed(keys []key.Key) error {
	defer clear(keys)
	if d.inactive {
		return nil
	}
	var errs []error
	for _, k := range keys {
		var err error
		if k.TogglesMessages() {
			err = d.toggleDetails()
		} else {
			err = d.asker.Key(k)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (d *daemon) toggleDetails() error {
	d.details = !d.details
	d.shown, d.stale = nil, true
	if len(d.display.Screens()) == 0 {
		if d.details {
			return nil
		}
		_, err := d.vtq.Write([]byte(console.ClearScreen))
		return err
	}
	if d.details {
		d.cfg.Log.Info("showing the boot messages")
		return d.display.Deactivate()
	}
	d.cfg.Log.Info("showing the splash again")
	clear(d.drawn)
	return d.display.Reactivate()
}

func (d *daemon) animating() bool {
	return !d.inactive && d.graphics && (d.phasesToNextPicture() > 0 || d.nextFill() > 0)
}

func (d *daemon) showsPicture() bool {
	return d.graphics && !d.details && !d.inactive && !d.state.Hidden && len(d.drawn) > 0
}

func (d *daemon) leaveFor(add func(*leave)) {
	if d.leave == nil {
		d.leave = &leave{}
	}
	add(d.leave)
	if d.showsPicture() {
		d.state = d.renderer.Leave(d.state)
	}
}

func (d *daemon) left() bool {
	return !d.showsPicture() || d.state.Leaving && !d.state.Fading() && d.state == d.settled && d.framesShown()
}

func (d *daemon) framesShown() bool {
	for _, s := range d.screens {
		if shown, ok := d.drawn[s]; ok && shown.wait == 0 && !s.Shown() {
			return false
		}
	}
	return true
}

func (d *daemon) finishLeave() (bool, error) {
	l := d.leave
	d.leave = nil
	var errs []error
	if d.showsPicture() && !d.cfg.Mode.Stopping() {
		errs = append(errs, d.recordLastFrame())
	}
	if len(l.deactivations) > 0 {
		errs = append(errs, d.deactivate())
		errs = append(errs, ack(l.deactivations)...)
	}
	if len(l.holds) > 0 {
		d.untilReset = true
		errs = append(errs, d.unbindFramebufferConsoles())
		d.cfg.Log.Info("the status group is gone, the frame stays until the reset", "mode", d.cfg.Mode)
	}
	errs = append(errs, ack(l.holds)...)
	if !l.ends() {
		return false, errors.Join(errs...)
	}
	errs = append(errs, d.quitRetained())
	errs = append(errs, ack(l.quits)...)
	return true, errors.Join(append(errs, d.recordDuration())...)
}

func (d *daemon) unbindFramebufferConsoles() error {
	if !d.showsPicture() {
		return nil
	}
	unbound, err := d.cfg.UnbindFramebufferConsoles()
	if len(unbound) > 0 {
		d.cfg.Log.Info("unbound the kernel's framebuffer console, so a switch to text mode leaves the frame on screen", "vtconsoles", unbound)
	}
	if err != nil {
		return fmt.Errorf("daemon: unbind the kernel's framebuffer consoles: %w", err)
	}
	return nil
}

func ack(calls []*server.Call) []error {
	errs := make([]error, len(calls))
	for i, c := range calls {
		errs[i] = c.Reply(protocol.Ack{})
	}
	return errs
}

func (d *daemon) recordLastFrame() error {
	outputs := make([]splashframe.Output, 0, len(d.screens))
	for _, s := range d.screens {
		if shown, ok := d.drawn[s]; ok {
			outputs = append(outputs, splashframe.Output{Name: s.Name(), Size: shown.size, Scale: shown.scale})
		}
	}
	if len(outputs) == 0 {
		return nil
	}
	if err := d.cfg.SaveLastFrame(d.renderer.LastFrame(outputs)); err != nil {
		return err
	}
	d.cfg.Log.Info("recorded the last frame for whoever takes the screen over", "outputs", outputs)
	return nil
}

func (d *daemon) deactivate() error {
	d.inactive = true
	if d.details {
		d.details, d.stale = false, true
		return nil
	}
	return d.display.Deactivate()
}

func (d *daemon) canAsk() bool {
	return d.vt != nil
}

func (d *daemon) request(c *server.Call) (func() error, error) {
	answer := func(r protocol.Response) func() error {
		return func() error { return c.Reply(r) }
	}
	switch r := c.Request.(type) {
	case protocol.Password:
		if !d.canAsk() {
			return answer(protocol.NoAnswer{}), nil
		}
		d.asker.Password(c, c.Conn(), r.Prompt)
		return nil, nil
	case protocol.Question:
		if !d.canAsk() {
			return answer(protocol.NoAnswer{}), nil
		}
		d.asker.Question(c, c.Conn(), r.Prompt)
		return nil, nil
	case protocol.CachedPassword:
		return func() error { return d.asker.Cached(c) }, nil
	case protocol.WatchKeystroke:
		if !d.canAsk() {
			return answer(protocol.NoAnswer{}), nil
		}
		d.asker.Watch(c, c.Conn(), r.Keys)
		return nil, nil
	case protocol.Reload:
		d.reload(c)
		return nil, nil
	case protocol.HasActiveVT:
		if d.vt == nil {
			return answer(protocol.Nak{}), nil
		}
		return answer(protocol.Ack{}), nil
	case protocol.Deactivate:
		d.leaveFor(func(l *leave) { l.deactivations = append(l.deactivations, c) })
		return nil, nil
	case protocol.NewRoot:
		if err := d.cfg.Chroot(r.Dir); err != nil {
			return answer(protocol.Nak{}), fmt.Errorf("daemon: switch to the new root %s: %w", r.Dir, err)
		}
		d.switched = true
		if d.cfg.Mode.boots() && d.previous == 0 {
			d.loadPrevious()
		}
		d.loadKeymap()
		return answer(protocol.Ack{}), nil
	}
	return answer(protocol.Ack{}), d.apply(c.Request)
}

func (d *daemon) apply(req protocol.Request) error {
	switch r := req.(type) {
	case protocol.Update:
		if d.units {
			d.state.Status = r.Status
		}
	case protocol.ChangeMode:
		if updating := r.Updating(); updating != d.state.Updating {
			d.state.Updating, d.state.Progress = updating, theme.Progress{}
		}
	case protocol.SystemUpdate:
		if !d.state.Updating {
			d.state.Updating, d.state.Progress = true, theme.Progress{}
		}
		d.state.Progress = d.state.Progress.Toward(r.Progress)
	case protocol.ShowMessage:
		d.state.Message = r.Text
	case protocol.HideMessage:
		if d.state.Message == r.Text {
			d.state.Message = ""
		}
	case protocol.PauseProgress:
		d.paused = true
	case protocol.ResumeProgress:
		d.paused = false
	case protocol.ShowSplash:
		d.state.Hidden = false
	case protocol.HideSplash:
		d.state.Hidden = true
	case protocol.Reactivate:
		var errs []error
		if d.leave != nil {
			errs = ack(d.leave.deactivations)
			d.leave.deactivations = nil
			if !d.leave.ends() && len(d.leave.holds) == 0 {
				d.leave = nil
			}
		}
		d.inactive, d.details, d.stale = false, false, true
		d.state = d.state.Returned()
		if d.leave != nil {
			d.state = d.renderer.Leave(d.state)
		}
		clear(d.drawn)
		return errors.Join(append(errs, d.display.Reactivate(), d.reclaim())...)
	case protocol.IgnoreKeystroke:
		return d.asker.Ignore(r.Keys)
	case protocol.SystemInitialized:
		d.writable = true
		d.loadKeymap()
		return d.reclaim()
	case protocol.Error:
		d.cfg.Log.Warn("the boot reported an error")
	case protocol.Ping, protocol.Quit, protocol.Password, protocol.Question, protocol.Deactivate,
		protocol.CachedPassword, protocol.WatchKeystroke, protocol.HasActiveVT, protocol.NewRoot, protocol.Reload:
	}
	return nil
}

// reclaim takes the VT back as the splash left it, after systemd reset the
// console in the real root or a display manager had it.
func (d *daemon) reclaim() error {
	if d.vt == nil {
		return nil
	}
	graphics := d.graphics
	d.vtq.do(func(vt Terminal) error {
		err := vt.Reclaim()
		if graphics {
			err = errors.Join(err, vt.Graphics())
		}
		return err
	})
	return nil
}

// reload answers c once the theme is read again, which happens off the loop
// and one load at a time: calls that arrive during a load wait for the next,
// so the theme they see was read after they asked.
func (d *daemon) reload(c *server.Call) {
	d.reloads = append(d.reloads, c)
	if !d.reloading {
		d.loadTheme()
	}
}

func (d *daemon) loadTheme() {
	calls := d.reloads
	d.reloads, d.reloading = nil, true
	scales := d.scales()
	go func() {
		t, err := d.cfg.LoadTheme(d.cfg.ThemePath)
		r, rerr := theme.NewRenderer(t, d.cfg.BGRT)
		if rerr == nil {
			for _, scale := range scales {
				if !r.NeedsLogo(scale) {
					continue
				}
				logo, lerr := d.cfg.RasterizeLogo(scale, r.LogoColor())
				if lerr != nil {
					err = errors.Join(err, lerr)
					continue
				}
				r.AddLogo(logo)
			}
		}
		d.post(event{theme: &themeLoad{calls: calls, renderer: r, units: t.Units, hints: t.PromptHints, err: errors.Join(err, rerr)}})
	}()
}

// scales are the scales of the screens now.
func (d *daemon) scales() []int {
	var scales []int
	for _, s := range d.display.Screens() {
		if scale := s.Scale(); !slices.Contains(scales, scale) {
			scales = append(scales, scale)
		}
	}
	return scales
}

// logoReady says a screen at scale can be drawn whole now. Otherwise the logo is
// on its way, and the screen shows nothing rather than half a frame until it comes,
// milliseconds later: a screen just lit has shown nothing yet. A logo that failed
// is left to Draw, which reports it.
func (d *daemon) logoReady(scale int) bool {
	if !d.looping || !d.renderer.NeedsLogo(scale) {
		return true
	}
	pending, asked := d.logos[scale]
	if asked {
		return !pending
	}
	if d.logos == nil {
		d.logos = map[int]bool{}
	}
	d.logos[scale] = true
	color := d.renderer.LogoColor()
	go func() {
		logo, err := d.cfg.RasterizeLogo(scale, color)
		d.post(event{logo: &rasterizedLogo{scale: scale, logo: logo, err: err}})
	}()
	return false
}

func (d *daemon) logoRasterized(l *rasterizedLogo) error {
	d.stale = true
	if l.err != nil {
		d.logos[l.scale] = false
		return l.err
	}
	delete(d.logos, l.scale)
	d.renderer.AddLogo(l.logo)
	return nil
}

func (d *daemon) themeLoaded(l *themeLoad) (func() error, error) {
	d.reloading = false
	if len(d.reloads) > 0 {
		d.loadTheme()
	}
	if l.renderer != nil {
		d.renderer, d.units, d.hints, d.rearm = l.renderer, l.units, l.hints, true
		if !d.units {
			d.state.Status = ""
		}
		d.showKeymap()
		clear(d.drawn)
		d.shown, d.stale = nil, true
	}
	return func() error {
		var errs []error
		for _, c := range l.calls {
			errs = append(errs, c.Reply(protocol.Ack{}))
		}
		return errors.Join(errs...)
	}, l.err
}

// redraw brings every screen to the state. A screen that fails to draw stays
// at the state it shows, so the next redraw takes it the whole way.
func (d *daemon) redraw() error {
	screens := d.display.Screens()
	if d.details || len(screens) == 0 && !d.display.AwaitingNative() {
		d.stale, d.settled = false, d.state
		return d.redrawText()
	}
	var errs []error
	if d.vt != nil && !d.graphics {
		d.vtq.do(Terminal.Graphics)
	}
	d.graphics, d.shown = true, nil
	if !slices.Equal(screens, d.screens) {
		d.screens = screens
		for s := range d.drawn {
			if !slices.Contains(screens, s) {
				delete(d.drawn, s)
			}
		}
	}
	d.stale, d.settled = false, d.state
	for _, s := range screens {
		if err := d.drawScreen(s); err != nil {
			errs = append(errs, err)
		}
	}
	d.nextRetry()
	return errors.Join(errs...)
}

func (d *daemon) drawScreen(s Screen) error {
	if !d.logoReady(s.Scale()) {
		return nil
	}
	shown, known := d.drawn[s]
	if shown.wait > 0 && d.cfg.Clock.Now().Before(shown.retryAt) {
		return nil
	}
	from := &shown.state
	if !known {
		from = nil
	}
	f := s.Frame()
	damage, err := d.renderer.Draw(f, s.Scale(), from, d.state)
	if err != nil {
		d.stale = true
		return err
	}
	shown.state, shown.size, shown.scale = d.state, f.Size, s.Scale()
	if known && shown.wait == 0 && damage.Empty() {
		d.drawn[s] = shown
		return nil
	}
	err = s.Present(damage)
	if err == nil {
		shown.wait = 0
		if logo := d.renderer.Logo(f.Size, shown.scale); logo != shown.logo {
			shown.logo = logo
			d.cfg.Log.Info("placed the logo", "output", s.Name(), "at", logo, "size", f.Size)
		}
		d.drawn[s] = shown
		return nil
	}
	if d.presentFailed(s, shown) {
		return err
	}
	return nil
}

// presentFailed puts off s's next frame and says whether this failure is news:
// only the first of a run of them is worth a log record.
func (d *daemon) presentFailed(s Screen, shown drawnScreen) bool {
	first := shown.wait == 0
	shown.wait = min(max(2*shown.wait, firstPresentRetry), lastPresentRetry)
	shown.retryAt = d.cfg.Clock.Now().Add(shown.wait)
	d.drawn[s] = shown
	return first
}

func (d *daemon) nextRetry() {
	var next time.Time
	for _, s := range d.screens {
		if shown := d.drawn[s]; shown.wait > 0 {
			next = earliest(next, shown.retryAt)
		}
	}
	if !next.Equal(d.retryAt) {
		d.retryAt, d.rearm = next, true
	}
}

func (d *daemon) redrawText() error {
	if d.vt == nil {
		return nil
	}
	if d.graphics {
		d.vtq.do(Terminal.Text)
		d.graphics, d.shown = false, nil
	}
	clear(d.drawn)
	if d.details && d.shown == nil {
		d.showMessages()
	}
	err := console.TextView{W: d.vtq}.Show(d.shown, d.state)
	d.inText = d.state
	d.shown = &d.inText
	return err
}

// showMessages writes the end of the scrollback as it is now, once the queue
// has asked the VT how much of it fits.
func (d *daemon) showMessages() {
	lines := d.messages.Lines()
	d.vtq.do(func(vt Terminal) error {
		rows, err := vt.Rows()
		if err != nil {
			return err
		}
		_, err = vt.Write(console.Screen(lines, rows))
		return err
	})
}

// ending is how the devices are given back when the splash quits.
type ending struct {
	retain  bool
	display func(Display) error
	vt      func(Terminal) error
	console func(Console) error
}

func (d *daemon) quit() error {
	return d.end(ending{
		display: Display.Close,
		vt:      Terminal.Restore,
		console: func(c Console) error { return c.Restore(d.messages.Lines()) },
	})
}

func (d *daemon) quitRetained() error {
	vt := Terminal.Restore
	if d.graphics {
		vt = Terminal.Leave
	}
	return d.end(ending{retain: true, display: Display.CloseRetained, vt: vt, console: Console.Leave})
}

func (d *daemon) end(e ending) error {
	d.quitted = true
	d.cfg.Log.Info("quitting", "mode", d.cfg.Mode, "retain", e.retain)
	errs := []error{d.asker.Close()}
	for _, c := range d.reloads {
		errs = append(errs, c.Reply(protocol.Nak{}))
	}
	if d.leave != nil {
		errs = append(errs, ack(slices.Concat(d.leave.deactivations, d.leave.quits, d.leave.holds))...)
		d.leave = nil
	}
	if err := e.display(d.display); errors.Is(err, drm.ErrNoCloseFB) {
		d.cfg.Log.Warn("this kernel has no CLOSEFB, so the splash's last frame goes away with it", "err", err)
	} else {
		errs = append(errs, err)
	}
	if d.vt != nil {
		if d.vtq != nil {
			d.vtq.drain(time.After(vtDrainWait))
		}
		errs = append(errs, e.vt(d.vt))
	}
	if d.console != nil {
		errs = append(errs, e.console(d.console))
	}
	return errors.Join(append(errs, d.cfg.ForgetLastFrame())...)
}

func (d *daemon) recordDuration() error {
	if !d.cfg.Mode.boots() || !d.switched || !d.writable {
		return nil
	}
	return d.cfg.SaveBootDuration(d.cfg.BootDuration, d.cfg.Clock.Now().Sub(d.started))
}

func (d *daemon) loadKeymap() {
	d.keymaps++
	serial := d.keymaps
	go func() {
		name, err := d.cfg.LoadKeymap()
		d.post(event{keymap: &keymapLoad{serial: serial, name: name, err: err}})
	}()
}

func (d *daemon) keymapLoaded(k *keymapLoad) {
	if k.serial != d.keymaps {
		return
	}
	if k.err != nil {
		d.cfg.Log.Warn("showing no console keymap", "err", k.err)
	} else if k.name == "" {
		return
	}
	if k.name != d.keymap {
		d.cfg.Log.Info("the console keymap", "keymap", k.name)
	}
	d.keymap = k.name
	d.showKeymap()
}

func (d *daemon) showKeymap() {
	d.state.Hints.Keymap = ""
	if d.hints {
		d.state.Hints.Keymap = d.keymap
	}
}

func (d *daemon) followCapsLock(typed bool) {
	if !d.hints || d.vt == nil || d.inactive || !d.state.Prompt.Kind.Asks() {
		if d.capsWatched {
			d.capsWatched, d.capsAt, d.rearm = false, time.Time{}, true
		}
		d.state.Hints.CapsLock = false
		return
	}
	now := d.cfg.Clock.Now()
	if d.capsWatched && !typed && now.Before(d.capsAt) {
		return
	}
	d.capsWatched = true
	if on, err := d.vt.CapsLock(); err != nil {
		d.cfg.Log.Warn("reading Caps Lock", "err", err)
	} else {
		d.state.Hints.CapsLock = on
	}
	d.capsAt, d.rearm = now.Add(capsLockPoll), true
}
