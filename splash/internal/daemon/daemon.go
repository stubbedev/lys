// Package daemon is the splash process: it serves plymouthd's protocol,
// draws the theme on every output or as text on the VT, answers prompts from
// the keyboard and follows the protocol's lifecycle from boot to quit.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/sdnotify"
	"github.com/stubbedev/lys/splash/internal/ask"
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
	// LookForMonitor probes for a monitor no hotplug announced, if none is lit.
	LookForMonitor()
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
	// TakeOverConsole has a framebuffer console whose takeover the kernel
	// deferred take over the VTs.
	TakeOverConsole() error
}

// VTConsoles are the kernel's console drivers, vtconsole.System.
type VTConsoles interface {
	EndDeferral(takeOver func() error, after func(time.Duration) <-chan time.Time) error
	UnbindFramebuffer() ([]string, error)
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
	RasterizeLogo   func(scale int, c render.Color) (*theme.LogoRaster, error)
	SaveLastFrame   func(splashframe.LastFrame) error
	ForgetLastFrame func() error
	VTConsoles      VTConsoles
	LoadKeymap      func() (string, error)
	Clock           Clock
	Log             *slog.Logger
	// started hands a test the daemon as Run makes it.
	started func(*daemon)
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

type daemon struct {
	cfg      Config
	display  Display
	term     terminal
	details  bool
	renderer *theme.Renderer
	units    bool
	hints    bool
	keyboard keyboard
	state    theme.State
	screens  []Screen
	drawn    map[Screen]drawnScreen
	settled  theme.State
	stale    bool
	paused   bool
	inactive bool
	asker    ask.Asker
	// announced is the question last drawn, without the answer typed so far;
	// held says the picture last came to rest and has not moved since.
	announced  theme.Prompt
	held       bool
	inbox      chan event
	done       chan struct{}
	quitted    bool
	boot       bootClock
	reloads    reloads
	logos      logoRequests
	frames     schedule
	leave      *leave
	untilReset bool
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
		term:     terminal{vt: dev.VT, console: dev.Console},
		renderer: r,
		units:    t.Units,
		hints:    t.PromptHints,
		drawn:    map[Screen]drawnScreen{},
		inbox:    make(chan event, 16),
		done:     make(chan struct{}),
		state:    theme.State{Updating: cfg.Mode.updates()},
		boot:     bootClock{started: cfg.Clock.Now()},
		frames:   schedule{timer: cfg.Clock.NewTimer()},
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
	if d.term.vt != nil {
		d.term.vtq = newVTQueue(d.term.vt, cfg.Log)
		go d.readKeys()
	}
	if d.term.console != nil {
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
	if d.boot.known() {
		return
	}
	switch err := p.err; {
	case errors.Is(err, fs.ErrNotExist):
		d.cfg.Log.Info("no previous boot to measure progress by", "file", d.cfg.BootDuration)
	case err != nil:
		d.cfg.Log.Warn("showing no boot progress", "err", err)
	default:
		d.boot.previous = p.total
		d.frames.replan()
		d.estimate(d.cfg.Clock.Now())
	}
}

// tick is the channel of the next change of the animation or retry of a failing
// screen, nil with neither: the timer only ever wakes the loop for a picture
// that differs or a frame still to show.
func (d *daemon) tick() <-chan time.Time {
	d.frames.animate(d.animating(), d.cfg.Clock)
	if !d.frames.waits() && !d.keyboard.polling() {
		d.frames.disarm()
		return nil
	}
	return d.frames.arm(d.untilNextChange)
}

func (d *daemon) untilNextChange() time.Duration {
	next := d.frames.due()
	if d.keyboard.polling() {
		next = earliest(next, d.keyboard.capsAt)
	}
	if d.frames.ticking {
		if n := d.phasesToNextPicture(); n > 0 {
			next = earliest(next, d.frames.phaseDue(n))
		}
		if f := d.nextFill(); f > 0 {
			next = earliest(next, d.boot.fillDue(f))
		}
	}
	return max(next.Sub(d.cfg.Clock.Now()), 0)
}

func (d *daemon) step() {
	now := d.cfg.Clock.Now()
	phases, retry := d.frames.step(now)
	if retry {
		d.stale = true
	}
	if !d.frames.ticking || d.paused {
		return
	}
	d.state = d.state.Advance(phases)
	d.estimate(now)
}

// stepFade moves a running fade on, as schedule.fadeBy says.
func (d *daemon) stepFade() {
	if !d.state.Fading() || !d.showsPicture() {
		d.frames.stopFade()
		return
	}
	if by, ok := d.frames.fadeBy(d.cfg.Clock.Now(), d.framesShown()); ok {
		d.state = d.state.AdvanceFade(by)
	}
}

func (d *daemon) bootClockRuns() bool {
	return d.boot.known() && !d.state.Updating && !d.state.Prompt.Kind.Asks()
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
		d.state.Progress = d.state.Progress.At(d.boot.fill(now))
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
		d.boot.asked(d.cfg.Clock.Now())
	case was && !is:
		d.boot.answered(d.cfg.Clock.Now())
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
	defer d.frames.timer.Stop()
	d.logos.looping = true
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
				d.term.output(e.output, d.details)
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
		if d.term.graphics && !d.details {
			d.state = d.renderer.Crossfade(d.settled, d.state)
		}
		d.stepFade()
		if d.state != d.settled {
			d.frames.replan()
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
		n, err := d.term.vt.Read(buf)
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
		n, err := d.term.console.Read(buf)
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

func (d *daemon) typed(keys []key.Key) error {
	defer clear(keys)
	if d.inactive {
		return nil
	}
	d.display.LookForMonitor()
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
	d.term.forget()
	d.stale = true
	if len(d.display.Screens()) == 0 {
		if d.details {
			return nil
		}
		d.term.clearScreen()
		return nil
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
	return !d.inactive && d.term.graphics && (d.phasesToNextPicture() > 0 || d.nextFill() > 0)
}

func (d *daemon) showsPicture() bool {
	return d.term.graphics && !d.details && !d.inactive && !d.state.Hidden && len(d.drawn) > 0
}

func (d *daemon) framesShown() bool {
	for _, s := range d.screens {
		if shown, ok := d.drawn[s]; ok && shown.wait == 0 && !s.Shown() {
			return false
		}
	}
	return true
}

func (d *daemon) recordDuration() error {
	if !d.cfg.Mode.boots() || !d.boot.recordable() {
		return nil
	}
	return d.cfg.SaveBootDuration(d.cfg.BootDuration, d.boot.elapsed(d.cfg.Clock.Now()))
}

func (d *daemon) loadKeymap() {
	serial := d.keyboard.nextLoad()
	go func() {
		name, err := d.cfg.LoadKeymap()
		d.post(event{keymap: &keymapLoad{serial: serial, name: name, err: err}})
	}()
}

func (d *daemon) keymapLoaded(k *keymapLoad) {
	if d.keyboard.loaded(k, d.cfg.Log) {
		d.showKeymap()
	}
}

func (d *daemon) showKeymap() {
	d.state.Hints.Keymap = d.keyboard.shown(d.hints)
}

func (d *daemon) followCapsLock(typed bool) {
	if !d.hints || d.term.vt == nil || d.inactive || !d.state.Prompt.Kind.Asks() {
		if d.keyboard.unwatchCaps() {
			d.frames.replan()
		}
		d.state.Hints.CapsLock = false
		return
	}
	now := d.cfg.Clock.Now()
	if !d.keyboard.capsDue(now, typed) {
		return
	}
	if on, err := d.term.vt.CapsLock(); err != nil {
		d.cfg.Log.Warn("reading Caps Lock", "err", err)
	} else {
		d.state.Hints.CapsLock = on
	}
	d.keyboard.capsRead(now)
	d.frames.replan()
}
