package bar

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/service/powersupply"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/ui/widget"
)

func speakers(index uint32, description string) pulse.OutputDevice {
	return pulse.OutputDevice{Key: pulse.DeviceKey{Index: index}, Description: description, Volume: pct(40)}
}

func volumeDashboard(t *testing.T, src *fakePulseSource) *dashboardView {
	t.Helper()
	ctx := newTestContext(t, config.Defaults())
	ctx.Pulse = src
	return openDashboard(t, ctx, noRadiosDashboard)
}

func TestTheVolumeIconSaysMutedOrShowsTheLevel(t *testing.T) {
	for _, c := range []struct {
		name  string
		muted bool
		level float64
		icon  string
	}{
		{"unmuted at 40%", false, 40, symbolic.Volume1},
		{"unmuted at 90%", false, 90, symbolic.Volume2},
		{"muted at 40%", true, 40, symbolic.VolumeX},
	} {
		t.Run(c.name, func(t *testing.T) {
			v := volumeDashboard(t, &fakePulseSource{dev: pulse.Device{Description: "Speakers", Volume: pct(c.level), Muted: c.muted}, ticks: make(chan struct{}, 1)})
			mute := classedButton(t, v, "dashboard-volume-icon")
			icon := treetest.First[*widget.Icon](t, mute)
			if icon.Name() != c.icon {
				t.Errorf("the volume icon is %q, want %q", icon.Name(), c.icon)
			}
			row := classedBox(t, v, "dashboard-slider-row")
			if row.HasClass("muted") != c.muted {
				t.Errorf("the slider row muted %v, want %v: the level reads as held while muted", row.HasClass("muted"), c.muted)
			}
		})
	}
}

func TestTheOutputSwitchesToTheNextDevice(t *testing.T) {
	built := speakers(1, "Core Ultra 200V Series Processors HD Audio Speaker")
	hdmi := speakers(2, "HDMI")
	src := &fakePulseSource{dev: built.Device, outputs: []pulse.OutputDevice{built, hdmi}, ticks: make(chan struct{}, 1), defaulted: make(chan pulse.DeviceKey, 1)}
	v := volumeDashboard(t, src)
	switchOutput := classedButton(t, v, "output-switch-btn")
	if !switchOutput.Visible() {
		t.Fatal("two outputs and no switch between them")
	}
	if got := switchOutput.TooltipText(); got != shelllocale.T("dropdown-dashboard-switch-output") {
		t.Errorf("the switch reads %q", got)
	}
	onHeadlessLoop(v.ctx.loop, func() bool { switchOutput.OnClick(); return true })
	select {
	case key := <-src.defaulted:
		if key != hdmi.Key {
			t.Errorf("the switch made %v the default, want the next output %v", key, hdmi.Key)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the switch never set a default output")
	}

	single := volumeDashboard(t, &fakePulseSource{dev: built.Device, outputs: []pulse.OutputDevice{built}, ticks: make(chan struct{}, 1)})
	if classedButton(t, single, "output-switch-btn").Visible() {
		t.Error("one output shows a switch with nowhere to go")
	}
}

// The switch cycles only through outputs with something plugged in;
// an unplugged default still counts, as the output in use.
func TestTheOutputSwitchSkipsOutputsWithNothingPluggedIn(t *testing.T) {
	built := speakers(1, "Speaker")
	hdmi := speakers(2, "HDMI")
	hdmi.Device = unplug(hdmi.Device)
	switchShown := func(def pulse.Device, outputs ...pulse.OutputDevice) bool {
		v := volumeDashboard(t, &fakePulseSource{dev: def, outputs: outputs, ticks: make(chan struct{}, 1)})
		return classedButton(t, v, "output-switch-btn").Visible()
	}
	if switchShown(built.Device, built, hdmi) {
		t.Error("a switch to an HDMI output with no display")
	}
	if !switchShown(hdmi.Device, built, hdmi) {
		t.Error("no switch away from an unplugged default")
	}
	plugged := speakers(2, "HDMI")
	if !switchShown(built.Device, built, plugged) {
		t.Error("no switch to an HDMI output with a display")
	}
}

func TestALongOutputNameNeverWidensTheDashboard(t *testing.T) {
	long := strings.Repeat("Core Ultra 200V Series Processors HD Audio Speaker ", 4)
	ctx := styledContext(t, config.Defaults())
	ctx.Pulse = &fakePulseSource{dev: pulse.Device{Description: long, Volume: pct(40)}, ticks: make(chan struct{}, 1)}
	v := openDashboard(t, ctx, noRadiosDashboard)
	device := classedWidget(t, v, "controls-device").(*widget.Label)
	if device.Text() != long {
		t.Fatalf("the device label reads %q", device.Text())
	}
	width, _, _ := dropdownDims(config.DropdownDashboard, ctx.Config)
	got := onLoopOf(ctx, func() int {
		panel := dropdownPanel(config.DropdownDashboard, ctx.Config, v).content
		tree := dropdownTree(panel, ctx.Config)
		ctx.Theme.Attach(tree)
		widget.SizeWithinAsChild(tree, widget.Size{W: 2000, H: 4000})
		return panel.Measure(widget.Row, widget.Unknown).Nat
	})
	if got != width {
		t.Errorf("the dashboard asks for %dpx across with a long output name, want its %dpx", got, width)
	}
}

func layoutContext(t *testing.T) ModuleContext {
	t.Helper()
	ctx := styledContext(t, config.Defaults())
	ctx.Pulse = &fakePulseSource{dev: pulse.Device{Description: "Speakers", Volume: pct(40)}, ticks: make(chan struct{}, 1)}
	ctx.Battery = newFakeBattery(powersupply.Device{Percentage: 64, IsPresent: true, State: powersupply.StateDischarging, TimeToEmpty: 3 * time.Hour})
	return ctx
}

func scrollRange(t *testing.T, ctx ModuleContext, monH int) int {
	t.Helper()
	v := openDashboard(t, ctx, noRadiosDashboard)
	return onLoopOf(ctx, func() int {
		panel := dropdownPanel(config.DropdownDashboard, ctx.Config, v).panel
		panel.clamp(monH)
		rev := dropdownTree(panel, ctx.Config)
		tree := rev
		rev.SetRevealed(true)
		rev.Finish()
		ctx.Theme.Attach(tree)
		for range 2 {
			sz := widget.SizeWithinAsChild(tree, widget.Size{W: 2000, H: 4000})
			tree.Arrange(render.Rect{W: sz.W, H: sz.H})
		}
		content := v.scroll.Children()[0]
		return widget.SizeWithinAsChild(content, widget.Size{W: v.scroll.Bounds().W, H: 1 << 14}).H - v.scroll.Bounds().H
	})
}

func TestTheCommonCardsFitWithoutScrollingOnA1200PixelOutput(t *testing.T) {
	ctx := layoutContext(t)
	if over := scrollRange(t, ctx, 1200); over > 0 {
		t.Errorf("an idle dashboard on a 1200px tall output scrolls by %dpx, want every card in view", over)
	}
	ctx.Media = newFakeMedia(mpris.Player{BusName: "org.mpris.MediaPlayer2.x", Title: "Song", Artist: "Band", State: mpris.StatePlaying})
	if over := scrollRange(t, ctx, 1200); over > 0 {
		t.Errorf("a dashboard playing media on a 1200px tall output scrolls by %dpx, want every card in view", over)
	}
	if over := scrollRange(t, ctx, 600); over <= 0 {
		t.Error("on a 600px tall output the dashboard does not scroll, so its cards spill past the panel")
	}
}

func TestTheBatteryAndNetworkCardsShareTheirRowEqually(t *testing.T) {
	ctx := layoutContext(t)
	v := openDashboard(t, ctx, noRadiosDashboard)
	attachTheme(ctx, v)
	arrangeDropdown(ctx, v, 380, 900)
	row := classedBox(t, v, "dashboard-info-row")
	kids := row.Children()
	if len(kids) != 2 {
		t.Fatalf("the info row holds %d cards, want battery and network", len(kids))
	}
	battery, network := boundsOf(kids[0]), boundsOf(kids[1])
	if d := battery.W - network.W; d < -1 || d > 1 {
		t.Errorf("the battery card is %dpx wide and the network card %dpx, want them equal", battery.W, network.W)
	}
	for _, stat := range treetest.WithClass(v, "speed-stat") {
		value := treetest.WithClass(stat, "speed-value")[0]
		unit := treetest.WithClass(stat, "speed-unit")[0]
		if vb, ub := boundsOf(value), boundsOf(unit); ub.Y >= vb.Y+vb.H || ub.X < vb.X+vb.W {
			t.Errorf("a speed's unit sits at %+v, off the line of its value at %+v", ub, vb)
		}
	}

	if up, down := speedBounds(t, v); down.Y < up.Y+up.H {
		t.Errorf("beside the battery card the download %+v is not stacked under the upload %+v", down, up)
	}

	ctx.Battery = newFakeBattery(powersupply.Device{})
	absent := openDashboard(t, ctx, noRadiosDashboard)
	attachTheme(ctx, absent)
	arrangeDropdown(ctx, absent, 380, 900)
	if up, down := speedBounds(t, absent); up.Y != down.Y || down.X < up.X+up.W {
		t.Errorf("with no battery present the upload %+v and download %+v are not on one line", up, down)
	}

	ctx.Battery = nil
	alone := openView(t, ctx, noRadiosDashboard).(*dashboardView)
	if got := len(classedBox(t, alone, "dashboard-info-row").Children()); got != 1 {
		t.Errorf("without a battery the info row holds %d cards, want the network card alone", got)
	}
	refreshDashboard(alone)
	attachTheme(ctx, alone)
	arrangeDropdown(ctx, alone, 380, 900)
	if up, down := speedBounds(t, alone); up.Y != down.Y || down.X < up.X+up.W {
		t.Errorf("without a battery the upload %+v and download %+v are not on one line", up, down)
	}
}

// speedBounds is where the upload and download speeds sit.
func speedBounds(t *testing.T, v widget.Widget) (up, down render.Rect) {
	t.Helper()
	stats := treetest.WithClass(v, "speed-stat")
	if len(stats) != 2 {
		t.Fatalf("the network card shows %d speeds, want upload and download", len(stats))
	}
	return boundsOf(stats[0]), boundsOf(stats[1])
}

func TestTheBatteryCardSaysWhatThePowerSaverToggleCannot(t *testing.T) {
	ctx := layoutContext(t)
	dev := powersupply.Device{Percentage: 79, IsPresent: true, State: powersupply.StatePendingCharge}
	ctx.Battery = newFakeBattery(dev)
	held := charge.State{Limit: charge.Limit80, Reason: charge.ReasonHolding, Dock: charge.DockUnknown}
	policy := &fakeCharge{}
	policy.set(held, true)
	ctx.Charge = policy
	v := openDashboard(t, ctx, noRadiosDashboard)
	state := classedWidget(t, v, "battery-state").(*widget.Label)
	if state.Text() != batteryStateLabel(dev) {
		t.Errorf("the battery state reads %q, want %q", state.Text(), batteryStateLabel(dev))
	}
	limit := classedWidget(t, v, "battery-limit").(*widget.Label)
	if want := dashboardChargeLimit(held, true); !limit.Visible() || limit.Text() != want {
		t.Errorf("the charge limit shows %v reading %q, want %q", limit.Visible(), limit.Text(), want)
	}
	card := dashboardCardHeaded(t, v, shelllocale.T("dropdown-dashboard-battery"))
	walkTree(card, func(w widget.Widget) bool {
		if l, ok := w.(*widget.Label); ok {
			for _, profile := range []string{shelllocale.T("dropdown-battery-profile-saver"), shelllocale.T("dropdown-dashboard-power-saver")} {
				if l.Text() == profile {
					t.Errorf("the battery card repeats the power profile %q the toggle shows", profile)
				}
			}
		}
		return true
	})

	ctx.Battery = newFakeBattery(powersupply.Device{Percentage: 79, IsPresent: true, State: powersupply.StateDischarging})
	policy.set(charge.State{Limit: charge.Limit80, Reason: charge.ReasonUnplug, Dock: charge.DockUnknown}, true)
	v = openDashboard(t, ctx, noRadiosDashboard)
	if classedWidget(t, v, "battery-limit").(*widget.Label).Visible() {
		t.Error("the charge limit shows with none in force")
	}
}

func TestQuickActionStatesAreEachTheirOwn(t *testing.T) {
	ctx := lookContext(t)
	v := openDashboard(t, ctx, noRadiosDashboard)
	attachTheme(ctx, v)
	arrangeDropdown(ctx, v, 380, 900)
	actions := quickActionButtons(t, v)
	on, off := actions[3], actions[4]
	if !on.HasClass("active") || off.HasClass("active") {
		t.Fatalf("Do Not Disturb active %v, Keep Awake active %v; want on and off", on.HasClass("active"), off.HasClass("active"))
	}
	tile := func(b *widget.Button) widget.Widget { return treetest.WithClass(b, "quick-action-icon")[0] }
	label := func(b *widget.Button) widget.Widget { return treetest.WithClass(b, "quick-action-label")[0] }
	if widget.CascadeColor(label(off)) != widget.CascadeColor(label(on)) {
		t.Errorf("an off toggle's label is %#08x and an on one's %#08x: the off label loses contrast", uint32(widget.CascadeColor(label(off))), uint32(widget.CascadeColor(label(on))))
	}
	if widget.StyleBackground(tile(on)) == widget.StyleBackground(tile(off)) {
		t.Error("on and off tiles share one background")
	}
	if bg := widget.StyleBackground(off); bg.A() != 0 {
		t.Errorf("an off toggle's button paints %#08x behind its tile, a state beside on and off", uint32(bg))
	}

	if err := onLoopOf(ctx, func() error { return (&widget.Router{Root: v}).SetFocus(off) }); err != nil {
		t.Fatal(err)
	}
	if bg := widget.StyleBackground(off); bg.A() != 0 {
		t.Errorf("a focused toggle paints %#08x behind its tile, a third look beside on and off", uint32(bg))
	}
}

func TestControlsOfAHiddenCardTakeNoArrowKeyFocus(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	media := newFakeMedia()
	ctx.Media = media
	v := openDashboard(t, ctx, noRadiosDashboard)
	play := widget.Widget(classedButton(t, v, "play"))
	if slices.Contains(focusablesUnder(v.root, nil), play) {
		t.Error("the play button of the hidden media card is in the arrow keys' focus order")
	}
	media.mu.Lock()
	media.players, media.active = []mpris.Player{{BusName: "org.mpris.MediaPlayer2.x", Title: "Song", State: mpris.StatePlaying}}, 0
	media.mu.Unlock()
	refreshDashboard(v)
	if !slices.Contains(focusablesUnder(v.root, nil), play) {
		t.Error("the play button of the shown media card left the arrow keys' focus order")
	}
}
