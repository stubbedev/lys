package harness

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/backend/nested"
	"github.com/stubbedev/lys/wm/internal/binds"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/data"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/seat"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/spawn"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/wm"
)

type nestedLysWM struct {
	t       *testing.T
	host    *Harness
	loop    *loop.Loop
	backend *nested.Backend
	comp    *compositor.Compositor
	dir     string
	display string
}

func startNested(t *testing.T, host *Harness) *nestedLysWM {
	t.Helper()
	return startNestedWith(t, host, func(*compositor.Config) {})
}

func startNestedWith(t *testing.T, host *Harness, configure func(*compositor.Config)) *nestedLysWM {
	t.Helper()
	return startNestedOn(t, host, nested.Soft, configure)
}

func startNestedOn(t *testing.T, host *Harness, renderer nested.Renderer, configure func(*compositor.Config)) *nestedLysWM {
	t.Helper()
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	return startNestedIn(t, host, l, renderer, configure)
}

type heldNestedLysWM struct {
	*nestedLysWM
	clock *loop.Manual
}

func startNestedHeld(t *testing.T, host *Harness, configure func(*compositor.Config)) heldNestedLysWM {
	t.Helper()
	l, clock, err := loop.NewManual(loop.Monotonic())
	if err != nil {
		t.Fatal(err)
	}
	return heldNestedLysWM{startNestedIn(t, host, l, nested.Soft, configure), clock}
}

func (n heldNestedLysWM) advance(d time.Duration) {
	n.t.Helper()
	n.do(func(*compositor.Compositor) error {
		n.clock.Set(n.clock.Now() + d)
		return nil
	})
}

func startNestedIn(t *testing.T, host *Harness, l *loop.Loop, renderer nested.Renderer, configure func(*compositor.Config)) *nestedLysWM {
	t.Helper()
	n := &nestedLysWM{t: t, host: host, loop: l, dir: testenv.SocketDir(t)}
	b, err := nested.New(n.loop, host.Socket(), nested.Options{Renderer: renderer})
	if err != nil {
		t.Fatal(err)
	}
	n.backend = b
	display, err := server.New(n.loop, server.Options{Now: time.Now, RuntimeDir: n.dir, Report: func(err error) { t.Error(err) }})
	if err != nil {
		t.Fatal(err)
	}
	n.display = display.Name()
	spawner, err := spawn.Start()
	if err != nil {
		t.Fatal(err)
	}
	cfg := compositor.PlainConfig(testenv.Keymap(t), testenv.Font(t), testenv.Report(t))
	cfg.Report = func(err error) { t.Errorf("nested lys-wm reported: %v", err) }
	cfg.Hooks.Spawner = spawner
	configure(&cfg)
	if n.comp, err = compositor.New(n.loop, display, b, cfg); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- n.loop.Run() }()
	t.Cleanup(func() {
		if err := n.loop.Post(func() error { n.loop.Stop(); return nil }); err != nil {
			t.Error(err)
		}
		if err := <-done; err != nil && !errors.Is(err, nested.ErrClosed) {
			t.Error(err)
		}
		if err := errors.Join(display.Close(), n.comp.Close(), spawner.Close(), b.Close(), n.loop.Close()); err != nil {
			t.Error(err)
		}
	})
	return n
}

func (n *nestedLysWM) do(f func(c *compositor.Compositor) error) {
	n.t.Helper()
	result := make(chan error, 1)
	if err := n.loop.Post(func() error {
		result <- f(n.comp)
		return nil
	}); err != nil {
		n.t.Fatal(err)
	}
	if err := <-result; err != nil {
		n.t.Fatal(err)
	}
}

func (n *nestedLysWM) eventually(what string, cond func(c *compositor.Compositor) bool) {
	n.t.Helper()
	waittest.Until(n.t, n.holds(cond), "the nested lys-wm to show "+what)
}

func (n *nestedLysWM) eventuallySlow(what string, cond func(c *compositor.Compositor) bool) {
	n.t.Helper()
	waittest.UntilSlow(n.t, n.holds(cond), "the nested lys-wm to show "+what)
}

func (n *nestedLysWM) holds(cond func(c *compositor.Compositor) bool) func() bool {
	return func() bool {
		n.t.Helper()
		var ok bool
		n.do(func(c *compositor.Compositor) error {
			ok = cond(c)
			return nil
		})
		return ok
	}
}

func (n *nestedLysWM) run(binary string, args ...string) *Client {
	n.t.Helper()
	return n.host.RunOn(n.dir, n.display, binary, args...)
}

func nestedToplevels(want int) func(c *compositor.Compositor) bool {
	return func(c *compositor.Compositor) bool {
		return mappedToplevels(want)(nil, c)
	}
}

func TestNestedKeyboardRepeatComesFromTheHost(t *testing.T) {
	t.Parallel()
	const rate, delayMS = 30, 250
	delay, interval := delayMS*time.Millisecond, time.Second/rate
	var off compositor.Config
	host := StartWith(t, func(cfg *compositor.Config) {
		cfg.Seat.RepeatRate, cfg.Seat.RepeatDelay = rate, delayMS
		off = *cfg
		off.Seat.RepeatRate = 0
	}, small)
	fired := 0
	n := startNestedHeld(t, host, func(cfg *compositor.Config) {
		withBinds(t, bindSpec{chord: "SUPER + L", action: "reload", flags: binds.Flags{Repeating: true}})(cfg)
		cfg.Hooks.Reload = func() func() error {
			return func() error {
				fired++
				return nil
			}
		}
	})
	host.EventuallySlow("the nested lys-wm window", mappedToplevels(1))
	c := testclient.Connect(t, filepath.Join(n.dir, n.display))
	_, in := c.Seat()
	c.DispatchUntil("the host's repeat info", func() bool { return in.Repeat == [2]int32{rate, delayMS} })
	firedTimes := func(want int) {
		t.Helper()
		n.eventually(fmt.Sprintf("the bind's %d firing", want), func(*compositor.Compositor) bool { return fired >= want })
		n.do(func(c *compositor.Compositor) error {
			if fired != want || c.ReloadPending() {
				return fmt.Errorf("the bind fired %d times, pending %v, want %d", fired, c.ReloadPending(), want)
			}
			return nil
		})
	}

	host.key(evdev.KeyLeftMeta, true)
	host.key(evdev.KeyL, true)
	firedTimes(1)
	n.advance(delay - time.Millisecond)
	firedTimes(1)
	n.advance(time.Millisecond)
	firedTimes(2)
	n.advance(interval)
	firedTimes(3)
	host.key(evdev.KeyL, false)
	host.key(evdev.KeyLeftMeta, false)

	host.Do(func(_ *headless.Backend, comp *compositor.Compositor) error { return comp.Reconfigure(off) })
	c.DispatchUntil("the host turning key repeat off", func() bool { return in.Repeat == [2]int32{0, delayMS} })
	host.key(evdev.KeyLeftMeta, true)
	host.key(evdev.KeyL, true)
	firedTimes(4)
	n.advance(delay)
	n.advance(time.Second)
	firedTimes(4)
	host.key(evdev.KeyL, false)
	host.key(evdev.KeyLeftMeta, false)
}

func TestNestedLysWMHidesTheHostCursor(t *testing.T) {
	t.Parallel()
	host := Start(t, small)
	startNested(t, host)
	host.Eventually("the nested window under the pointer with no host cursor", func(_ *headless.Backend, c *compositor.Compositor) bool {
		return c.Seat().PointerFocus() != nil && c.Seat().Cursor() == seat.HiddenCursor{}
	})
}

func TestNestedSessionWithRealClients(t *testing.T) {
	t.Setenv("GOELM_DEBUG", "demo")
	host := Start(t, desktop)
	n := startNested(t, host)
	host.EventuallySlow("the nested lys-wm window", mappedToplevels(1))
	n.do(func(c *compositor.Compositor) error {
		return c.SetOutputScale(c.Outputs()[0].Backend(), 180)
	})

	typed := filepath.Join(t.TempDir(), "typed")
	terminal := n.run("alacritty-swrast", "-e", "sh", "-c", `read -r line; printf %s "$line" > "$0"`, typed)
	n.eventuallySlow("alacritty to map", nestedToplevels(1))
	n.eventually("alacritty to take the keyboard", func(c *compositor.Compositor) bool {
		return c.Seat().Focus() == c.Toplevels()[0].Surface()
	})
	host.tap(evdev.KeyE, evdev.KeyC, evdev.KeyH, evdev.KeyO, evdev.KeyEnter)
	terminal.Wait(t)
	got, err := os.ReadFile(typed)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "echo" {
		t.Fatalf("alacritty read %q from the host keyboard, want echo", got)
	}
	n.eventually("alacritty gone", func(c *compositor.Compositor) bool { return len(c.Toplevels()) == 0 })

	hello := n.run("lys-ui-hello")
	hello.Expect(t, "demo: mapped")
	n.eventually("lys-ui-hello to map", nestedToplevels(1))
	host.click(0, 900, 500, evdev.BTNRight)
	hello.Expect(t, "demo: menu open")
	n.eventually("the menu with the keyboard", func(c *compositor.Compositor) bool {
		popups := c.Toplevels()[0].Popups()
		return len(popups) == 1 && popups[0].Mapped() && c.Seat().Focus() == popups[0].Surface()
	})

	host.tap(evdev.KeyEsc)
	n.eventually("the menu closed by escape", func(c *compositor.Compositor) bool {
		return len(c.Toplevels()[0].Popups()) == 0 && c.Seat().Focus() == c.Toplevels()[0].Surface()
	})

	n.run("wl-copy", "--foreground", "nested clipboard")
	n.eventually("the copied selection", func(c *compositor.Compositor) bool { return c.Selection(data.Clipboard) })
	if out := n.run("wl-paste", "--no-newline").Wait(t); out != "nested clipboard" {
		t.Fatalf("wl-paste printed %q", out)
	}
}

func (n *nestedLysWM) state() wm.State {
	var s wm.State
	n.do(func(c *compositor.Compositor) error {
		s = c.WM()
		return nil
	})
	return s
}

func placementsOf(s wm.State) map[wm.WindowID]wm.Placement {
	out := map[wm.WindowID]wm.Placement{}
	for _, p := range s.Arrange(wm.Spacing{}).Windows {
		out[p.ID] = p
	}
	return out
}

func (h *Harness) chord(keys ...uint32) {
	for _, k := range keys {
		h.key(k, true)
	}
	for _, k := range slices.Backward(keys) {
		h.key(k, false)
	}
}

func TestNestedTilingSession(t *testing.T) {
	t.Parallel()
	host := Start(t, desktop)
	n := startNestedWith(t, host, func(cfg *compositor.Config) {
		specs := []bindSpec{
			{chord: "SUPER + Return", action: "exec alacritty-swrast"},
			{chord: "SUPER + CTRL + Return", action: "exec alacritty-swrast --title float-me"},
			{chord: "SUPER + Left", action: "focus left"},
			{chord: "SUPER + Right", action: "focus right"},
			{chord: "SUPER + SHIFT + Right", action: "move right"},
			{chord: "SUPER + W", action: "makegroup tab"},
			{chord: "SUPER + T", action: "togglefloating"},
			{chord: "SUPER + 1", action: "workspace 1"},
			{chord: "SUPER + 2", action: "workspace 2"},
		}
		withBinds(t, specs...)(cfg)
		cfg.Rules = []wm.Rule{{Match: wm.Match{Title: regexp.MustCompile(`^float-me$`)}, Mode: wm.RuleFloat, Size: wm.Px(300, 200)}}
	})
	host.EventuallySlow("the nested lys-wm window", mappedToplevels(1))
	mapped := func(want int) {
		t.Helper()
		n.eventually(fmt.Sprintf("%d windows", want), func(c *compositor.Compositor) bool {
			count := 0
			for _, tl := range c.Toplevels() {
				if tl.Mapped() {
					count++
				}
			}
			return count == want
		})
	}
	ids := func() []wm.WindowID {
		var out []wm.WindowID
		for _, ws := range n.state().Workspaces() {
			out = append(out, ws.Tree.Windows()...)
		}
		return out
	}

	for i := range 3 {
		host.chord(evdev.KeyLeftMeta, evdev.KeyEnter)
		mapped(i + 1)
	}
	p := placementsOf(n.state())
	w := ids()
	if p[w[0]].Rect.Dx() < 400 || p[w[0]].Rect.Max.X != p[w[1]].Rect.Min.X || p[w[1]].Rect.Max.X != p[w[2]].Rect.Min.X {
		t.Fatalf("three terminals do not split the output side by side: %v", p)
	}

	host.chord(evdev.KeyLeftMeta, evdev.KeyEnter)
	mapped(4)
	p = placementsOf(n.state())
	w = ids()
	if p[w[3]].Rect.Min.X != p[w[2]].Rect.Min.X || p[w[3]].Rect.Min.Y == p[w[2]].Rect.Min.Y {
		t.Fatalf("autotile did not stack the fourth terminal under the third: %v", p)
	}

	host.chord(evdev.KeyLeftMeta, evdev.KeyLeft)
	n.eventually("focus left from the stacked column", func(c *compositor.Compositor) bool {
		f, _ := c.WM().Focused()
		return f == w[1]
	})
	host.chord(evdev.KeyLeftMeta, evdev.KeyLeftShift, evdev.KeyRight)
	n.eventually("the second terminal moved into the stacked column", func(c *compositor.Compositor) bool {
		p := placementsOf(c.WM())
		return p[w[1]].Rect.Min.X == p[w[3]].Rect.Min.X
	})

	host.chord(evdev.KeyLeftMeta, evdev.KeyW)
	n.eventually("a tab group", func(c *compositor.Compositor) bool { return len(c.WM().Arrange(wm.Spacing{TabBar: 20}).TabBars) == 1 })

	host.chord(evdev.KeyLeftMeta, evdev.KeyT)
	n.eventually("the focused terminal floating", func(c *compositor.Compositor) bool {
		f, _ := c.WM().Focused()
		return placementsOf(c.WM())[f].Layer == wm.LayerFloating
	})

	host.chord(evdev.KeyLeftMeta, evdev.Key2)
	n.eventually("workspace 2", func(c *compositor.Compositor) bool { return c.WM().Outputs()[0].Active == 2 })
	host.chord(evdev.KeyLeftMeta, evdev.KeyLeftCtrl, evdev.KeyEnter)
	mapped(5)
	n.eventually("the rule-floated terminal", func(c *compositor.Compositor) bool {
		for _, pl := range c.WM().Arrange(wm.Spacing{}).Windows {
			if pl.Layer == wm.LayerFloating && pl.Visible && pl.Rect.Size() == image.Pt(302, 202) {
				return true
			}
		}
		return false
	})
	host.chord(evdev.KeyLeftMeta, evdev.Key1)
	n.eventually("workspace 1", func(c *compositor.Compositor) bool { return c.WM().Outputs()[0].Active == 1 })
}

func TestNestedLysWMRendersWithVulkan(t *testing.T) {
	testenv.VulkanDMABUFs(t)
	host := StartVulkan(t, func(*compositor.Config) {}, desktop)
	n := startNestedOn(t, host, nested.Vulkan, func(*compositor.Config) {})
	host.EventuallySlow("the nested lys-wm window", mappedToplevels(1))
	c := testclient.Connect(t, filepath.Join(n.dir, n.display))
	w := c.Window("nested on Vulkan", testclient.Fill(0, 0, 0xff))
	w.AwaitMapped("the window to map")
	n.eventually("the window in the nested lys-wm", nestedToplevels(1))
	const x, y = 100, 100
	host.EventuallySlow("the nested window through Vulkan and the host", showing(x, y, [3]byte{0xff, 0, 0}))
	w.Stop()
	refill(t, c, w, testclient.Fill(0, 0xff, 0))
	host.Eventually("the next frame through both buffers of the chain", showing(x, y, [3]byte{0, 0xff, 0}))
}

func refill(t *testing.T, c *testclient.Client, w *testclient.Window, paint testclient.Painter) {
	t.Helper()
	buf := c.Buffer(w.Size, 0, paint)
	if err := errors.Join(w.Surface.Attach(buf, 0, 0), w.Surface.DamageBuffer(0, 0, int32(w.Size.X), int32(w.Size.Y)), w.Surface.Commit(), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
}

func TestNestedLysWMRendersWithVulkanIntoTheHostsBuffersAfterAGPUReset(t *testing.T) {
	testenv.VulkanDMABUFs(t)
	host := StartVulkan(t, func(*compositor.Config) {}, desktop)
	got := &reports{}
	n := startNestedOn(t, host, nested.Vulkan, func(cfg *compositor.Config) { cfg.Report = got.report })
	host.EventuallySlow("the nested lys-wm window", mappedToplevels(1))
	c := testclient.Connect(t, filepath.Join(n.dir, n.display))
	w := c.Window("nested through a reset", testclient.Fill(0, 0, 0xff))
	w.AwaitMapped("the window to map")
	n.eventually("the window in the nested lys-wm", nestedToplevels(1))
	const x, y = 100, 100
	host.EventuallySlow("the nested window before the reset", showing(x, y, [3]byte{0xff, 0, 0}))
	w.Stop()
	n.do(func(*compositor.Compositor) error {
		n.backend.Renderer().LoseDevice()
		return nil
	})
	for _, frame := range []struct {
		paint testclient.Painter
		shows [3]byte
	}{
		{testclient.Fill(0, 0xff, 0), [3]byte{0, 0xff, 0}},
		{testclient.Fill(0xff, 0, 0), [3]byte{0, 0, 0xff}},
		{testclient.Fill(0, 0, 0xff), [3]byte{0xff, 0, 0}},
	} {
		refill(t, c, w, frame.paint)
		host.Eventually(fmt.Sprintf("%v in a buffer the host imported before the reset", frame.shows), showing(x, y, frame.shows))
	}
	n.do(func(c *compositor.Compositor) error {
		if got := c.GPUResets(); got != 1 {
			return fmt.Errorf("the nested lys-wm recovered from %d GPU resets, want 1", got)
		}
		return n.backend.Renderer().Lost()
	})
	resets := 0
	errs := got.take()
	for _, err := range errs {
		if strings.Contains(err.Error(), "the GPU was reset") {
			resets++
		}
	}
	if resets != 1 || len(errs) != 1 {
		t.Fatalf("the nested lys-wm reported %v, want one GPU reset and nothing else", errs)
	}
}

func TestNestedVulkanNamesAHostWithoutDMABUFs(t *testing.T) {
	host := Start(t, small)
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, err = nested.New(l, host.Socket(), nested.Options{Renderer: nested.Vulkan})
	if err == nil || !regexp.MustCompile(`needs the host's zwp_linux_dmabuf_v1`).MatchString(err.Error()) {
		t.Errorf("nested Vulkan on a host without dmabufs: %v", err)
	}
}

type costMeter struct {
	t    *testing.T
	busy func() time.Duration
	c    *testclient.Client
	w    *testclient.Window
}

func (m costMeter) log(name string) {
	m.t.Helper()
	const frames = 240
	m.w.Stop()
	red, blue := m.c.Buffer(m.w.Size, 0, testclient.Fill(0, 0, 0xff)), m.c.Buffer(m.w.Size, 0, testclient.Fill(0xff, 0, 0))
	var before, after unix.Rusage
	if err := unix.Getrusage(unix.RUSAGE_SELF, &before); err != nil {
		m.t.Fatal(err)
	}
	start, began := m.busy(), time.Now()
	for i := range frames {
		drawn := false
		if _, err := m.w.Surface.Frame(frameDone{&drawn}); err != nil {
			m.t.Fatal(err)
		}
		next := red
		if i%2 == 1 {
			next = blue
		}
		if err := errors.Join(m.w.Surface.Attach(next, 0, 0), m.w.Surface.DamageBuffer(0, 0, int32(m.w.Size.X), int32(m.w.Size.Y)), m.w.Surface.Commit(), m.c.Display.Flush()); err != nil {
			m.t.Fatal(err)
		}
		m.c.DispatchUntil("the frame", func() bool { return drawn })
	}
	spent, elapsed := m.busy()-start, time.Since(began)
	if err := unix.Getrusage(unix.RUSAGE_SELF, &after); err != nil {
		m.t.Fatal(err)
	}
	cpu := time.Duration(after.Utime.Nano() + after.Stime.Nano() - before.Utime.Nano() - before.Stime.Nano())
	m.t.Logf("frame cost: %s, loop busy %v a frame, %v of wall clock and %v of process CPU over %d %v frames", name, spent/frames, elapsed/frames, cpu/frames, frames, m.w.Size)
}

func nestedCost(t *testing.T, name string, host *Harness, renderer nested.Renderer) {
	t.Helper()
	n := startNestedOn(t, host, renderer, func(*compositor.Config) {})
	host.EventuallySlow("the nested lys-wm window", mappedToplevels(1))
	c := testclient.Connect(t, filepath.Join(n.dir, n.display))
	w := c.Window("frames", testclient.Fill(0, 0, 0xff))
	w.AwaitMapped("the window to map")
	n.eventually("the window in the nested lys-wm", nestedToplevels(1))
	busy := func() time.Duration {
		var d time.Duration
		n.do(func(*compositor.Compositor) error {
			d = n.loop.Busy()
			return nil
		})
		return d
	}
	costMeter{t, busy, c, w}.log(name)
}

func headlessCost(t *testing.T, name string, h *Harness) {
	t.Helper()
	c := testclient.Connect(t, h.Socket())
	w := c.Window("frames", testclient.Fill(0, 0, 0xff))
	w.AwaitMapped("the window to map")
	costMeter{t, h.Busy, c, w}.log(name)
}

func TestNestedFrameCost(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector slows every frame, so the costs it would log measure the detector")
	}
	testenv.VulkanDMABUFs(t)
	newHost := func(t *testing.T) *Harness { return StartVulkan(t, func(*compositor.Config) {}, desktop) }
	for round := range 3 {
		t.Run(fmt.Sprintf("headless-vulkan/%d", round), func(t *testing.T) {
			headlessCost(t, "headless vulkan", newHost(t))
		})
		t.Run(fmt.Sprintf("nested-soft/%d", round), func(t *testing.T) { nestedCost(t, "nested soft", newHost(t), nested.Soft) })
		t.Run(fmt.Sprintf("nested-vulkan/%d", round), func(t *testing.T) { nestedCost(t, "nested vulkan", newHost(t), nested.Vulkan) })
	}
}
