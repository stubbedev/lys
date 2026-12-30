// Package greeter is `lys-login greet`: the login screen in its greeter
// mode, as a greetd greeter. It runs as the single client of the lys-wm
// kiosk the display manager or `lys-login kiosk` starts, drives the login
// over the greetd IPC socket, and exits once the chosen session starts.
package greeter

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/desktop/logging"
	"github.com/stubbedev/lys/desktop/outputsize"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/lockview"
	"github.com/stubbedev/lys/desktop/shell/reveal"
	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wallclock"
	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/login/cursorrecord"
	"github.com/stubbedev/lys/login/internal/auth"
	"github.com/stubbedev/lys/login/internal/greeterstate"
	"github.com/stubbedev/lys/login/internal/layouts"
	"github.com/stubbedev/lys/login/program"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// Run shows the greeter until greetd starts a session (or the window
// closes): one fullscreen window on the kiosk compositor.
func Run(init Init) error {
	// lys-ui draws the cursor client-side from the XCURSOR_* theme: set
	// the resolved one before connecting.
	if err := ApplyCursor(cursorrecord.Resolve(init.Config.Login.Greeter, detectLastCursor(init))); err != nil {
		log.Printf("greeter: %v", err)
	}

	// The stylesheet's font families and weights resolve through the
	// system store, as in the shell (the clock's 700 weight).
	widget.SetFaceResolver(apptheme.FontResolver)
	if err := installIcons(); err != nil {
		log.Printf("greeter: %v", err)
	}
	app.SetLogger(logging.Library())
	sess, err := app.Connect()
	if err != nil {
		return fmt.Errorf("greeter: connect: %w", err)
	}
	defer sess.Close()
	tinting, stopTint := context.WithCancel(context.Background())
	defer stopTint()
	go liveNightTint(init.Config.Nightlight, time.Duration(init.Config.Animations.DurationFor(config.AnimLock, config.Entering))*time.Millisecond).run(tinting)
	backdrops, err := lockview.SystemBackdrops()
	if err != nil {
		log.Printf("greeter: every start makes the background anew: %v", err)
	}
	var backdropMem memory.Shared
	prepared := backdrops.Start(&backdropMem, init.Config.Login, init.Config.Wallpaper.Wallpaper, outputsize.Devices(sess.Outputs()))
	defer func() {
		if err := prepared.Discard(); err != nil {
			log.Printf("greeter: freeing the background never shown: %v", err)
		}
	}()
	icons := iconPreload{scales: outputScales(sess.Outputs())}
	defer icons.wait()
	icons.start(preloadButtonIcons)
	a := app.NewApplication(sess)
	a.SetPopoverMotion(reveal.PopoverMotion(init.Config.Animations))
	scaleText := followTextScale(a)
	a.SetAccessibility(app.A11yOff)
	readerPath, readerFound := screenReaderPath(init.Config.Login.Greeter.ScreenReader)
	var screenReaders readers
	defer screenReaders.wait()

	family := init.Config.General.FontSans
	base, err := app.Font(family, 16)
	if err != nil {
		return fmt.Errorf("greeter: font %q: %w", family, err)
	}
	font := app.FontFallback(base)

	wall, err := wallclock.NewSystemClock(a.Invoke, wallclock.LocaltimePath)
	if err != nil {
		return fmt.Errorf("greeter: %w", err)
	}
	defer func() {
		if err := wall.Close(); err != nil {
			log.Printf("greeter: close the clock: %v", err)
		}
	}()
	var power systemPower
	defer power.close()
	var win *app.Window
	var held widget.Widget
	home := homeOutput(sess.Outputs())
	wm := wmclient.Session(os.Getenv)
	sheet := Stylesheet(init.Config)
	s := newScreen(init, font, sheet, deps{
		connect: func(start auth.Start) (auth.Conversation, error) {
			return auth.NewGreetdFromEnv(start)
		},
		spawn: func(conv auth.Conversation, username string, onEvent func(auth.Event)) authHandle {
			return auth.Spawn(conv, username, onEvent)
		},
		invoke: a.Invoke,
		focus: func(w widget.Widget) {
			if win == nil {
				return
			}
			if err := win.SetFocus(w); err != nil {
				log.Printf("greeter: cannot focus %T: %v", w, err)
				return
			}
			held = w
		},
		focused:      func() widget.Widget { return held },
		keyboardHeld: func() bool { return sess.KeyboardFocus() != nil },
		quit:         a.Quit,
		whenPresented: func(fn func()) error {
			if win == nil {
				return errors.New("greeter: no window to present")
			}
			return win.WhenPresented(fn)
		},
		rendererSettled: a.WhenRendererSettled,
		after:           time.After,
		wall:            wall,
		now:             wall.Now,
		saveLast:        greeterstate.SaveLast,
		power:           power.press,
		backdrops:       backdrops,
		prepared:        prepared,
		offLoop:         func(fn func()) { go fn() },
		outputs:         func() []image.Point { return outputsize.Devices(sess.Outputs()) },
		forget:          a.ForgetImage,
		loadAvatar:      imagedecode.Open,
		outputScale:     func() int { return lockview.MaxScale(sess.Outputs()) },
		frameOutputs:    func() []splashframe.Output { return handOverOutputs(sess.Outputs()) },
		saveFrame:       splashframe.SaveGreeterFrame,
		nextLayout:      layouts.Switcher("greeter", wm),
		labelLayouts:    layouts.LabeledOnSystem,
		splash:          loadSplashFrame,
		windowOutput:    func() string { return windowOutput(win, home) },
		a11y: a11yDeps{
			readerFound:  readerFound,
			startReader:  screenReaders.start(a, readerPath),
			textScale:    scaleText,
			highContrast: widget.SetMediaContrast,
			dispatch:     wmDispatch(wm),
			popover:      openPopover,
		},
	})
	defer s.end()
	icons.start(s.prompt.PreloadIcons)
	win, err = a.NewWindow(windowConfig(s.root, init.OnPresented, s.captureKey, s.outputChanged))
	if err != nil {
		return err
	}
	win.FullscreenOn(home)
	var covers covering
	defer covers.end()
	s.start()
	err = covers.startAfter(win.WhenPresented, s.markPresented, func() func() {
		cover := func(out *app.Output) {
			if _, err := a.NewLayer(s.handOverCoverOn(out, font, sheet)); err != nil {
				log.Printf("greeter: cover output %s: %v", out.Name, err)
			}
		}
		return coverOutputs(coverable(sess), cover)
	})
	if err != nil {
		return fmt.Errorf("greeter: wait for the first frame: %w", err)
	}
	s.clock.Arm()
	defer s.clock.Stop()
	var stopAnnouncing func()
	stopAnnouncing = a.Every(time.Second, func() {
		s.announceReady()
		if s.announced {
			stopAnnouncing()
		}
	})
	a.OnLocks(func(l app.Locks) { s.setCapsLock(l.Caps) })
	a.OnKeyboardLayout(s.layouts.Set)
	s.applyDebugOps(os.Getenv("LYS_SHELL_GREETER_DEBUG"), func(d time.Duration, fn func()) {
		time.AfterFunc(d, func() { a.Invoke(fn) })
	})
	log.Printf("lys-greeter starting (%d sessions)", len(init.Sessions))
	icons.wait()
	err = a.Run()
	if err == app.ErrClosed { //nolint:errorlint // the loop's sentinel
		return nil
	}
	return err
}

type covering struct {
	stop func()
}

func (c *covering) startAfter(whenPresented func(func()) error, presented func(), start func() (stop func())) error {
	return whenPresented(func() {
		presented()
		c.stop = start()
	})
}

func (c *covering) end() {
	if c.stop != nil {
		c.stop()
	}
}

// outputsToCover are the outputs a layer can cover: those listed now, and
// those reported later.
type outputsToCover interface {
	Outputs() []*app.Output
	WatchOutputs(added, removed func(*app.Output)) (stop func())
}

// layerSession is a compositor session whose outputs a layer covers once
// it offers a layer shell.
type layerSession interface {
	outputsToCover
	LayerShell() *wlr.ZwlrLayerShellV1
}

// coverable is the outputs sess's layers can cover: none on a compositor
// without a layer shell, whose outputs only the greeter's window covers.
func coverable(sess layerSession) outputsToCover {
	if sess.LayerShell() == nil {
		log.Printf("greeter: the compositor has no layer shell, so only the greeter's window covers its outputs")
		return noOutputs{}
	}
	return sess
}

// noOutputs is a set of outputs that is empty and stays so.
type noOutputs struct{}

func (noOutputs) Outputs() []*app.Output { return nil }

func (noOutputs) WatchOutputs(_, _ func(*app.Output)) func() { return func() {} }

// coverOutputs covers every output listed, and every one reported later,
// with the hand-over cover: each takes the splash's held frame over on its
// own output and joins the dissolve under way if it has begun.
func coverOutputs(outputs outputsToCover, cover func(*app.Output)) (stop func()) {
	for _, out := range outputs.Outputs() {
		cover(out)
	}
	return outputs.WatchOutputs(cover, nil)
}

func homeOutput(outputs []*app.Output) *app.Output {
	if len(outputs) == 0 {
		return nil
	}
	return outputs[0]
}

func windowOutput(win *app.Window, home *app.Output) string {
	if win != nil {
		if on := win.Outputs(); len(on) > 0 {
			return on[0].Name
		}
	}
	if home == nil {
		return ""
	}
	return home.Name
}

func windowConfig(root widget.Widget, onPresented func(), capture func(app.Accel) bool, onOutputs func()) app.WindowConfig {
	cfg := app.WindowConfig{
		KeyCapture: capture,
		OnOutputs:  onOutputs,
		Title:      program.Greeter,
		AppID:      "dev.stubbe.lys.greeter",
		Root:       root,
		Background: render.RGB(0, 0, 0),
	}
	if onPresented != nil {
		cfg.OnPresented = func() { go onPresented() }
	}
	return cfg
}

// applyDebugOps is the dev-harness hook (LYS_SHELL_GREETER_DEBUG):
// comma-separated "popup" opens the session picker and
// "login=<user>:<pass>" fills the form and submits, each a second in.
// greetd never forwards the variable, so production never sees it.
func (s *screen) applyDebugOps(spec string, after func(time.Duration, func())) {
	if spec == "" {
		return
	}
	for op := range strings.SplitSeq(spec, ",") {
		if op == "popup" {
			after(time.Second, s.drop.Open)
			continue
		}
		login, ok := strings.CutPrefix(op, "login=")
		if !ok {
			continue
		}
		user, pass, ok := strings.Cut(login, ":")
		if !ok {
			continue
		}
		after(time.Second, func() {
			s.prompt.Username.SetText(user)
			s.submit(pass)
		})
	}
}

// Stylesheet is install_css: the compiled stylesheet and the configured
// palette's theme, at the bundle's priority, with lys-ui's theme
// installed from the same palette. The greeter carries no user styles:
// pre-login there is no user.
func Stylesheet(cfg *config.Config) *widget.Stylesheet {
	palette, p, err := resolvePalette(cfg.Styling.ActivePalette())
	if err != nil {
		log.Printf("%v; showing the default lys-shell palette", err)
	}
	apptheme.InstallWidgetTheme(p, cfg)
	return widget.NewStylesheet(styling.BundleCSS(cfg, palette, p), apptheme.Priority)
}

func resolvePalette(configured config.Palette) (config.Palette, *colors.Palette, error) {
	p, err := colors.PaletteFromHex(configured)
	if err == nil {
		return configured, p, nil
	}
	fallback := tokens.LysShell()
	p, fallbackErr := colors.PaletteFromHex(fallback)
	if fallbackErr != nil {
		panic(fmt.Sprintf("greeter: the default lys-shell palette: %v", fallbackErr))
	}
	return fallback, p, fmt.Errorf("greeter: resolve the configured palette: %w", err)
}

// systemPower runs the power buttons' actions through logind, which
// allows each for the active local session, on one system bus
// connection: dialled on the first press, again after a failed dial, and
// dropped by close.
type systemPower struct {
	mu   sync.Mutex
	conn *dbus.Conn
}

func (p *systemPower) press(action logind.PowerAction) {
	if err := p.run(action); err != nil {
		log.Printf("greeter: %v", err)
	}
}

func (p *systemPower) run(action logind.PowerAction) error {
	m, err := p.manager()
	if err != nil {
		return fmt.Errorf("power action %s: %w", action, err)
	}
	if err := m.Power(context.Background(), action); err != nil {
		return fmt.Errorf("power action %s: %w", action, err)
	}
	return nil
}

func (p *systemPower) manager() (logind.Manager, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.conn == nil {
		conn, err := logind.Dial(context.Background())
		if err != nil {
			return logind.Manager{}, err
		}
		p.conn = conn
	}
	return logind.NewManager(p.conn), nil
}

func (p *systemPower) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.conn != nil {
		_ = p.conn.Close()
		p.conn = nil
	}
}
