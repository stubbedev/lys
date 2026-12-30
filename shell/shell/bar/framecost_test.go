package bar

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/reveal"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/widget"
)

// frameDropdowns are the dropdowns the frame cost report and gate open.
var frameDropdowns = []struct {
	name  config.Dropdown
	build func(ModuleContext) widget.Widget
}{
	{config.DropdownCalendar, calendarDropdown},
	{config.DropdownDashboard, dashboardDropdown},
	{config.DropdownAudio, audioDropdown},
	{config.DropdownTodos, todosDropdown},
	{config.DropdownAgents, agentsDropdown},
}

// frameDropdown is a dropdown's popover as the registry opens it, the
// built panel in its card in its revealer, styled as the bar styles
// it, hosted closed in a frame driver at the popover's size and scale
// num/120.
// settleLimit bounds the frames a dropdown draws to come to rest: an
// endless animation (the calendar's blinking separator) never does.
const settleLimit = 240

type frameDropdown struct {
	ctx     ModuleContext
	d       *treetest.Frames
	rev     *widget.Revealer
	content widget.Widget
	// view is the dropdown build made, host the root the driver draws.
	view widget.Widget
	host *widget.Box
	// idle is the dropdown having come to rest before its rest window:
	// no animation running, no timer pending.
	idle bool
}

func newFrameDropdown(t *testing.T, mode treetest.DrawMode, num int, name config.Dropdown, build func(ModuleContext) widget.Widget) *frameDropdown {
	t.Helper()
	return buildFrameDropdown(t, styledContext(t, movingDropdowns()), mode, num, name, build)
}

// buildFrameDropdown builds the dropdown in ctx, a bar styled over its
// config, and hosts it closed in a frame driver, as newFrameDropdown.
func buildFrameDropdown(t *testing.T, ctx ModuleContext, mode treetest.DrawMode, num int, name config.Dropdown, build func(ModuleContext) widget.Widget) *frameDropdown {
	t.Helper()
	cfg := ctx.Config
	f := &frameDropdown{ctx: ctx, d: treetest.NewFrames(mode)}
	host := onLoopOf(ctx, func() *widget.Box {
		f.view = build(ctx)
		f.content = dropdownPanel(name, cfg, f.view).content
		f.rev = dropdownTree(f.content, cfg)
		host := widget.NewBox(widget.Column, 0, 0)
		host.Append(f.rev, true)
		ctx.Theme.Attach(host)
		f.host = host
		return host
	})
	doOnLoopOf(ctx, func() {
		size := widget.SizeWithinAsChild(host, widget.Size{W: 1920, H: 1000})
		f.d.Start(t, host, size.W+2*widget.PopoverGap(), size.H+2*widget.PopoverGap(), num, render.Color(0))
	})
	f.settle(t, 8)
	if c, ok := f.content.(dropdownCloser); ok {
		t.Cleanup(func() { closeView(ctx, c) })
	}
	return f
}

func (f *frameDropdown) frame(t *testing.T) treetest.FrameStat {
	t.Helper()
	return onLoopOf(f.ctx, func() treetest.FrameStat { return f.d.Frame(t) })
}

func (f *frameDropdown) settle(t *testing.T, n int) {
	t.Helper()
	for range n {
		f.frame(t)
	}
}

// open shows the dropdown as the registry does and draws its frames
// until the card lands, then, the work its opening started done and its
// animations run out, the frames it draws resting open.
func (f *frameDropdown) open(t *testing.T) (opening, rest treetest.Scenario) {
	t.Helper()
	return f.openUntil(t, func() { awaitWork(t, "the work the dropdown's opening started", f.ctx.gen.waitWork) })
}

// openUntil is open, waiting with ready for what its opening started,
// for a dropdown whose following the service is work that runs on.
func (f *frameDropdown) openUntil(t *testing.T, ready func()) (opening, rest treetest.Scenario) {
	t.Helper()
	doOnLoopOf(f.ctx, func() {
		reveal.Show(f.rev, f.ctx.Config.Animations, config.AnimDropdown)
		if o, ok := f.content.(dropdownOpener); ok {
			o.dropdownOpened()
		}
	})
	opening = treetest.Scenario{Name: "open"}
	for range 120 {
		opening.Frames = append(opening.Frames, f.frame(t))
		if onLoopOf(f.ctx, func() bool { return f.rev.Progress() >= 1 }) {
			break
		}
	}
	ready()
	f.idle = onLoopOf(f.ctx, func() bool { return f.d.SettleIdle(t, settleLimit) })
	rest = treetest.Scenario{Name: "open, at rest"}
	for range 30 {
		rest.Frames = append(rest.Frames, f.frame(t))
	}
	return opening, rest
}

// close plays the card's exit and draws its frames until it is gone.
func (f *frameDropdown) close(t *testing.T) treetest.Scenario {
	t.Helper()
	gone := false
	doOnLoopOf(f.ctx, func() {
		reveal.Hide(f.rev, f.ctx.Config.Animations, config.AnimDropdown, func() { gone = true })
	})
	s := treetest.Scenario{Name: "close"}
	for range 120 {
		s.Frames = append(s.Frames, f.frame(t))
		if onLoopOf(f.ctx, func() bool { return gone }) {
			break
		}
	}
	return s
}

// TestDropdownFrameCostReport measures opening, resting open and
// closing the calendar, quick settings and audio dropdowns at scale 1.5
// and 1, on the CPU and on Vulkan when LYS_TEST_GPU names a device. It
// runs only when LYS_FRAMECOST is set: the times are for reading, not
// for gating.
func TestDropdownFrameCostReport(t *testing.T) {
	treetest.RequireFrameCost(t)
	for _, mode := range treetest.ReportModes() {
		for _, size := range treetest.ReportSizes {
			for _, dd := range frameDropdowns {
				f := newFrameDropdown(t, mode, size.Num, dd.name, dd.build)
				tag := size.Tag(mode) + " " + string(dd.name)
				opening, rest := f.open(t)
				t.Log(tag, opening)
				t.Log(tag, rest)
				t.Log(tag, f.close(t))
			}
		}
	}
}

// fadeOps is what a frame of a dropdown's fade records once its first
// frame recorded the card: the card's layer composited (#501).
const fadeOps = 2

// TestDropdownFramesDoBoundedWork is the regression gate of #479 for
// the bar's dropdowns, at the owner's scale through the GPU path's
// recording: opening and closing the calendar, quick settings and
// audio paint at most the card and allocate within budget, every
// opening frame after the first composites the card it recorded (quick
// settings re-recorded it each frame while its rings eased to their
// first readings, #501); once the
// work an opening started is done and its animations ran out, quick
// settings and audio rest painting nothing, and the calendar paints in
// two frames of thirty, those its blinking separator's step spans. It
// counts work, never time.
func TestDropdownFramesDoBoundedWork(t *testing.T) {
	for _, dd := range frameDropdowns {
		f := newFrameDropdown(t, treetest.DrawRecorded, treetest.ReportSizes[0].Num, dd.name, dd.build)
		opening, rest := f.open(t)
		closing := f.close(t)
		card := onLoopOf(f.ctx, func() render.Rect { return f.d.DeviceRect(f.rev.Bounds()) })
		for i, fr := range opening.Frames[1:] {
			if fr.Ops > fadeOps {
				t.Errorf("%s: opening frame %d records %d ops, want the fade compositing the card it recorded, at most %d", dd.name, i+1, fr.Ops, fadeOps)
			}
		}
		for _, s := range []treetest.Scenario{opening, closing} {
			if got, limit := treetest.Median(s, func(f treetest.FrameStat) int { return f.Painted }), card.W*card.H; got > limit {
				t.Errorf("%s: a frame of its %s paints %d device px at the median, want at most its card's %d", dd.name, s.Name, got, limit)
			}
			if got, limit := treetest.Median(s, func(f treetest.FrameStat) uint64 { return f.Allocs }), uint64(16); testbuild.AllocBudgetsHold && got > limit {
				t.Errorf("%s: a frame of its %s allocates %d times at the median, budget %d", dd.name, s.Name, got, limit)
			}
		}
		limit := 0
		if dd.name == config.DropdownCalendar {
			sep := onLoopOf(f.ctx, func() render.Rect {
				return f.d.DeviceRect(treetest.WithClass(f.content, "clock-separator")[0].(widget.Boundser).Bounds())
			})
			limit = render.UniformInsets(2).Grow(sep).W * render.UniformInsets(2).Grow(sep).H
			painting := 0
			for _, fr := range rest.Frames {
				if fr.Painted > 0 {
					painting++
				}
			}
			if painting > 2 {
				t.Errorf("calendar: %d of %d rest frames painted, want only the two its separator's 10 ms blink step spans", painting, len(rest.Frames))
			}
		} else if !f.idle {
			t.Errorf("%s: never came to rest in %d frames: an animation ran on or a timer stayed pending", dd.name, settleLimit)
		}
		if got := treetest.Max(rest, func(f treetest.FrameStat) int { return f.Painted }); got > limit {
			t.Errorf("%s: open at rest a frame painted %d device px, want at most %d", dd.name, got, limit)
		}
	}
}
