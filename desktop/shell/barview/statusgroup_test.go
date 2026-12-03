package barview

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/compositor"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
)

// statusModules are the modules the bar shows as one status group.
var statusModules = config.StatusModules

// statusBarWidth and statusBarHeight are the logical size the status
// bars lay out and draw at.
const statusBarWidth, statusBarHeight = 1600, 40

// statusBar is a sample bar holding a clock on the left and, on the
// right, the modules of alone each on its own followed by the status
// group.
func statusBar(t *testing.T, cfg *config.Config, alone ...config.BarModule) *widget.Bar {
	t.Helper()
	var right []config.BarItem
	for _, m := range alone {
		right = append(right, config.BarItem{Module: m})
	}
	members := make([]config.BarItem, len(statusModules))
	for i, m := range statusModules {
		members[i] = config.BarItem{Module: m}
	}
	right = append(right, config.BarItem{Group: &config.BarGroup{Name: "status", Modules: members}})
	layout := config.BarLayout{Monitor: "*", Show: true, Left: []config.BarItem{{Module: config.ModuleClock}}, Right: right}
	return SampleBar(cfg, treetest.Font(t), layout, compositor.Niri)
}

// layOut lays bar out at the status bar's size until its layout settles.
func layOut(bar *widget.Bar) {
	for range 4 {
		widget.SizeWithin(bar, widget.Size{W: statusBarWidth, H: statusBarHeight})
		bar.Arrange(render.Rect{W: statusBarWidth, H: statusBarHeight})
		if !widget.LayoutPending(bar) {
			return
		}
	}
}

// group is the status group's box.
func group(t *testing.T, bar *widget.Bar) *widget.Box {
	t.Helper()
	groups := treetest.WithClass(bar, "bar-group")
	if len(groups) != 1 {
		t.Fatalf("the bar holds %d groups, want the status group", len(groups))
	}
	return groups[0].(*widget.Box)
}

// memberBounds are the bounds of the group's members, in order.
func memberBounds(t *testing.T, bar *widget.Bar) []render.Rect {
	t.Helper()
	kids := group(t, bar).Children()
	out := make([]render.Rect, len(kids))
	for i, k := range kids {
		out[i] = k.(widget.Boundser).Bounds()
	}
	return out
}

// gaps are the spaces between consecutive rects of a row.
func gaps(rects []render.Rect) []int {
	out := make([]int, 0, len(rects))
	for i := 1; i < len(rects); i++ {
		out = append(out, rects[i].X-(rects[i-1].X+rects[i-1].W))
	}
	return out
}

func widths(rects []render.Rect) []int {
	out := make([]int, len(rects))
	for i, r := range rects {
		out[i] = r.W
	}
	return out
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// valued sets every status button's label to one of values in turn.
func valued(t *testing.T, bar *widget.Bar, values ...string) {
	t.Helper()
	for i, m := range statusModules {
		sampleButton(t, bar, string(m)).SetLabel(values[i%len(values)])
	}
}

// The status group spaces its members by the module spacing, equal
// gaps whatever they show, and at rest a member keeps its width when its
// value changes; a label shown always widens its member with the value
// instead.
func TestAStatusGroupKeepsItsMembersWidthsAndGapsWhateverTheyShow(t *testing.T) {
	cfg := config.Defaults()
	cfg.Bar.ModuleSpacing = config.Px(5)
	bar := statusBar(t, cfg)
	layOut(bar)
	rest := memberBounds(t, bar)
	for i, gap := range gaps(rest) {
		if gap != 5 {
			t.Errorf("members %d and %d sit %dpx apart, want the 5px module spacing", i, i+1, gap)
		}
	}
	for _, values := range [][]string{{"5%"}, {"100%", "a network name far past fifteen"}, {"88%", "7"}} {
		valued(t, bar, values...)
		layOut(bar)
		now := memberBounds(t, bar)
		if !sameInts(widths(now), widths(rest)) || !sameInts(gaps(now), gaps(rest)) {
			t.Errorf("showing %q the members are %v wide %v apart, want %v wide %v apart as at rest", values, widths(now), gaps(now), widths(rest), gaps(rest))
		}
	}
	for _, m := range statusModules {
		if b := sampleButton(t, bar, string(m)); b.LabelShown() || !b.HasClass(IconOnlyClass) {
			t.Errorf("%s at rest shows its label %v, classes %v: want its icon alone", m, b.LabelShown(), b.Classes())
		}
	}

	cfg.Battery.Label = config.LabelAlways
	bar = statusBar(t, cfg)
	valued(t, bar, "5%")
	layOut(bar)
	narrow := memberBounds(t, bar)[1].W
	valued(t, bar, "100%")
	layOut(bar)
	if wide := memberBounds(t, bar)[1].W; wide <= narrow {
		t.Errorf("a battery always labelled is %dpx wide at 5%% and %dpx at 100%%, want it wider with the wider value", narrow, wide)
	}
}

// A module on its own beside the group keeps its own spacing: the group
// spacing between it and the group, while the group's members sit the
// module spacing apart.
func TestAModuleOnItsOwnKeepsItsOwnSpacing(t *testing.T) {
	cfg := config.Defaults()
	cfg.Bar.GroupSpacing, cfg.Bar.ModuleSpacing = config.Px(17), config.Px(3)
	bar := statusBar(t, cfg, config.ModulePower)
	layOut(bar)
	items := bar.End().Children()
	if len(items) != 2 {
		t.Fatalf("the right zone holds %d items, want the power module and the group", len(items))
	}
	if gap := gaps([]render.Rect{items[0].(widget.Boundser).Bounds(), items[1].(widget.Boundser).Bounds()})[0]; gap != 17 {
		t.Errorf("the power module sits %dpx from the group, want the 17px group spacing", gap)
	}
	for i, gap := range gaps(memberBounds(t, bar)) {
		if gap != 3 {
			t.Errorf("members %d and %d sit %dpx apart, want the 3px module spacing", i, i+1, gap)
		}
	}
}

// statusLayout is a bar of right's items on the right and the clock on
// the left.
func statusLayout(t *testing.T, cfg *config.Config, right ...config.BarItem) *widget.Bar {
	t.Helper()
	layout := config.BarLayout{Monitor: AllMonitors, Show: true, Left: []config.BarItem{{Module: config.ModuleClock}}, Right: right}
	return SampleBar(cfg, treetest.Font(t), layout, compositor.Niri)
}

// Status modules a section puts next to each other form one status
// group by default, named for CSS: one box holding them, the module
// spacing between its members, and the group spacing to its
// neighbours.
func TestAdjacentStatusModulesFormOneStatusGroup(t *testing.T) {
	cfg := config.Defaults()
	cfg.Bar.GroupSpacing, cfg.Bar.ModuleSpacing = config.Px(17), config.Px(3)
	bar := statusLayout(t, cfg,
		config.BarItem{Module: config.ModulePower},
		config.BarItem{Module: config.ModuleBattery},
		config.BarItem{Module: config.ModuleNetwork},
		config.BarItem{Module: config.ModuleNotifications},
		config.BarItem{Module: config.ModuleClock},
	)
	layOut(bar)
	items := bar.End().Children()
	if len(items) != 3 {
		t.Fatalf("the right zone holds %d items, want the power module, the status group and the clock", len(items))
	}
	group := group(t, bar)
	if group.ID() != StatusGroupName {
		t.Errorf("the group's id is %q, want %q for CSS", group.ID(), StatusGroupName)
	}
	if members := len(group.Children()); members != 3 {
		t.Fatalf("the group holds %d members, want the battery, the network and the notifications", members)
	}
	for i, gap := range gaps(memberBounds(t, bar)) {
		if gap != 3 {
			t.Errorf("members %d and %d sit %dpx apart, want the 3px module spacing", i, i+1, gap)
		}
	}
	outer := make([]render.Rect, len(items))
	for i, item := range items {
		outer[i] = item.(widget.Boundser).Bounds()
	}
	for i, gap := range gaps(outer) {
		if gap != 17 {
			t.Errorf("items %d and %d sit %dpx apart, want the 17px group spacing", i, i+1, gap)
		}
	}
}

// A status module set apart keeps its own spacing: one beside a module
// of another kind forms no group, and neither does one alone in its
// section.
func TestAStatusModuleSetApartKeepsItsOwnSpacing(t *testing.T) {
	cfg := config.Defaults()
	cfg.Bar.GroupSpacing, cfg.Bar.ModuleSpacing = config.Px(17), config.Px(3)
	for name, right := range map[string][]config.BarItem{
		"beside another module": {{Module: config.ModuleBattery}, {Module: config.ModuleClock}, {Module: config.ModuleNetwork}},
		"alone in its section":  {{Module: config.ModuleBattery}},
	} {
		bar := statusLayout(t, cfg, right...)
		layOut(bar)
		if groups := treetest.WithClass(bar, "bar-group"); len(groups) != 0 {
			t.Errorf("%s: the bar holds %d groups, want none", name, len(groups))
		}
		if items := len(bar.End().Children()); items != len(right) {
			t.Errorf("%s: the right zone holds %d items, want its %d modules on their own", name, items, len(right))
		}
		bounds := make([]render.Rect, len(right))
		for i, item := range bar.End().Children() {
			bounds[i] = item.(widget.Boundser).Bounds()
		}
		for i, gap := range gaps(bounds) {
			if gap != 17 {
				t.Errorf("%s: items %d and %d sit %dpx apart, want the 17px group spacing", name, i, i+1, gap)
			}
		}
	}
}

// A group the layout names stays what it is, members and name, and the
// status group formed beside it takes the next free name.
func TestANamedGroupKeepsItselfAndTheStatusGroupTakesAnotherName(t *testing.T) {
	cfg := config.Defaults()
	bar := statusLayout(t, cfg,
		config.BarItem{Group: &config.BarGroup{Name: StatusGroupName, Modules: []config.BarItem{{Module: config.ModuleClock}}}},
		config.BarItem{Module: config.ModuleBattery},
		config.BarItem{Module: config.ModuleNetwork},
	)
	layOut(bar)
	groups := treetest.WithClass(bar, "bar-group")
	if len(groups) != 2 {
		t.Fatalf("the bar holds %d groups, want the named one and the status group", len(groups))
	}
	named, formed := groups[0].(*widget.Box), groups[1].(*widget.Box)
	if named.ID() != StatusGroupName || len(named.Children()) != 1 {
		t.Errorf("the named group is %q of %d modules, want %q of the clock alone", named.ID(), len(named.Children()), StatusGroupName)
	}
	if formed.ID() != StatusGroupName+"-2" || len(formed.Children()) != 2 {
		t.Errorf("the status group beside it is %q of %d modules, want %q of the battery and the network", formed.ID(), len(formed.Children()), StatusGroupName+"-2")
	}
}

// StatusGroupItems spans each run of adjacent status modules with one
// group and leaves every other item as the layout wrote it.
func TestStatusGroupItems(t *testing.T) {
	battery, network := config.BarItem{Module: config.ModuleBattery}, config.BarItem{Module: config.ModuleNetwork}
	clock := config.BarItem{Module: config.ModuleClock}
	classed := config.BarItem{Module: config.ModuleAudio, Class: "mine"}
	named := config.BarItem{Group: &config.BarGroup{Name: "status", Modules: []config.BarItem{clock}}}
	for _, tc := range []struct {
		name string
		in   []config.BarItem
		want []config.BarItem
	}{
		{"none", []config.BarItem{clock}, []config.BarItem{clock}},
		{"a run of two", []config.BarItem{battery, network}, []config.BarItem{{Group: &config.BarGroup{Name: StatusGroupName, Modules: []config.BarItem{battery, network}}}}},
		{"a classed member stays in its run", []config.BarItem{battery, classed}, []config.BarItem{{Group: &config.BarGroup{Name: StatusGroupName, Modules: []config.BarItem{battery, classed}}}}},
		{"another module splits the run", []config.BarItem{battery, clock, network}, []config.BarItem{battery, clock, network}},
		{"a named group splits the run", []config.BarItem{battery, named, network}, []config.BarItem{battery, named, network}},
		{"a borrowed name is skipped", []config.BarItem{named, battery, network}, []config.BarItem{named, {Group: &config.BarGroup{Name: StatusGroupName + "-2", Modules: []config.BarItem{battery, network}}}}},
	} {
		if got := StatusGroupItems(tc.in); !slices.EqualFunc(got, tc.want, sameBarItems) {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// sameBarItems reports equal items, groups by name and members.
func sameBarItems(a, b config.BarItem) bool {
	if a.IsGroup() != b.IsGroup() || a.Module != b.Module || a.Class != b.Class {
		return false
	}
	return a.Group == nil || a.Group.Name == b.Group.Name && slices.EqualFunc(a.Group.Modules, b.Group.Modules, sameBarItems)
}

// hoverDriver hosts a status bar in a frame driver and routes the
// pointer over it.
type hoverDriver struct {
	bar    *widget.Bar
	frames *treetest.Frames
	router *widget.Router
}

func hostStatusBar(t *testing.T, cfg *config.Config) *hoverDriver {
	t.Helper()
	bar := statusBar(t, cfg)
	d := &hoverDriver{bar: bar, frames: treetest.NewFrames(treetest.DrawRaster), router: &widget.Router{Root: bar}}
	d.frames.Start(t, bar, statusBarWidth, statusBarHeight, 120, render.RGB(0, 0, 0))
	d.frames.Frame(t)
	if !d.frames.SettleIdle(t, 60) {
		t.Fatal("the bar never came to rest")
	}
	return d
}

// pointAt moves the pointer onto module's button, or off the bar for "".
func (d *hoverDriver) pointAt(t *testing.T, module config.BarModule) {
	t.Helper()
	if module == "" {
		d.router.Leave()
		return
	}
	b := sampleButton(t, d.bar, string(module)).Bounds()
	d.router.Move(widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
}

// unionOf is the smallest rect holding every one of rects.
func unionOf(rects ...render.Rect) render.Rect {
	u := rects[0]
	for _, r := range rects[1:] {
		u = u.Union(r)
	}
	return u
}

// within reports whether r lies inside bounds.
func within(r, bounds render.Rect) bool { return r.Intersect(bounds) == r }

// damagedWithin fails t unless every region st damaged lies in bounds,
// and reports whether one of them touches hit.
func damagedWithin(t *testing.T, what string, st treetest.FrameStat, bounds, hit render.Rect) bool {
	t.Helper()
	touched := false
	for _, r := range st.Damage {
		if !within(r, bounds) {
			t.Errorf("%s: the frame damaged %v, outside %v", what, r, bounds)
		}
		touched = touched || !r.Intersect(hit).Empty()
	}
	return touched
}

// Hovering a member grows only it, frame by frame, its value easing out
// beside its icon; the frames damage and paint the group alone, nothing
// outside it repainting. Leaving shrinks it back to its width at rest.
func TestHoveringAMemberGrowsItAloneAndLeavingShrinksItBack(t *testing.T) {
	anim.SetReduced(false)
	cfg := config.Defaults()
	d := hostStatusBar(t, cfg)
	rest := memberBounds(t, d.bar)
	groupRest := group(t, d.bar).Bounds()
	battery := sampleButton(t, d.bar, string(config.ModuleBattery))

	d.pointAt(t, config.ModuleBattery)
	if !battery.LabelShown() {
		t.Fatal("the hovered battery does not show its label")
	}
	if !d.frames.Busy() {
		t.Fatal("the hover landed at once, want it eased over frames")
	}
	whole := render.Rect{W: statusBarWidth, H: statusBarHeight}
	restPixels := d.frames.Shown(t, whole)
	var painted []int
	last, frames := rest[1].W, 0
	span := groupRest
	var widthSteps, opacitySteps []float64
	damaged := false
	for d.frames.Busy() && frames < 120 {
		st := d.frames.Frame(t)
		frames++
		painted = append(painted, st.Painted)
		width, opacity := battery.ValueRevealers()
		widthSteps = append(widthSteps, width.Progress())
		opacitySteps = append(opacitySteps, opacity.Progress())
		now := memberBounds(t, d.bar)
		if now[1].W < last {
			t.Errorf("frame %d: the battery shrank from %d to %dpx while growing", frames, last, now[1].W)
		}
		last = now[1].W
		for i := range now {
			if i != 1 && now[i].W != rest[i].W {
				t.Errorf("frame %d: member %d is %dpx wide, want its %dpx at rest: only the hovered one grows", frames, i, now[i].W, rest[i].W)
			}
		}
		grown := group(t, d.bar).Bounds()
		if !sameOutside(restPixels, d.frames.Shown(t, whole), grown.X, grown.X+grown.W) {
			t.Errorf("frame %d: the hover repainted outside the group's %v", frames, grown)
		}
		span = span.Union(grown)
		if damagedWithin(t, fmt.Sprintf("hover frame %d", frames), st, d.frames.DeviceRect(span), d.frames.DeviceRect(now[1])) {
			damaged = true
		}
	}
	if !damaged {
		t.Error("the hover damaged nothing, want the growing member's frames")
	}
	if frames < 3 {
		t.Errorf("the hover took %d frames, want it eased over several", frames)
	}
	checkValueEasesTogether(t, widthSteps, opacitySteps)
	grown := memberBounds(t, d.bar)
	if grown[1].W <= rest[1].W {
		t.Fatalf("the hovered battery is %dpx wide, want wider than its %dpx at rest", grown[1].W, rest[1].W)
	}
	extent := unionOf(groupRest, group(t, d.bar).Bounds())
	for i, px := range painted {
		if px > extent.W*extent.H {
			t.Errorf("frame %d painted %d px, more than the %v the group spans", i+1, px, extent)
		}
	}

	d.pointAt(t, "")
	if !d.frames.Busy() {
		t.Error("leaving landed at once, want it eased over frames")
	}
	shrunk, damaged, left := group(t, d.bar).Bounds(), false, 0
	for ; d.frames.Busy(); left++ {
		if left == 120 {
			t.Fatal("leaving never came to rest")
		}
		st := d.frames.Frame(t)
		damaged = damaged || len(st.Damage) > 0
		before := shrunk
		shrunk = group(t, d.bar).Bounds()
		for _, r := range st.Damage {
			if bounds := d.frames.DeviceRect(before.Union(shrunk)); !within(r, bounds) {
				t.Errorf("leaving frame %d: the frame damaged %v, outside the group's %v", left+1, r, bounds)
			}
		}
	}
	if !damaged {
		t.Error("leaving damaged nothing, want the shrinking group's frames")
	}
	if battery.LabelShown() || !sameInts(widths(memberBounds(t, d.bar)), widths(rest)) {
		t.Errorf("after leaving the label shows %v and the members are %v wide, want it hidden and %v", battery.LabelShown(), widths(memberBounds(t, d.bar)), widths(rest))
	}
}

// checkValueEasesTogether compares a value's width and opacity frame
// by frame: both part way in on one frame, neither running ahead of the
// other by more than a frame's step of the width's own easing.
func checkValueEasesTogether(t *testing.T, widths, opacities []float64) {
	t.Helper()
	t.Logf("widths %v\nopacities %v", widths, opacities)
	step := 0.0
	for i := 1; i < len(widths); i++ {
		step = max(step, widths[i]-widths[i-1])
	}
	eased := false
	for i := range widths {
		if widths[i] > 0 && widths[i] < 1 && opacities[i] > 0 && opacities[i] < 1 {
			eased = true
		}
		if gap := widths[i] - opacities[i]; gap > step || -gap > step {
			t.Errorf("frame %d: the value's width is %v and its opacity %v, further apart than the %v of one frame", i+1, widths[i], opacities[i], step)
		}
	}
	if !eased {
		t.Error("no frame caught both the value's width and its opacity part way in")
	}
}

// With the label shown always the value shows at rest and the pointer
// changes nothing; with it never shown the pointer shows nothing either.
func TestTheLabelModeDecidesWhatTheHoverShows(t *testing.T) {
	anim.SetReduced(false)
	for _, mode := range []config.LabelMode{config.LabelAlways, config.LabelNever} {
		cfg := config.Defaults()
		cfg.Battery.Label = mode
		d := hostStatusBar(t, cfg)
		battery := sampleButton(t, d.bar, string(config.ModuleBattery))
		shown := mode == config.LabelAlways
		if battery.LabelShown() != shown {
			t.Errorf("%s at rest shows the label %v, want %v", mode, battery.LabelShown(), shown)
		}
		rest := memberBounds(t, d.bar)
		d.pointAt(t, config.ModuleBattery)
		if d.frames.Busy() {
			t.Errorf("%s: hovering started an animation", mode)
		}
		d.frames.Frame(t)
		if battery.LabelShown() != shown || !sameInts(widths(memberBounds(t, d.bar)), widths(rest)) {
			t.Errorf("%s hovered shows the label %v at widths %v, want %v at %v", mode, battery.LabelShown(), widths(memberBounds(t, d.bar)), shown, widths(rest))
		}
	}
}

// The dropdown open shows the value as the pointer does, and closing it
// hides the value again.
func TestAnOpenDropdownShowsTheValue(t *testing.T) {
	anim.SetReduced(true)
	defer anim.SetReduced(false)
	d := hostStatusBar(t, config.Defaults())
	battery := sampleButton(t, d.bar, string(config.ModuleBattery))
	release := battery.HoldOpen(false)
	if !battery.LabelShown() {
		t.Error("the open dropdown left the label hidden")
	}
	release()
	if battery.LabelShown() {
		t.Error("the closed dropdown left the label shown")
	}
}

// Under reduced motion the hovered value lands at once: no frame
// animates its width or its opacity.
func TestUnderReducedMotionTheHoverLandsAtOnce(t *testing.T) {
	anim.SetReduced(true)
	defer anim.SetReduced(false)
	d := hostStatusBar(t, config.Defaults())
	rest := memberBounds(t, d.bar)
	battery := sampleButton(t, d.bar, string(config.ModuleBattery))
	d.pointAt(t, config.ModuleBattery)
	if d.frames.Busy() {
		t.Error("the hover started an animation under reduced motion")
	}
	d.frames.Frame(t)
	if !battery.LabelShown() || memberBounds(t, d.bar)[1].W <= rest[1].W {
		t.Errorf("one frame after the hover the label shows %v at %dpx, want it whole and wider than %dpx", battery.LabelShown(), memberBounds(t, d.bar)[1].W, rest[1].W)
	}
	width, opacity := battery.ValueRevealers()
	if width.Progress() != 1 || opacity.Progress() != 1 {
		t.Errorf("the value's width is %v and its opacity %v shown, want both whole", width.Progress(), opacity.Progress())
	}
	d.pointAt(t, "")
	if d.frames.Busy() {
		t.Error("leaving started an animation under reduced motion")
	}
}

// iconStep is a state change of a module's bundled animated icon.
type iconStep struct {
	icon     string
	from, to config.IconState
}

// statusIconSteps are the changes the status icons animate: a level
// step, charging, connecting and connected, unread.
var statusIconSteps = []iconStep{
	{config.BrightnessAnimatedIcon, config.BrightnessLow, config.BrightnessHigh},
	{config.BatteryAnimatedIcon, config.BatteryLow, config.BatteryMedium},
	{config.BatteryAnimatedIcon, config.BatteryMedium, config.BatteryCharging},
	{config.SpeakerAnimatedIcon, config.SpeakerLow, config.SpeakerHigh},
	{config.SpeakerAnimatedIcon, config.SpeakerHigh, config.SpeakerMuted},
	{config.MicAnimatedIcon, config.MicOn, config.MicOff},
	{config.MicAnimatedIcon, config.MicOff, config.MicOn},
	{config.BluetoothAnimatedIcon, config.BluetoothDisconnected, config.BluetoothConnected},
	{config.WifiAnimatedIcon, config.WifiOffline, config.WifiAcquiring},
	{config.WifiAnimatedIcon, config.WifiLow, config.WifiFull},
	{config.NotificationAnimatedIcon, config.NotificationIdle, config.NotificationUnread},
}

// stepIcon draws a module's bundled icon in step's first state, moves it
// to the second through ShowIcon as the modules do, and reports whether
// the move scheduled frames.
func stepIcon(t *testing.T, step iconStep) bool {
	t.Helper()
	icon := bundledIcon(t, step.icon, step.from)
	frames := treetest.NewFrames(treetest.DrawRaster)
	frames.Start(t, icon, IconPx, IconPx, 120, render.RGB(0, 0, 0))
	frames.Frame(t)
	if !frames.SettleIdle(t, 240) {
		t.Fatalf("%s never came to rest in %s", step.icon, step.from)
	}
	ShowIcon(icon, config.IconChoice{Name: step.icon, State: step.to})
	frames.Frame(t)
	if icon.Err() != nil {
		t.Fatalf("%s to %s: %v", step.icon, step.to, icon.Err())
	}
	return frames.Busy()
}

// Each status icon animates its state changes, and under reduced motion
// the same changes land at once without a frame.
func TestStatusIconsAnimateTheirStatesUnlessMotionIsReduced(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		anim.SetReduced(reduced)
		for _, step := range statusIconSteps {
			if animates := stepIcon(t, step); animates == reduced {
				t.Errorf("reduced motion %v: %s from %s to %s animates %v", reduced, step.icon, step.from, step.to, animates)
			}
		}
	}
	anim.SetReduced(false)
}
