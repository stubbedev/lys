package bar

import (
	"math"
	"slices"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/backlight/backlighttest"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/brightness"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/ui/widget"
)

// The drags and scrolls the interaction frame cost report and gates
// play: a slider dragged sliderDragSteps steps of sliderDragStep
// logical px, a frame each, and the notification centre over
// notifScrollApps apps' notifScrollCount notifications turned by the
// wheel a step every two frames and by a touchpad 7.3 px a frame.
const (
	sliderDragSteps  = 40
	sliderDragStep   = 3
	notifScrollApps  = 20
	notifScrollCount = 60
	notifWheelSteps  = 20
	notifPadFrames   = 60
	notifPadStep     = 7.3
)

// popoverMonitor is the logical size of the monitor the popovers open on:
// the owner's laptop.
var popoverMonitor = widget.Size{W: 1920, H: 1200}

// sliderDropdowns are the dropdowns whose slider the report drags: the
// audio dropdown's output volume, quick settings' volume and the
// brightness dropdown's backlight, each over a source that has the
// device, and the slider a drag holds, which shows the device's level
// once the dropdown read it.
var sliderDropdowns = []struct {
	name  config.Dropdown
	build func(ModuleContext) widget.Widget
	ready func(*testing.T, *ModuleContext)
	knob  func(*frameDropdown) sliderKnob
	level float64
}{
	{"audio volume", audioDropdown, func(t *testing.T, ctx *ModuleContext) {
		_, svc := audioFixture(t)
		ctx.Pulse = svc
	}, func(f *frameDropdown) sliderKnob { return f.view.(*audioView).output.slider.Knob }, 50},
	{"dashboard volume", dashboardDropdown, func(_ *testing.T, ctx *ModuleContext) {
		ctx.Pulse = &fakePulseSource{dev: pulse.Device{Description: "Speakers", Volume: pct(40)}, ticks: make(chan struct{}, 1)}
	}, func(f *frameDropdown) sliderKnob {
		return treetest.WithClass(f.view, "dashboard-slider")[0].(sliderKnob)
	}, 40},
	{config.DropdownBrightness, brightnessDropdown, func(_ *testing.T, ctx *ModuleContext) {
		ctx.Brightness = backlighttest.NewSource(brightness.Device{Name: "intel_backlight", Type: brightness.TypeFirmware, Brightness: 4000, Max: 10000})
	}, func(f *frameDropdown) sliderKnob {
		return f.view.(*brightnessView).slider.Knob
	}, 40},
}

// sliderKnob is a slider a drag holds, read for its value.
type sliderKnob interface {
	widget.Boundser
	Value() float64
	Parent() widget.Widget
}

// sliderFrameDropdown is the dropdown dd opened and at rest, its
// source holding the device its slider drives.
func sliderFrameDropdown(t *testing.T, mode treetest.DrawMode, num int, i int) *frameDropdown {
	t.Helper()
	dd := sliderDropdowns[i]
	ctx := styledContext(t, config.Defaults())
	dd.ready(t, &ctx)
	f := buildFrameDropdown(t, ctx, mode, num, dd.name, dd.build)
	f.openUntil(t, func() {
		waittest.Until(t, func() bool {
			f.frame(t)
			return onLoopOf(ctx, func() bool {
				k := dd.knob(f)
				return k != nil && k.Value() == dd.level
			})
		}, string(dd.name)+" showing its device's level")
	})
	f.fit(t)
	return f
}

// fit sizes the popover to its content as it reads now, as a layer
// surface follows its content, and draws until it rests.
func (f *frameDropdown) fit(t *testing.T) {
	t.Helper()
	doOnLoopOf(f.ctx, func() {
		size := widget.SizeWithinAsChild(f.host, popoverMonitor)
		f.d.Resize(size.W+2*widget.PopoverGap(), size.H+2*widget.PopoverGap())
	})
	f.idle = onLoopOf(f.ctx, func() bool { return f.d.SettleIdle(t, settleLimit) })
	f.settle(t, 2)
}

// drag presses knob a quarter along and drags it right a step a frame,
// through a router over the popover as the window routes the pointer,
// and returns the drag's frames, the press's own frame not among them,
// and the measures the popover's caches could not answer over them.
func (f *frameDropdown) drag(t *testing.T, name string, knob sliderKnob) (treetest.Scenario, int) {
	t.Helper()
	var r *widget.Router
	var p widget.Point
	doOnLoopOf(f.ctx, func() {
		b := knob.Bounds()
		p = widget.Point{X: b.X + b.W/4, Y: b.Y + b.H/2}
		r = &widget.Router{Root: f.host}
		r.Move(p)
		r.Press(evdev.BTNLeft, p, 0, widget.NoInputTime)
	})
	f.frame(t)
	measures := func() int { return onLoopOf(f.ctx, func() int { return widget.MeasureCount(f.host) }) }
	before := measures()
	s := treetest.Scenario{Name: name}
	for range sliderDragSteps {
		doOnLoopOf(f.ctx, func() {
			p.X += sliderDragStep
			r.Move(p)
		})
		s.Frames = append(s.Frames, f.frame(t))
	}
	measured := measures() - before
	doOnLoopOf(f.ctx, func() { r.Release(evdev.BTNLeft, p, widget.NoInputTime) })
	return s, measured
}

// notifFrameDropdown is the notification centre over notifScrollCount
// notifications of notifScrollApps apps, opened, fitted and at rest.
func notifFrameDropdown(t *testing.T, mode treetest.DrawMode, num int) *frameDropdown {
	t.Helper()
	svc := newNotifTestService(t)
	for i := range notifScrollCount {
		app := "app" + strconv.Itoa(i%notifScrollApps)
		svc.Receive(notifications.Request{AppName: app, Summary: "Summary " + strconv.Itoa(i), Body: "A body of a few words, <b>some</b> of them bold, wrapping onto a second line"})
	}
	ctx := styledContext(t, config.Defaults())
	ctx.Notifications = svc
	f := buildFrameDropdown(t, ctx, mode, num, config.DropdownNotification, notificationDropdown)
	doOnLoopOf(ctx, func() { f.content.(*panelBox).clamp(popoverMonitor.H) })
	f.openUntil(t, func() {
		waittest.Until(t, func() bool {
			f.frame(t)
			return onLoopOf(ctx, func() bool {
				return len(f.view.(*notificationView).groups) == notifScrollApps
			})
		}, "the notification centre showing every app's group")
	})
	f.fit(t)
	return f
}

// scroller is a router over the popover with the pointer resting on the
// notification list.
func (f *frameDropdown) scroller() *widget.Router {
	return onLoopOf(f.ctx, func() *widget.Router {
		b := f.view.(*notificationView).scroll.Bounds()
		r := &widget.Router{Root: f.host}
		r.Move(widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
		return r
	})
}

// wheel turns the wheel down a step every two frames.
func (f *frameDropdown) wheel(t *testing.T) treetest.Scenario {
	t.Helper()
	r := f.scroller()
	s := treetest.Scenario{Name: "notifications wheel, a step every 2 frames"}
	for i := range 2 * notifWheelSteps {
		if i%2 == 0 {
			doOnLoopOf(f.ctx, func() { r.Axis(0, 1, 0) })
		}
		s.Frames = append(s.Frames, f.frame(t))
	}
	return s
}

// touchpad scrolls down notifPadStep px a frame and lifts the fingers.
func (f *frameDropdown) touchpad(t *testing.T) treetest.Scenario {
	t.Helper()
	r := f.scroller()
	s := treetest.Scenario{Name: "notifications touchpad 7.3 px"}
	for range notifPadFrames {
		doOnLoopOf(f.ctx, func() { r.AxisPixels(0, notifPadStep, 0) })
		s.Frames = append(s.Frames, f.frame(t))
	}
	doOnLoopOf(f.ctx, r.AxisEnd)
	return s
}

// TestInteractionFrameCostReport measures dragging the volume and
// brightness sliders and scrolling the notification centre, at scale
// 1.5 and 1, on the CPU and on Vulkan when LYS_TEST_GPU names a device.
// It runs only when LYS_FRAMECOST is set: the times are for reading,
// not for gating.
func TestInteractionFrameCostReport(t *testing.T) {
	treetest.RequireFrameCost(t)
	for _, mode := range treetest.ReportModes() {
		for _, size := range treetest.ReportSizes {
			for i, dd := range sliderDropdowns {
				f := sliderFrameDropdown(t, mode, size.Num, i)
				s, measured := f.drag(t, string(dd.name)+" drag", dd.knob(f))
				t.Log(size.Tag(mode), s, " measures", measured)
			}
			f := notifFrameDropdown(t, mode, size.Num)
			t.Log(size.Tag(mode), f.wheel(t))
			t.Log(size.Tag(mode), f.touchpad(t))
		}
	}
}

// TestNotificationCentreScrollCopiesItsView is the scroll gate for the
// notification centre at the owner's scale through the GPU path's
// recording: every wheel step and touchpad step copies the view and
// paints only what it exposed, recording at most a quarter of the ops
// painting the view whole does, where the panel
// and the revealer the card rests in made every step repaint the whole
// view (858,452 device px, 554 ops a frame); and the frames show what
// painting the popover whole would. It counts work, never time.
func TestNotificationCentreScrollCopiesItsView(t *testing.T) {
	num := treetest.ReportSizes[0].Num
	f := notifFrameDropdown(t, treetest.DrawRecorded, num)
	v := f.view.(*notificationView)
	view := onLoopOf(f.ctx, func() render.Rect { return f.d.DeviceRect(v.scroll.Bounds()) })
	offset := func() int { return onLoopOf(f.ctx, func() int { _, y := v.scroll.Offset(); return y }) }
	doOnLoopOf(f.ctx, v.scroll.Invalidate)
	whole := f.frame(t).Ops
	for _, play := range []func(*testing.T) treetest.Scenario{f.wheel, f.touchpad} {
		from := offset()
		s := play(t)
		copied, moves := 0, 0
		for _, fr := range s.Frames {
			copied, moves = copied+fr.Copied, moves+fr.Moves
		}
		if moves == 0 || copied != moves {
			t.Errorf("%s: copied %d of %d moves, want every step copied", s.Name, copied, moves)
			continue
		}
		strip := int(math.Ceil(float64((offset()-from)*num) / float64(120*moves)))
		if got, limit := treetest.Median(s, func(f treetest.FrameStat) int { return f.Painted }), 2*view.W*strip; got > limit {
			t.Errorf("%s paints %d device px a frame at the median, want at most twice the %d px strip a step exposes, %d", s.Name, got, strip, limit)
		}
		if got, limit := treetest.Median(s, func(f treetest.FrameStat) int { return f.Ops }), whole/4; got > limit {
			t.Errorf("%s records %d ops a frame at the median, want at most a quarter of the %d painting the view whole records", s.Name, got, whole)
		}
	}
	doOnLoopOf(f.ctx, func() { f.d.CheckWhole(t) })
}

// TestSliderDragsPaintOnlyTheirSlider is the drag gate for the volume
// and brightness sliders at the owner's scale through the GPU path's
// recording: a frame of a drag paints the knob where it was and where it
// is, with its shadow, the track between and the reading, at most a
// quarter of the slider's row, where every value repainted the whole
// slider (13,020 device px a frame). It counts work, never time. The
// knob's blurred shadow paints a device row past the reach
// render.BoxShadow.Extent declares, which no damage owes, so the frames
// are not checked whole here; ui/widget's slider tests check a knob's
// shadow without a blur. A drag lays nothing out (#528): the reading
// holds the width its range's ends reserve, so no value it shows
// measures anything again, where every value relaid the whole popover
// out, allocating 26 to 59 times a frame.
func TestSliderDragsPaintOnlyTheirSlider(t *testing.T) {
	for i, dd := range sliderDropdowns {
		f := sliderFrameDropdown(t, treetest.DrawRecorded, treetest.ReportSizes[0].Num, i)
		knob := dd.knob(f)
		row := onLoopOf(f.ctx, func() render.Rect { return f.d.DeviceRect(knob.Parent().(widget.Boundser).Bounds()) })
		s, measured := f.drag(t, string(dd.name)+" drag", knob)
		if got, limit := treetest.Median(s, func(f treetest.FrameStat) int { return f.Painted }), row.W*row.H/4; got == 0 || got > limit {
			t.Errorf("%s: a frame of the drag paints %d device px at the median, want some and at most a quarter of the slider's row, %d", dd.name, got, limit)
		}
		if measured != 0 {
			t.Errorf("%s: the drag measured %d times past the caches, want its values to lay nothing out", dd.name, measured)
		}
		if got, limit := treetest.Median(s, func(f treetest.FrameStat) uint64 { return f.Allocs }), uint64(sliderDragAllocs); testbuild.AllocBudgetsHold && got > limit {
			t.Errorf("%s: a frame of the drag allocates %d times at the median, budget %d", dd.name, got, limit)
		}
	}
}

// sliderDragAllocs is a drag frame's allocation budget: the knob's and
// the reading's paint, no layout.
const sliderDragAllocs = 16

// shownItems is every item the notification centre's groups show.
func shownItems(v *notificationView) map[*notifItem]bool {
	out := map[*notifItem]bool{}
	for _, g := range v.groups {
		for _, it := range g.items {
			out[it] = true
		}
	}
	return out
}

// builtItems is how many of after's items before did not hold.
func builtItems(before, after map[*notifItem]bool) int {
	n := 0
	for it := range after {
		if !before[it] {
			n++
		}
	}
	return n
}

// reread rereads the history as a change does and waits for it to show.
func (f *frameDropdown) reread(t *testing.T) {
	t.Helper()
	v := f.view.(*notificationView)
	doOnLoopOf(f.ctx, v.rebuild)
	waittest.Until(t, func() bool { return onLoopOf(f.ctx, func() bool { return !v.loading }) }, "the reread shown")
}

// TestNotificationCentreReconcilesItsList is the history gate for the
// notification centre at the owner's scale through the GPU path's
// recording: a reread that changes nothing, as every reopen does, builds
// no widget and paints nothing, where the list was cleared and built
// again (858,452 device px, 13,329 allocations); an arrival builds its
// one item and measures none of the untouched groups again, where the
// group built its every visible item and the frame remeasured all 19
// others; a replacement shows its new text, where an item matched by id
// alone kept showing the old one; and a dismissal and a new app take
// exactly their item and their group. It counts work, never time.
func TestNotificationCentreReconcilesItsList(t *testing.T) {
	f := notifFrameDropdown(t, treetest.DrawRecorded, treetest.ReportSizes[0].Num)
	v := f.view.(*notificationView)
	svc := f.ctx.Notifications
	items := func() map[*notifItem]bool {
		return onLoopOf(f.ctx, func() map[*notifItem]bool { return shownItems(v) })
	}
	widgets := func() int { return onLoopOf(f.ctx, func() int { return widget.CountWidgets(v.list) }) }

	before, count := items(), widgets()
	f.reread(t)
	if fr := f.frame(t); fr.Painted != 0 {
		t.Errorf("an unchanged reread paints %d device px, want 0", fr.Painted)
	}
	if after := items(); builtItems(before, after) != 0 || len(after) != len(before) || widgets() != count {
		t.Errorf("an unchanged reread built %d items, %d widgets now against %d", builtItems(before, after), widgets(), count)
	}

	shown := onLoopOf(f.ctx, func() map[*notifGroup][]*notifications.Notification {
		out := map[*notifGroup][]*notifications.Notification{}
		for _, g := range v.groups {
			out[g] = g.notifs
		}
		return out
	})
	before = items()
	front := onLoopOf(f.ctx, func() string { return v.groups[0].app })
	svc.Receive(notifications.Request{AppName: front, Summary: "Arrived"})
	waittest.Until(t, func() bool {
		return onLoopOf(f.ctx, func() bool { return v.groups[0].items[0].n.Summary == "Arrived" })
	}, "the arrival shown")
	untouched := func() int {
		return onLoopOf(f.ctx, func() int {
			n := 0
			for _, g := range v.groups {
				if slices.Equal(shown[g], g.notifs) {
					n += widget.MeasureCount(g)
				}
			}
			return n
		})
	}
	measured := untouched()
	f.frame(t)
	if got := untouched() - measured; got != 0 {
		t.Errorf("an arrival measured the untouched groups %d times, want 0", got)
	}
	if got := builtItems(before, items()); got != 1 {
		t.Errorf("an arrival built %d items, want 1", got)
	}

	id := onLoopOf(f.ctx, func() uint32 { return v.groups[0].items[0].n.ID })
	svc.Receive(notifications.Request{AppName: front, ReplacesID: id, Summary: "Replaced"})
	waittest.Until(t, func() bool {
		return onLoopOf(f.ctx, func() bool {
			it := v.groups[0].items[0]
			return it.n.ID == id && itemText(it.main, "title") == "Replaced"
		})
	}, "the replacement's summary shown")

	before = items()
	gone := onLoopOf(f.ctx, func() *notifItem { return v.groups[1].items[1] })
	svc.Close(gone.n.ID, notifications.Dismissed)
	waittest.Until(t, func() bool { return onLoopOf(f.ctx, func() bool { return !shownItems(v)[gone] }) }, "the dismissal shown")
	after := items()
	for it := range before {
		if it != gone && !after[it] {
			t.Errorf("a dismissal dropped item %d besides the dismissed %d", it.n.ID, gone.n.ID)
		}
	}
	if got := builtItems(before, after); got > 1 {
		t.Errorf("a dismissal built %d items, want at most the one the page reads in its place", got)
	}

	groups := onLoopOf(f.ctx, func() []*notifGroup { return slices.Clone(v.groups) })
	before = after
	svc.Receive(notifications.Request{AppName: "newapp", Summary: "First"})
	waittest.Until(t, func() bool { return onLoopOf(f.ctx, func() bool { return v.groups[0].app == "newapp" }) }, "the new app's group shown")
	if got := onLoopOf(f.ctx, func() []*notifGroup { return slices.Clone(v.groups[1:]) }); !slices.Equal(got, groups) {
		t.Errorf("a new app changed the other groups: %d groups after %d", len(got), len(groups))
	}
	if got := builtItems(before, items()); got != 1 {
		t.Errorf("a new app built %d items, want 1", got)
	}
}

// TestAnArrivalBelowTheTopMeasuresOnlyItsGroup is the gate for an
// arrival from an app below the top of the notification centre: its
// group moves to the front and is the one group the frame measures
// again, where every group it passed restyled its whole subtree under
// the theme's structural selectors and the frame remeasured all 19
// others. It counts work, never time.
func TestAnArrivalBelowTheTopMeasuresOnlyItsGroup(t *testing.T) {
	f := notifFrameDropdown(t, treetest.DrawRecorded, treetest.ReportSizes[0].Num)
	v := f.view.(*notificationView)
	moved := onLoopOf(f.ctx, func() *notifGroup { return v.groups[notifScrollApps/2] })
	shown := onLoopOf(f.ctx, func() map[*notifGroup][]*notifications.Notification {
		out := make(map[*notifGroup][]*notifications.Notification, len(v.groups))
		for _, g := range v.groups {
			out[g] = g.notifs
		}
		return out
	})
	measures := func() map[*notifGroup]int {
		return onLoopOf(f.ctx, func() map[*notifGroup]int {
			out := make(map[*notifGroup]int, len(v.groups))
			for _, g := range v.groups {
				out[g] = widget.MeasureCount(g)
			}
			return out
		})
	}
	before := measures()
	f.ctx.Notifications.Receive(notifications.Request{AppName: moved.app, Summary: "Arrived"})
	waittest.Until(t, func() bool { return onLoopOf(f.ctx, func() bool { return v.groups[0] == moved }) }, "the arrival's group moved to the front")
	f.frame(t)
	after := measures()
	if after[moved] == before[moved] {
		t.Error("the arrival's group measured nothing, though it shows a new item")
	}
	untouched := onLoopOf(f.ctx, func() map[*notifGroup]bool {
		out := make(map[*notifGroup]bool, len(v.groups))
		for _, g := range v.groups {
			if g != moved && slices.Equal(shown[g], g.notifs) {
				out[g] = true
			}
		}
		return out
	})
	if len(untouched) < notifScrollApps-2 {
		t.Fatalf("the arrival changed %d groups' notifications, want the moved one and at most the one losing its oldest", notifScrollApps-len(untouched))
	}
	for g, n := range after {
		if untouched[g] && n != before[g] {
			t.Errorf("group %s measured %d times again, want 0", g.app, n-before[g])
		}
	}
}
