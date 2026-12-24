package bar

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// countingToplevels counts the rectangles the windows are given.
type countingToplevels struct {
	appToplevels
	rects *int
}

func (s countingToplevels) windows() []taskWindow {
	out := s.appToplevels.windows()
	for i, w := range out {
		out[i] = countedWindow{w.(app.Toplevel), s.rects}
	}
	return out
}

type countedWindow struct {
	app.Toplevel
	rects *int
}

func (w countedWindow) SetRectangle(host app.Host, r render.Rect) {
	*w.rects++
	w.Toplevel.SetRectangle(host, r)
}

// liveApp runs a lys-ui application on the compositor the test points
// at, with build adding its surfaces on the loop before it runs.
func liveApp(t *testing.T, build func(a *app.Application, out *app.Output) error) *app.Application {
	t.Helper()
	sess, err := app.Connect()
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	a := app.NewApplication(sess)
	if err := build(a, sess.Outputs()[0]); err != nil {
		sess.Close()
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = a.Run()
	}()
	t.Cleanup(func() {
		defer sess.Close()
		a.Invoke(a.Quit)
		waittest.For(t, done, "the application to quit")
	})
	return a
}

// onLiveLoop runs fn on a's loop and waits for it.
func onLiveLoop[T any](a *app.Application, fn func() T) T {
	out := make(chan T, 1)
	a.Invoke(func() { out <- fn() })
	return <-out
}

// lysWMWindow is the lys-wm window with appID.
func lysWMWindow(wm *wmclient.Client, appID string) (wmipc.Window, error) {
	windows, err := wm.Windows(context.Background())
	if err != nil {
		return wmipc.Window{}, err
	}
	for _, w := range windows {
		if w.AppID == appID {
			return w, nil
		}
	}
	return wmipc.Window{}, fmt.Errorf("lys-wm lists no %s window in %+v", appID, windows)
}

// On a real lys-wm, a window minimized through lys-wm shows in the
// module under its app, with its entry as its minimize rectangle; a
// click brings it back focused, and a middle click on it minimized
// again closes it. The rectangles sent stay a handful however many
// layouts run.
func TestTheMinimizedWindowsModuleOnLysWM(t *testing.T) {
	wm := lyswmtest.Headless(t)
	cfg := config.Defaults()
	rects := 0
	var (
		m     *minimizedWindowsModule
		hub   *taskHub
		layer *app.LayerWindow
	)
	shell := liveApp(t, func(a *app.Application, out *app.Output) error {
		if !a.ToplevelsAvailable() {
			return errors.New("lys-wm offers no foreign-toplevel list")
		}
		ctx := newTestContext(t, cfg)
		ctx.App, ctx.Connector = a, out.Name
		hub = newTaskHub(countingToplevels{appToplevels{a}, &rects}, a.Invoke, nil)
		ctx.Tasks = hub
		module, err := newMinimizedWindows(ctx)
		if err != nil {
			return err
		}
		m = module.(*minimizedWindowsModule)
		layer, err = a.NewLayer(app.LayerConfig{Output: out, Layer: app.LayerTop, Anchor: app.AnchorTop, Namespace: "lys-shell-test-bar", Root: widget.NewBox(widget.Row, 0, 0).Append(widget.NewDrawingArea(1, 40), false).Append(m.Root(), false)})
		m.Attach(layer)
		return err
	})
	const probeID = "org.example.Probe"
	probe := startProbeProcess(t, probeID, "probe title")
	var id wmipc.WindowID
	untilNil(t, "the probe on lys-wm", func() error {
		w, err := lysWMWindow(wm, probeID)
		id = w.ID
		return err
	})
	if err := wm.Dispatch(t.Context(), "minimize "+strconv.FormatUint(uint64(id), 10)); err != nil {
		t.Fatal(err)
	}
	untilNil(t, "the minimized probe in the module, named its entry", func() error {
		return onLiveLoop(shell, func() error {
			if len(m.shown) != 1 || m.shown[0].AppID() != probeID {
				return fmt.Errorf("shown %d", len(m.shown))
			}
			e := m.entries[m.shown[0]]
			if e.TooltipText() != "probe title" {
				return fmt.Errorf("tooltip %q", e.TooltipText())
			}
			sent, ok := hub.windows.sent[m.shown[0]]
			if !ok || sent.host != app.Host(layer) || sent.rect != e.Bounds() || sent.rect.Empty() {
				return fmt.Errorf("rectangle %+v, entry %+v", sent, e.Bounds())
			}
			return nil
		})
	})
	shell.Invoke(func() { m.entries[m.shown[0]].ClickAt(widget.Point{}) })
	untilNil(t, "the probe back and focused", func() error {
		w, err := lysWMWindow(wm, probeID)
		if err == nil && (w.Minimized || !w.Focused) {
			err = fmt.Errorf("window %+v", w)
		}
		return err
	})
	untilNil(t, "the module empty again", func() error {
		return onLiveLoop(shell, func() error {
			if len(m.shown) != 0 {
				return fmt.Errorf("shown %d", len(m.shown))
			}
			return nil
		})
	})
	if err := wm.Dispatch(t.Context(), "minimize "+strconv.FormatUint(uint64(id), 10)); err != nil {
		t.Fatal(err)
	}
	untilNil(t, "the probe minimized again", func() error {
		return onLiveLoop(shell, func() error {
			if len(m.shown) != 1 || m.entries[m.shown[0]].Bounds().Empty() {
				return fmt.Errorf("shown %d", len(m.shown))
			}
			return nil
		})
	})
	if probe.exited() {
		t.Fatal("the probe exited before its window was clicked closed")
	}
	shell.Invoke(func() {
		b := m.entries[m.shown[0]].Bounds()
		r := &widget.Router{Root: m.root}
		p := widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
		r.Move(p)
		r.Press(evdev.BTNMiddle, p, 0, widget.NoInputTime)
	})
	waitProbeExit(t, wm, probe, probeID)
	if sent := onLiveLoop(shell, func() int { return rects }); sent > 8 {
		t.Errorf("%d rectangles sent over two minimizes, want a handful", sent)
	}
}

// probeEnv names the app id a re-run of the test binary maps a window
// under, as TestProbeWindow; probeTitleEnv is its title.
const (
	probeEnv      = "LYS_SHELL_TEST_PROBE_APP_ID"
	probeTitleEnv = "LYS_SHELL_TEST_PROBE_TITLE"
)

// probeProcess is the window's own process, as a real app is: done
// closes when it ends, which the compositor closing its window makes it
// do.
type probeProcess struct {
	cmd  *exec.Cmd
	done chan struct{}
	// err is how the process ended; it is written before done closes.
	err error
}

// exited reports whether the process has ended.
func (p *probeProcess) exited() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

// seen is what a wait on the exit was watching.
func (p *probeProcess) seen() string {
	if !p.exited() {
		return fmt.Sprintf("probe process %d still running", p.cmd.Process.Pid)
	}
	return fmt.Sprintf("probe process %d exited: %v", p.cmd.Process.Pid, p.err)
}

// startProbeProcess maps a window under appID from a process of its
// own, as a real app is, and returns it; done closes when that process
// ends, which it does when the compositor closes the window.
func startProbeProcess(t *testing.T, appID, title string) *probeProcess {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestProbeWindow$")
	cmd.Env = append(os.Environ(), probeEnv+"="+appID, probeTitleEnv+"="+title)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	probe := &probeProcess{cmd: cmd, done: make(chan struct{})}
	go func() {
		probe.err = cmd.Wait()
		close(probe.done)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-probe.done
	})
	return probe
}

// waitProbeExit waits for the probe's own process to end, which its
// closed window makes it do, and names what it saw when it does not: the
// process is the event, and the slow limit only stops a hang, since the
// probe is another process on a machine running a whole gate.
func waitProbeExit(t testing.TB, wm *wmclient.Client, probe *probeProcess, appID string) {
	t.Helper()
	waittest.UntilShowingSlow(t, probe.exited, "the probe to exit once its window closed", func() string {
		var b strings.Builder
		b.WriteString(probe.seen())
		b.WriteByte('\n')
		if w, err := lysWMWindow(wm, appID); err == nil {
			fmt.Fprintf(&b, "lys-wm still lists %s: %+v\n", appID, w)
		} else {
			fmt.Fprintf(&b, "lys-wm: %v\n", err)
		}
		return b.String()
	})
}

// TestProbeWindow is the probe startProbeProcess runs: one window until
// the compositor closes it. Run directly it does nothing.
func TestProbeWindow(t *testing.T) {
	appID := os.Getenv(probeEnv)
	if appID == "" {
		t.Skip("the probe window runs only under startProbeProcess")
	}
	sess, err := app.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	a := app.NewApplication(sess)
	if _, err := a.NewWindow(app.WindowConfig{Title: os.Getenv(probeTitleEnv), AppID: appID, Root: widget.NewDrawingArea(200, 200)}); err != nil {
		t.Fatal(err)
	}
	if err := a.Run(); err != nil && !errors.Is(err, app.ErrClosed) {
		t.Fatal(err)
	}
}

// On a real lys-wm, an auto-hiding dock shows the probe's app running,
// hides while the probe's tile covers it, reveals once the probe is
// minimized, marked so, and a click on its entry brings the probe back
// focused, which covers and hides the dock again: two hides and one
// reveal, with the probe's rectangle on its dock entry.
func TestTheDockOnLysWM(t *testing.T) {
	wm := lyswmtest.Headless(t)
	cfg := config.DefaultsDock()
	cfg.AutoHide = true
	const probeID = "org.example.DockProbe"
	var (
		d   *dock
		hub *taskHub
	)
	geometry, err := lyswm.WatchWindows(t.Context(), wm, geometryChanges...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(geometry.Close)
	rects := 0
	shell := liveApp(t, func(a *app.Application, out *app.Output) error {
		ctx := newTestContext(t, config.Defaults())
		ctx.App, ctx.Connector = a, out.Name
		hub = newTaskHub(countingToplevels{appToplevels{a}, &rects}, a.Invoke, nil)
		hub.followGeometry(geometry, geometry.Ticks(), a.Invoke)
		ctx.Tasks = hub
		d = newDock(ctx, cfg, out, loopAfter(a))
		layer, err := a.NewLayer(app.LayerConfig{Output: out, Layer: app.LayerTop, Anchor: dockSideOf(cfg.Edge).anchor, Keyboard: app.KeyboardNone, Namespace: "lys-shell-test-dock", Root: d.surface})
		d.attach(layer)
		return err
	})
	type state struct {
		hidden            bool
		hides, reveals    int
		running, minimize bool
	}
	read := func() state {
		return onLiveLoop(shell, func() state {
			s := state{hidden: d.hide.hidden, hides: d.hide.hides, reveals: d.hide.reveals}
			if e := d.entries[probeID]; e != nil {
				s.running, s.minimize = e.HasClass("running"), e.HasClass("minimized")
			}
			return s
		})
	}
	if s := read(); s.hidden {
		t.Fatal("the dock hides with no window open")
	}
	startProbeProcess(t, probeID, "dock probe")
	untilNil(t, "the probe running on the dock, covering and hiding it", func() error {
		if s := read(); !s.running || !s.hidden || s.hides != 1 {
			return fmt.Errorf("%+v", s)
		}
		return nil
	})
	w, err := lysWMWindow(wm, probeID)
	if err != nil {
		t.Fatal(err)
	}
	if err := wm.Dispatch(t.Context(), "minimize "+strconv.FormatUint(uint64(w.ID), 10)); err != nil {
		t.Fatal(err)
	}
	untilNil(t, "the dock revealed with the probe marked minimized", func() error {
		if s := read(); s.hidden || !s.minimize || s.reveals != 1 {
			return fmt.Errorf("%+v", s)
		}
		return nil
	})
	untilNil(t, "the probe's rectangle on its dock entry", func() error {
		return onLiveLoop(shell, func() error {
			e := d.entries[probeID]
			for win, sent := range hub.windows.sent {
				if win.AppID() == probeID && sent.rect == e.Bounds() && !sent.rect.Empty() {
					return nil
				}
			}
			return fmt.Errorf("sent %+v, entry %+v", hub.windows.sent, e.Bounds())
		})
	})
	shell.Invoke(func() { d.entries[probeID].ClickAt(widget.Point{}) })
	untilNil(t, "the probe back and focused", func() error {
		w, err := lysWMWindow(wm, probeID)
		if err == nil && (w.Minimized || !w.Focused) {
			err = fmt.Errorf("window %+v", w)
		}
		return err
	})
	untilNil(t, "the dock hidden again", func() error {
		if s := read(); !s.hidden || s.hides != 2 || s.reveals != 1 {
			return fmt.Errorf("%+v", s)
		}
		return nil
	})
}

// On a real lys-wm, a dock surface that does not auto-hide reserves its
// thickness, so a tiled window ends above it; rebuilt to auto-hide on
// the same surface, it reserves nothing and the window takes the whole
// output again.
func TestTheDockSurfaceReservesItsEdgeUnlessItAutoHides(t *testing.T) {
	wm := lyswmtest.Headless(t)
	cfg := config.DefaultsDock()
	cfg.Enabled = true
	var (
		window surfaceLayer[config.DockConfig]
		output *app.Output
	)
	shell := liveApp(t, func(a *app.Application, out *app.Output) error {
		ctx := newTestContext(t, config.Defaults())
		ctx.App, ctx.loop = a, a
		ctx.Tasks = newTaskHub(appToplevels{a}, a.Invoke, nil)
		output = out
		var err error
		window, err = (&dockHost{app: a, rt: &barRuntime{ctx: ctx}, after: loopAfter(a)}).open(out, cfg)
		return err
	})
	const probeID = "org.example.TiledProbe"
	startProbeProcess(t, probeID, "tiled")
	height := func() (int, error) {
		w, err := lysWMWindow(wm, probeID)
		return w.Rect.Y + w.Rect.Height, err
	}
	full := int(onLiveLoop(shell, func() int32 { return output.LogicalH }))
	var reserved int
	untilNil(t, "the tiled probe ending above the dock", func() error {
		bottom, err := height()
		thick := onLiveLoop(shell, func() int { return window.(*dockWindow).dock.thickness() })
		if err == nil && (thick == 0 || bottom > full-thick) {
			err = fmt.Errorf("the probe reaches %d of %d past a %dpx dock", bottom, full, thick)
		}
		reserved = full - bottom
		return err
	})
	cfg.AutoHide = true
	if err := onLiveLoop(shell, func() error { return window.Rebuild(cfg) }); err != nil {
		t.Fatal(err)
	}
	untilNil(t, "the probe over the whole output again", func() error {
		bottom, err := height()
		if err == nil && full-bottom >= reserved {
			err = fmt.Errorf("the probe still ends at %d of %d", bottom, full)
		}
		return err
	})
	shell.Invoke(window.Close)
}
