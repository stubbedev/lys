package bar

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/cavaview"
	"github.com/stubbedev/lys/lib/render"
	analyzer "github.com/stubbedev/lys/shell/cava"
	"github.com/stubbedev/lys/ui/widget"
)

// cavaRate is the fixed capture rate the plan is built for.
const cavaRate = 44100

// cavaModule is one bar's spectrum, fed by the analyzer its config shares.
type cavaModule struct {
	paint    *cavaview.Spectrum
	btn      *barButton
	analyzer *cavaAnalyzer
}

// cavaBars is the spectrum in its bar. A restyle of the bar in place
// paints it in the color its config names in the new palette.
type cavaBars struct {
	*cavaview.Spectrum
	color func() render.Color
}

// RestyleFor has the spectrum follow the palette the bar was restyled in.
func (b *cavaBars) RestyleFor(*config.Config) { b.SetColor(b.color()) }

// cavaAnalyzer is the plan and its capture, run on the frame timer's goroutine
// at the configured framerate while there is sound or the bars are still
// falling, and parked otherwise: one capture and one FFT however many bars show
// it, frames reaching each bar's loop latest-only. samples and frame are the
// tick's buffers, reused frame to frame.
type cavaAnalyzer struct {
	plan   *analyzer.Plan
	source analyzer.Input
	shared cavaview.Frame
	hub    *pollHub

	frameEvery time.Duration
	every      func(time.Duration, func()) func()

	mu      sync.Mutex
	samples []float64
	frame   []float64
	// stopTick is the running frame timer, nil while parked.
	stopTick func()
	retired  bool
	bars     map[*cavaBarSlot]struct{}
	released func()
}

// cavaBarSlot hands frames to one bar's loop: the newest frame, with one call
// waiting at a time.
type cavaBarSlot = feed.Gather[[]float64, []float64]

func newCavaBarSlot(paint *cavaview.Spectrum, post func(func())) *cavaBarSlot {
	bars := paint.Bars()
	return feed.NewGather(post, make([]float64, bars), make([]float64, bars),
		func(values *[]float64, frame []float64) { copy(*values, frame) },
		func(values *[]float64) { paint.SetFrame(*values) })
}

func goEvery(every time.Duration, fn func()) func() {
	done := make(chan struct{})
	stop := sync.OnceFunc(func() { close(done) })
	go func() {
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				fn()
			}
		}
	}()
	return stop
}

func (a *cavaAnalyzer) join(life context.Context, spawn func(func()), slot *cavaBarSlot) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.bars[slot] = struct{}{}
	spawn(func() {
		<-life.Done()
		a.leave(slot)
	})
	a.resumeLocked()
}

func (a *cavaAnalyzer) leave(slot *cavaBarSlot) {
	a.mu.Lock()
	delete(a.bars, slot)
	last := len(a.bars) == 0
	if last {
		a.retired = true
		if a.stopTick != nil {
			a.stopTick()
			a.stopTick = nil
		}
	}
	a.mu.Unlock()
	if last {
		if a.released != nil {
			a.released()
		}
		a.source.Stop()
	}
}

// resume starts the frame timer; sound reaching a parked analyzer lands here,
// and once its last bar left it stays stopped.
func (a *cavaAnalyzer) resume() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.resumeLocked()
}

func (a *cavaAnalyzer) resumeLocked() {
	if a.retired || a.stopTick != nil {
		return
	}
	a.stopTick = a.every(a.frameEvery, a.tick)
}

// tick analyzes what arrived and hands on what moved: with no new samples the
// bars still fall off. Once silence leaves nothing moving the analyzer parks, so
// a quiet session costs no frames. The capture keeps itself attached across
// default changes and server kills.
func (a *cavaAnalyzer) tick() {
	a.mu.Lock()
	if a.stopTick == nil {
		a.mu.Unlock()
		return
	}
	a.samples = a.source.Drained(a.samples)
	if a.hub != nil && a.hub.locked.Load() {
		a.mu.Unlock()
		return
	}
	a.frame = a.plan.Execute(a.frame, a.samples)
	moved := a.shared.Advance(a.frame)
	park := !moved && analyzer.Silent(a.samples)
	if moved {
		for slot := range a.bars {
			slot.Give(a.frame)
		}
	}
	if park {
		a.stopTick()
		a.stopTick = nil
	}
	a.mu.Unlock()
	if park {
		a.source.NotifySound(a.resume)
	}
}

// cavaOpen opens a capture of channels with room for capacity samples.
type cavaOpen func(ctx ModuleContext, cfg config.CavaConfig, channels, capacity int) (analyzer.Input, error)

// cavaInput is how input is captured: PipeWire and PulseAudio both
// through the PulseAudio protocol (pipewire-pulse on a PipeWire system),
// a FIFO and squeezelite's shared memory by their source path. False for
// any other input, with which the module fails to load with the reason.
func cavaInput(input config.CavaInput) (cavaOpen, bool) {
	switch input {
	case config.CavaInputFifo:
		return func(_ ModuleContext, cfg config.CavaConfig, channels, capacity int) (analyzer.Input, error) {
			return analyzer.NewFifoInput(cfg.Source, channels, capacity)
		}, true
	case config.CavaInputShmem:
		return func(_ ModuleContext, cfg config.CavaConfig, channels, capacity int) (analyzer.Input, error) {
			return analyzer.NewShmemInput(cfg.Source, channels, capacity)
		}, true
	case config.CavaInputPipeWire, config.CavaInputPulse:
		return cavaSoundServerInput, true
	}
	return nil, false
}

func cavaSoundServerInput(ctx ModuleContext, cfg config.CavaConfig, channels, capacity int) (analyzer.Input, error) {
	if ctx.Pulse == nil {
		return nil, errCavaNoAudio
	}
	return analyzer.NewSource(ctx.Pulse, cfg.Source, channels, capacity)
}

// cavaSetup is how a cava module's analyzer is built: the capture, the
// bars it draws over its channels, and the analysis plan for them.
type cavaSetup struct {
	open           cavaOpen
	bars, channels int
	plan           *analyzer.Plan
}

func newCava(ctx ModuleContext) (Module, error) {
	cfg := ctx.Config.Cava
	open, ok := cavaInput(cfg.Input)
	if !ok {
		return nil, fmt.Errorf("cava: the %q input is not built in (pipe-wire, pulse, fifo and shmem are)", cfg.Input)
	}
	// monstercat and waves only affect libcava's output stage, which the
	// analyzer does not run, so they change nothing.
	bars, channels := cavaview.Bars(cfg)
	plan, err := analyzer.NewPlan(analyzer.Layout{Bars: bars / channels, Rate: cavaRate, Channels: channels, NoiseReduction: float64(cfg.NoiseReduction), LowCutoff: int(cfg.LowCutoff), HighCutoff: int(cfg.HighCutoff)})
	if err != nil {
		return nil, err
	}
	color := func() render.Color { return resolveModuleColor(ctx, cfg.Color) }
	paint := cavaview.NewSpectrum(cfg, bars, color(), cavaview.Bar{Scale: float64(ctx.Config.Bar.Scale), Orientation: barview.OrientationOf(ctx.Config.Bar.Location)})
	module := &cavaModule{paint: paint, btn: newBarButtonAround(ctx, &cavaBars{Spectrum: paint, color: color})}
	if ctx.App == nil {
		module.analyzer = &cavaAnalyzer{plan: plan}
		return module, nil
	}
	an, err := sharedCavaAnalyzer(ctx, cfg, cavaSetup{open: open, bars: bars, channels: channels, plan: plan})
	if err != nil {
		return nil, err
	}
	module.analyzer = an
	an.join(ctx.Life(), ctx.Go, newCavaBarSlot(paint, ctx.Invoke))
	return module, nil
}

// sharedCavaAnalyzer is the snapshot's one analyzer, its capture starting on
// the first bar that asks.
func sharedCavaAnalyzer(ctx ModuleContext, cfg config.CavaConfig, setup cavaSetup) (*cavaAnalyzer, error) {
	key := configKey(config.ModuleCava, ctx.Config)
	build := func() (*cavaAnalyzer, error) {
		source, err := setup.open(ctx, cfg, setup.channels, setup.plan.InputSize())
		if err != nil {
			return nil, err
		}
		if err := source.Start(); err != nil {
			return nil, err
		}
		pace := cavaPace{hub: ctx.Polls, frame: time.Second / time.Duration(cfg.Framerate), every: goEvery}
		return newCavaAnalyzer(setup.plan, source, cavaview.NewFrame(setup.bars, cfg.Style), pace), nil
	}
	if ctx.Polls == nil {
		return build()
	}
	return ctx.Polls.cavaAnalyzer(key, build)
}

// cavaPace is how an analyzer ticks: every frame on every, held back by
// the poll hub (nil ticks unpaused).
type cavaPace struct {
	hub   *pollHub
	frame time.Duration
	every func(time.Duration, func()) func()
}

func newCavaAnalyzer(plan *analyzer.Plan, source analyzer.Input, shared cavaview.Frame, pace cavaPace) *cavaAnalyzer {
	return &cavaAnalyzer{plan: plan, source: source, shared: shared, hub: pace.hub, frameEvery: pace.frame, every: pace.every, bars: map[*cavaBarSlot]struct{}{}}
}

var errCavaNoAudio = errors.New("cava: no audio server connection")

func (m *cavaModule) Root() widget.Widget { return m.btn }

func (m *cavaModule) button() *barButton { return m.btn }

// resolveModuleColor resolves a module color value against the palette.
func resolveModuleColor(ctx ModuleContext, cv config.ColorValue) render.Color {
	color, ok := colors.Resolve(cv, ctx.Style.palette)
	if !ok {
		return render.Color(0)
	}
	return color
}
