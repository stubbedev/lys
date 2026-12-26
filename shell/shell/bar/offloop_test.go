package bar

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/backlight/backlighttest"
	"github.com/stubbedev/lys/desktop/service/hyprland"
	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
	"github.com/stubbedev/lys/desktop/service/powersupply"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/compositor"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/shell/internal/appicons"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/service/brightness"
	"github.com/stubbedev/lys/shell/service/sni"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

type heldRead struct {
	held    atomic.Bool
	starts  atomic.Int32
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func newHeldRead(t *testing.T) *heldRead {
	t.Helper()
	h := &heldRead{started: make(chan struct{}, 64), release: make(chan struct{})}
	t.Cleanup(h.free)
	return h
}

func (h *heldRead) free() { h.once.Do(func() { close(h.release) }) }

func (h *heldRead) wait() {
	if !h.held.Load() {
		return
	}
	h.starts.Add(1)
	h.started <- struct{}{}
	<-h.release
}

func TestOffLoopReadRunsOneAndCoalesces(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	h := newHeldRead(t)
	h.held.Store(true)
	var source atomic.Int32
	var applied []int32
	reads := newOffLoopRead(ctx, "probe", func(context.Context) (int32, error) {
		h.wait()
		return source.Load(), nil
	}, func(v int32) { applied = append(applied, v) })
	reads.request()
	apptest.Answer(t, "the first read started", h.started)
	onHeadlessLoop(ctx.loop, func() bool { return true })
	for i := range int32(5) {
		source.Store(i + 1)
		reads.request()
	}
	if n := h.starts.Load(); n != 1 {
		t.Fatalf("%d reads run during a blocked one, want it alone", n)
	}
	h.free()
	apptest.Answer(t, "the read the requests asked for", h.started)
	waitHeadless(t, ctx.loop, "both reads applied", func() bool { return len(applied) == 2 })
	apptest.Never(t, "a read nothing asked for", h.started)
	if got := onHeadlessLoop(ctx.loop, func() []int32 { return slices.Clone(applied) }); got[1] != 5 {
		t.Fatalf("applied %v, want the last value last", got)
	}
}

func TestOffLoopReadWaitsForTheLoop(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	var reads atomic.Int32
	finished := make(chan struct{}, 8)
	var applied atomic.Int32
	r := newOffLoopRead(ctx, "probe", func(context.Context) (int32, error) {
		defer func() { finished <- struct{}{} }()
		return reads.Add(1), nil
	}, func(int32) { applied.Add(1) })
	unlock := holdLoop(t, ctx.loop)
	r.request()
	apptest.Answer(t, "the read finished", finished)
	r.request()
	r.request()
	apptest.Never(t, "a second read with the first not applied", finished)
	unlock()
	apptest.Answer(t, "the read after the apply", finished)
	waitHeadless(t, ctx.loop, "two applies", func() bool { return applied.Load() == 2 })
}

func TestOffLoopReadLogsAFailureAndGoesOn(t *testing.T) {
	buf := logtest.Capture(t)
	ctx := newTestContext(t, config.Defaults())
	var fail atomic.Bool
	fail.Store(true)
	logged := make(chan struct{}, 2)
	applied := 0
	r := newOffLoopRead(ctx, "probe", func(context.Context) (int, error) {
		defer func() { logged <- struct{}{} }()
		if fail.Load() {
			return 0, errors.New("daemon gone")
		}
		return 1, nil
	}, func(int) { applied++ })
	r.request()
	apptest.Answer(t, "the failing read", logged)
	waitHeadless(t, ctx.loop, "the failure logged", func() bool { return strings.Contains(buf.String(), "probe: refresh: daemon gone") })
	if onHeadlessLoop(ctx.loop, func() int { return applied }) != 0 {
		t.Fatal("a failed read applied")
	}
	fail.Store(false)
	r.request()
	apptest.Answer(t, "the next read", logged)
	waitHeadless(t, ctx.loop, "the next read applied", func() bool { return applied == 1 })
}

func TestOffLoopReadEndsWithItsGeneration(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	h := newHeldRead(t)
	h.held.Store(true)
	applied := make(chan int, 1)
	r := newOffLoopRead(ctx, "probe", func(context.Context) (int, error) {
		h.wait()
		return 1, nil
	}, func(v int) { applied <- v })
	r.request()
	apptest.Answer(t, "the read started", h.started)
	onHeadlessLoop(ctx.loop, func() bool { ctx.gen.retire(); return true })
	h.free()
	apptest.Never(t, "an apply after the generation retired", applied)
}

func loopContext(t *testing.T) (ModuleContext, *app.Application) {
	t.Helper()
	ctx := newTestContext(t, config.Defaults())
	a := apptest.Run(t)
	ctx.App, ctx.loop = a, a
	return ctx, a
}

func TestHeadlessFollowCoalescesOverAStalledLoop(t *testing.T) {
	ctx, a := loopContext(t)
	stalled, release := make(chan struct{}), make(chan struct{})
	free := sync.OnceFunc(func() { close(release) })
	t.Cleanup(free)
	a.Invoke(func() {
		close(stalled)
		<-release
	})
	apptest.Answer(t, "the loop stalled", stalled)
	values := make(chan int)
	calls := make(chan int, 8)
	drained := make(chan struct{})
	follow(ctx, values, func() { close(drained) }, func(v int) { calls <- v })
	for i := 1; i <= 5; i++ {
		values <- i
	}
	close(values)
	apptest.Answer(t, "the feed drained", drained)
	free()
	if v := apptest.Answer(t, "the call after the stall", calls); v != 5 {
		t.Fatalf("the call got %d, want the latest value", v)
	}
	apptest.Never(t, "a second call for the coalesced ticks", calls)
}

type heldNetwork struct {
	*fakeNetworkSource
	h *heldRead
}

func (s heldNetwork) Read(ctx context.Context) (network.Snapshot, error) {
	s.h.wait()
	return s.fakeNetworkSource.Read(ctx)
}

type heldPower struct {
	*fakePPSource
	h *heldRead
}

func (s heldPower) Read(ctx context.Context) (powerprofiles.Snapshot, error) {
	s.h.wait()
	return s.fakePPSource.Read(ctx)
}

func (s heldPower) SetActive(ctx context.Context, profile string) error {
	s.h.wait()
	return s.fakePPSource.SetActive(ctx, profile)
}

type heldBrightness struct {
	*backlighttest.Source
	h     *heldRead
	ticks chan struct{}
}

func (s heldBrightness) Devices(ctx context.Context) ([]brightness.Device, error) {
	s.h.wait()
	return s.Source.Devices(ctx)
}

func (s heldBrightness) Subscribe(context.Context) (<-chan struct{}, func(), error) {
	return s.ticks, func() {}, nil
}

type heldBattery struct {
	*fakeBattery
	h *heldRead
}

func (s heldBattery) Read(ctx context.Context) (powersupply.Device, error) {
	s.h.wait()
	return s.fakeBattery.Read(ctx)
}

type heldCws struct {
	*fakeCws
	h     *heldRead
	ticks chan struct{}
}

func (s heldCws) snapshot() ([]barview.Workspace, []cwsWindow, error) {
	s.h.wait()
	return s.fakeCws.snapshot()
}

func (s heldCws) subscribe(context.Context) (<-chan struct{}, func(), error) {
	return s.ticks, func() {}, nil
}

type subscribingCws struct {
	*fakeCws
	h *heldRead
}

func (s subscribingCws) subscribe(ctx context.Context) (<-chan struct{}, func(), error) {
	s.h.wait()
	return s.fakeCws.subscribe(ctx)
}

type subscribingTreeman struct {
	*fakeTreeman
	h *heldRead
}

func (s subscribingTreeman) Subscribe(ctx context.Context) (<-chan struct{}, func(), error) {
	s.h.wait()
	return s.fakeTreeman.Subscribe(ctx)
}

// A module still subscribing as its generation retires is work of that
// generation: waiting for the work takes in the subscription and what it starts.
func TestHeadlessARetiredGenerationWaitsForASubscription(t *testing.T) {
	ctx, a := loopContext(t)
	for _, tc := range []struct {
		name   string
		create func(ctx ModuleContext, h *heldRead) (Module, error)
	}{
		{name: "workspaces", create: func(ctx ModuleContext, h *heldRead) (Module, error) {
			return newCwsModule(ctx, cwsSpec{kind: compositor.Niri, flavor: barview.FlavorWorkspaces, cfg: config.DefaultsWorkspaces().View(compositor.Niri)}, subscribingCws{newFakeCws(nil, nil), h}), nil
		}},
		{name: "treeman", create: func(ctx ModuleContext, h *heldRead) (Module, error) {
			ctx.Treeman = subscribingTreeman{&fakeTreeman{}, h}
			return ctx.create(config.ModuleTreeman)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := ctx
			ctx.gen = newMountGen()
			h := newHeldRead(t)
			h.held.Store(true)
			if _, err := apptest.On(a, func() moduleResult {
				m, err := tc.create(ctx, h)
				return moduleResult{m, err}
			}).unpack(); err != nil {
				t.Fatal(err)
			}
			apptest.Answer(t, "the module subscribes", h.started)
			apptest.On(a, func() bool { ctx.gen.retire(); return true })
			waited := make(chan struct{})
			go func() {
				ctx.gen.waitWork()
				close(waited)
			}()
			apptest.Never(t, "the end of the work before the subscription's", waited)
			h.free()
			apptest.Answer(t, "the end of the work", waited)
		})
	}
}

func TestHeadlessLoopRunsWhileAReadIsBlocked(t *testing.T) {
	ctx, a := loopContext(t)
	for _, tc := range []struct {
		name   string
		create func(ctx ModuleContext, h *heldRead, ticks chan struct{}) (Module, error)
	}{
		{name: "network", create: func(ctx ModuleContext, h *heldRead, ticks chan struct{}) (Module, error) {
			ctx.Network = heldNetwork{&fakeNetworkSource{ticks: ticks}, h}
			return ctx.create(config.ModuleNetwork)
		}},
		{name: "power-profiles", create: func(ctx ModuleContext, h *heldRead, ticks chan struct{}) (Module, error) {
			ctx.PowerProfiles = heldPower{&fakePPSource{ticks: ticks}, h}
			return ctx.create(config.ModulePowerProfiles)
		}},
		{name: "brightness", create: func(ctx ModuleContext, h *heldRead, ticks chan struct{}) (Module, error) {
			ctx.Brightness = heldBrightness{backlighttest.NewSource(), h, ticks}
			return ctx.create(config.ModuleBrightness)
		}},
		{name: "battery", create: func(ctx ModuleContext, h *heldRead, ticks chan struct{}) (Module, error) {
			f := newFakeBattery(powersupply.Device{})
			f.ticks = ticks
			ctx.Battery = heldBattery{f, h}
			return ctx.create(config.ModuleBattery)
		}},
		{name: "workspaces", create: func(ctx ModuleContext, h *heldRead, ticks chan struct{}) (Module, error) {
			return newCwsModule(ctx, cwsSpec{kind: compositor.Niri, flavor: barview.FlavorWorkspaces, cfg: config.DefaultsWorkspaces().View(compositor.Niri)}, heldCws{newFakeCws(nil, nil), h, ticks}), nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHeldRead(t)
			ticks := make(chan struct{})
			built := apptest.On(a, func() moduleResult {
				m, err := tc.create(ctx, h, ticks)
				return moduleResult{m, err}
			})
			if built.err != nil {
				t.Fatal(built.err)
			}
			h.held.Store(true)
			ticks <- struct{}{}
			apptest.Answer(t, "the read started", h.started)
			ran := make(chan struct{})
			a.Invoke(func() { close(ran) })
			apptest.Answer(t, "the loop ran during the read", ran)
			for range 5 {
				ticks <- struct{}{}
			}
			if n := h.starts.Load(); n != 1 {
				t.Fatalf("%d reads started during a blocked one", n)
			}
			h.free()
			apptest.Answer(t, "the read the ticks asked for", h.started)
		})
	}
}

func TestHeadlessLoopRunsWhileLysWMIsBlocked(t *testing.T) {
	ctx, a := loopContext(t)
	ctx.Compositor = compositor.LysWM
	for _, tc := range []struct {
		module  config.BarModule
		request wmipc.Kind
		event   string
	}{
		{config.ModuleWorkspaces, wmipc.KindWorkspaces, `{"event":"workspace","output":"DP-1","workspace":3}`},
		{config.ModuleWindowTitle, wmipc.KindActiveWindow, `{"event":"focus","window":5}`},
	} {
		t.Run(string(tc.module), func(t *testing.T) {
			f := newFakeLysWM(t)
			ctx.WM = f.Client()
			r := apptest.On(a, func() moduleResult { return createResult(tc.module, ctx) })
			if r.err != nil {
				t.Fatal(r.err)
			}
			f.AwaitWatch(t)
			awaitFirstRead(t, a, r.module)
			free := f.Hold(tc.request)
			t.Cleanup(free)
			before := countRequests(f, tc.request)
			f.Events <- tc.event
			apptest.Until(t, a, "the read reached lys-wm", func() bool { return countRequests(f, tc.request) > before })
			ran := make(chan struct{})
			a.Invoke(func() { close(ran) })
			apptest.Answer(t, "the loop ran during the read", ran)
			free()
		})
	}
}

type moduleResult struct {
	module Module
	err    error
}

func createResult(name config.BarModule, ctx ModuleContext) moduleResult {
	m, err := ctx.create(name)
	return moduleResult{m, err}
}

func (r moduleResult) unpack() (Module, error) { return r.module, r.err }

func (f *firstRead) landed() bool { return f.read }

func awaitFirstRead(t *testing.T, a *app.Application, m Module) {
	t.Helper()
	apptest.Until(t, a, "the module's first read landed", m.(interface{ landed() bool }).landed)
}

func countRequests(f *lyswmtest.WM, request wmipc.Kind) int {
	n := 0
	for _, line := range f.Requests() {
		if strings.Contains(line, `"request":"`+string(request)+`"`) {
			n++
		}
	}
	return n
}

func lysWMTitleBar(t *testing.T, edit func(*config.Config)) *lyswmtest.WM {
	t.Helper()
	ctx, a := loopContext(t)
	ctx.Config = config.Defaults()
	edit(ctx.Config)
	ctx.Connector = "DP-1"
	ctx.Compositor = compositor.LysWM
	f := newFakeLysWM(t)
	ctx.WM = f.Client()
	f.Result(wmipc.KindWorkspaces, lysWMTwoOutputs)
	f.Result(wmipc.KindWindows, lysWMWindows)
	r := apptest.On(a, func() moduleResult { return createResult(config.ModuleWorkspaces, ctx) })
	if r.err != nil {
		t.Fatal(r.err)
	}
	f.AwaitWatch(t)
	awaitFirstRead(t, a, r.module)
	return f
}

func awaitRequest(t *testing.T, f *lyswmtest.WM, request wmipc.Kind, before int) {
	t.Helper()
	waittest.Until(t, func() bool { return countRequests(f, request) != before }, "lys-wm to hear another "+string(request)+" request")
}

func neverRequests(t *testing.T, f *lyswmtest.WM, what string) {
	t.Helper()
	before := f.Requests()
	time.Sleep(quietWindow)
	if got := f.Requests(); !slices.Equal(got, before) {
		t.Fatalf("%s: lys-wm heard %q", what, got[len(before):])
	}
}

func TestHeadlessLysWMTitleWithoutAppIconsMakesNoRequest(t *testing.T) {
	f := lysWMTitleBar(t, func(*config.Config) {})
	f.Events <- `{"event":"title","window":4,"title":"elsewhere"}`
	neverRequests(t, f, "a request for a title change")
	before := countRequests(f, wmipc.KindWorkspaces)
	f.Events <- `{"event":"workspace","output":"DP-1","workspace":2}`
	awaitRequest(t, f, wmipc.KindWorkspaces, before)
}

func TestHeadlessLysWMTitleWithPlainAppIconsMakesNoRequest(t *testing.T) {
	f := lysWMTitleBar(t, func(c *config.Config) { c.Workspaces.AppIconsShow = true })
	f.Events <- `{"event":"title","window":4,"title":"elsewhere"}`
	neverRequests(t, f, "a request for a title change")
}

func TestHeadlessLysWMTitleOnlyOfAShownWindowReads(t *testing.T) {
	f := lysWMTitleBar(t, func(c *config.Config) {
		c.Workspaces.AppIconsShow = true
		c.Workspaces.AppIconMap = map[string]string{"title:*secret*": symbolic.Lock}
	})
	f.Events <- `{"event":"title","window":9,"title":"on the other output"}`
	neverRequests(t, f, "a request for the title of a window the bar does not show")
	before := countRequests(f, wmipc.KindWindows)
	f.Events <- `{"event":"title","window":4,"title":"secret"}`
	awaitRequest(t, f, wmipc.KindWindows, before)
}

func TestTrayLookComparesPixmapBytes(t *testing.T) {
	look := func(b byte) trayLook {
		return trayLook{icon: trayIconSource{kind: trayIconPixmap, pixmap: sni.Pixmap{Width: 1, Height: 1, Data: []byte{b, 0, 0, 0}}}}
	}
	if !look(1).same(look(1)) {
		t.Error("equal pixmaps read as different looks")
	}
	if look(1).same(look(2)) {
		t.Error("different pixmaps of one size read as the same look")
	}
}

func cwsCostWorkspaces() []barview.Workspace {
	urgent := occupiedWS(1, 1, "DP-1")
	urgent.Urgent = true
	all := []barview.Workspace{urgent}
	for i := 2; i <= 8; i++ {
		all = append(all, occupiedWS(uint64(i), i, "DP-1"))
	}
	return all
}

func TestCwsEqualModelsAllocateLittle(t *testing.T) {
	cfg := config.DefaultsWorkspaces().View(compositor.Sway)
	cfg.AppIconsShow = true
	windows := []cwsWindow{{id: 1, workspace: 1, hasWorkspace: true}}
	f := newFakeCws(cwsCostWorkspaces(), windows)
	m := newTestCws(t, cfg, f)
	icon := func() widget.Widget { return treetest.WithClass(m.strip.Segments(), "workspace-icon")[0] }
	shown, models := icon(), &m.models[0]
	f.windows = []cwsWindow{{id: 1, workspace: 1, hasWorkspace: true, app: appicons.Window{Title: "another", HasTitle: true}}}
	got := testbuild.AllocsPerRun(100, func() {
		if err := readAndApply(m.read, m.apply); err != nil {
			t.Fatal(err)
		}
	})
	if icon() != shown || &m.models[0] != models {
		t.Error("a title no pattern reads changed what the segments show")
	}
	if raceEnabled {
		return
	}
	if got > 70 {
		t.Fatalf("an unchanged snapshot allocates %.0f times, want at most 70", got)
	}
}

func TestHeadlessHyprlandLoopRunsWhileAReadIsBlocked(t *testing.T) {
	ctx, a := loopContext(t)
	f, conn := startFakeHypr(t, hyprReplies())
	ctx.Hyprland = conn
	ctx.Compositor = compositor.Hyprland
	ctx.Connector = "DP-1"
	built := apptest.On(a, func() moduleResult { return createResult(config.ModuleWorkspaces, ctx) })
	if built.err != nil {
		t.Fatal(built.err)
	}
	m := built.module.(*hyprlandWorkspaces)
	free := f.hold(t, "j/workspaces")
	f.set("j/workspaces", `[{"id":1,"name":"1","monitor":"DP-1","windows":2},{"id":7,"name":"7","monitor":"DP-1","windows":1}]`)
	f.emit(t, "createworkspacev2>>7,7")
	apptest.Answer(t, "the read reached Hyprland", f.arrived)
	ran := make(chan struct{})
	a.Invoke(func() { close(ran) })
	apptest.Answer(t, "the loop ran during the read", ran)
	free()
	apptest.Until(t, a, "the event's workspace shown", func() bool {
		return slices.ContainsFunc(m.models, func(b barview.WorkspaceButton) bool { return b.WS.ID == 7 })
	})
}

func TestWorkspacesEndOfStreamLeavesTheBlinkToTheLoop(t *testing.T) {
	stopped, closed := 0, 0
	urgent := occupiedWS(1, 1, "DP-1")
	urgent.Urgent = true
	m := newTestCws(t, config.DefaultsWorkspaces().View(compositor.Niri), closedCounter{cwsBackend: newFakeCws([]barview.Workspace{urgent}, nil), closed: &closed})
	m.blink.stop = func() { stopped++ }
	m.closeIPC()
	if stopped != 0 || m.blink.stop == nil {
		t.Errorf("the event stream's goroutine stopped the blink timer %d times", stopped)
	}
	if closed != 1 {
		t.Errorf("closing the IPC closed the backend %d times, want once", closed)
	}
	m.Stop()
	if stopped != 1 || m.blink.stop != nil {
		t.Errorf("Stop stopped the blink timer %d times, want 1", stopped)
	}
	if closed != 1 {
		t.Errorf("Stop closed the IPC again: %d", closed)
	}
}

type closedCounter struct {
	cwsBackend
	closed *int
}

func (c closedCounter) close() { *c.closed++ }

func TestHeadlessRetiringAGenerationStopsTheWorkspacesBlink(t *testing.T) {
	ctx, a := loopContext(t)
	ctx.Connector = "DP-1"
	ctx.Compositor = compositor.LysWM
	ctx.gen = newMountGen()
	f := newFakeLysWM(t)
	ctx.WM = f.Client()
	f.Result(wmipc.KindWorkspaces, lysWMTwoOutputs)
	f.Result(wmipc.KindWindows, lysWMWindows)
	r := apptest.On(a, func() moduleResult { return createResult(config.ModuleWorkspaces, ctx) })
	if r.err != nil {
		t.Fatal(r.err)
	}
	m := r.module.(*cwsModule)
	apptest.Until(t, a, "an urgent window starts the blink", func() bool { return m.blink.stop != nil })
	apptest.On(a, func() struct{} { ctx.gen.retire(); return struct{}{} })
	if apptest.On(a, func() bool { return m.blink.stop != nil }) {
		t.Error("the blink timer outlived its generation")
	}
}

func TestMountingAFullLayoutCompletesWhileEverySourceHolds(t *testing.T) {
	ctx := styledContext(t, config.Defaults())
	a := apptest.Run(t)
	ctx.App, ctx.loop = a, a
	h := &stuckCalls{release: make(chan struct{})}
	t.Cleanup(func() { close(h.release) })
	stuckServices(&ctx, h)
	f, conn := startFakeHypr(t, hyprReplies())
	free := f.hold(t, "j/workspaces")
	t.Cleanup(free)
	ctx.Hyprland = conn
	ctx.Treeman = &fakeTreeman{}
	ctx.Connector = "DP-1"
	items := []config.BarItem{}
	for _, name := range []string{"battery", "brightness", "network", "power-profiles", "audio", "microphone", "bluetooth", "window-title", "keyboard-input", "workspaces", "systray", "media", "keybind-mode", "treeman", "dashboard", "bitwarden", "mail", "weather", "cpu", "ram", "storage", "netstat"} {
		items = append(items, config.BarItem{Module: config.BarModule(name)})
	}
	mounted := make(chan *widget.Box, 1)
	a.Invoke(func() {
		box := widget.NewBox(widget.Row, 0, 0)
		appendItems(box, items, ctx)
		mounted <- box
	})
	box := apptest.Answer(t, "the layout mounted with every source held", mounted)
	apptest.Until(t, a, "a source is being read off the loop", func() bool { return h.calls.Load() > 0 })
	if got, want := len(box.Children()), len(items); got != want {
		t.Errorf("mounted %d layout boxes, want %d", got, want)
	}
}

func TestAModuleStaysHiddenUntilItsFirstRead(t *testing.T) {
	ctx, a := loopContext(t)
	source := heldBattery{newFakeBattery(powersupply.Device{IsPresent: true, Percentage: 50}), newHeldRead(t)}
	source.h.held.Store(true)
	ctx.Battery = source
	var chrome *widget.Box
	apptest.On(a, func() bool {
		row := widget.NewBox(widget.Row, 0, 0)
		if err := appendModule(row, config.BarItem{Module: config.ModuleBattery}, ctx); err != nil {
			t.Error(err)
			return false
		}
		chrome = row.Children()[0].(*widget.Box)
		return true
	})
	apptest.Answer(t, "the first read", source.h.started)
	if apptest.On(a, func() bool { return chrome.Visible() }) {
		t.Error("the battery module shows before anything was read")
	}
	source.h.free()
	apptest.Until(t, a, "the module shows once read", func() bool { return chrome.Visible() })
}

func TestHyprlandPumpPostsOnlyWhatMatters(t *testing.T) {
	_, m := newTestHypr(t, nil)
	events := make(chan hyprland.Event)
	var posted []func()
	var delivered []hyprland.Event
	done := make(chan struct{})
	go func() {
		defer close(done)
		pumpHyprEvents(events, m.worthPosting, func(fn func()) { posted = append(posted, fn) }, func(ev hyprland.Event) { delivered = append(delivered, ev) })
	}()
	for _, ev := range []hyprland.Event{
		{Kind: hyprland.EventWindowTitleV2, Address: "aa", Title: "x"},
		{Kind: hyprland.EventActiveWindowV2, Address: "aa"},
		{Kind: hyprland.EventSubmap, Name: "resize"},
	} {
		events <- ev
	}
	events <- hyprland.Event{Kind: hyprland.EventOpenWindow}
	events <- hyprland.Event{Kind: hyprland.EventCloseWindow}
	events <- hyprland.Event{Kind: hyprland.EventMoveWindow}
	close(events)
	<-done
	if len(posted) != 1 {
		t.Fatalf("%d calls on the loop, want the one the first relevant event queued", len(posted))
	}
	posted[0]()
	want := []hyprland.EventKind{hyprland.EventOpenWindow, hyprland.EventCloseWindow, hyprland.EventMoveWindow}
	if got := kindsOf(delivered); !slices.Equal(got, want) {
		t.Errorf("the loop's call delivered %v, want the three that matter in order, %v", got, want)
	}
}

func kindsOf(events []hyprland.Event) []hyprland.EventKind {
	kinds := make([]hyprland.EventKind, len(events))
	for i, ev := range events {
		kinds[i] = ev.Kind
	}
	return kinds
}

func TestAServiceWriteIsBoundedByTheOffLoopTimeout(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	type bound struct {
		deadline, earliest, latest time.Time
		ok                         bool
	}
	bounds := make(chan bound, 1)
	answered := make(chan error, 1)
	start := time.Now()
	serviceWrite(ctx, func(c context.Context) error {
		d, ok := c.Deadline()
		bounds <- bound{d, start.Add(offLoopTimeout), time.Now().Add(offLoopTimeout), ok}
		return nil
	}, func(err error) { answered <- err })
	b := <-bounds
	if !b.ok || b.deadline.Before(b.earliest) || b.deadline.After(b.latest) {
		t.Errorf("the write's deadline = %v (set %v), want %v from when it began", b.deadline, b.ok, offLoopTimeout)
	}
	if err := <-answered; err != nil {
		t.Errorf("a write that went through answered %v", err)
	}
}

func TestAHungServiceWriteEndsWithItsContext(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	life, cancel := context.WithCancel(context.Background())
	ctx.gen.life = life
	started := make(chan struct{})
	answered := make(chan error, 1)
	serviceWrite(ctx, func(c context.Context) error {
		close(started)
		<-c.Done()
		return c.Err()
	}, func(err error) { answered <- err })
	<-started
	cancel()
	if err := waittest.For(t, answered, "the hung write to end with its context"); !errors.Is(err, context.Canceled) {
		t.Errorf("the hung write answered %v, want its context's end", err)
	}
}

func TestAFailedServiceWriteHandsItsErrorToTheLoop(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	refused := errors.New(dbusx.NameAccessDenied)
	answered := make(chan error, 1)
	serviceWrite(ctx, func(context.Context) error { return refused }, func(err error) { answered <- err })
	if err := <-answered; !errors.Is(err, refused) {
		t.Errorf("the refused write answered %v, want %v", err, refused)
	}
}
