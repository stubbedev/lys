package bar

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/service/brightness"
)

// brightnessOne is the only widget of type T carrying class under
// root, failing the test otherwise.
func brightnessOne[T widget.Widget](t *testing.T, root widget.Widget, class string) T {
	t.Helper()
	for _, w := range treetest.All[T](root) {
		if widget.HasClass(w, class) {
			return w
		}
	}
	var zero T
	t.Fatalf("no %T with class %q under the tree", zero, class)
	return zero
}

// The device list sits bare in the stack — Rust has no
// ScrolledWindow; the panel grows instead.
func TestBrightnessListIsNotInAScroll(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	source := &fakeBrightnessSource{devices: []brightness.Device{
		{Name: "intel_backlight", Type: brightness.TypeFirmware, Brightness: 50, Max: 100},
	}}
	ctx.Brightness = source
	v := openView(t, ctx, brightnessDropdown).(*brightnessView)
	if v.body.Visible() != "devices" {
		t.Fatalf("page %q, want devices", v.body.Visible())
	}
	if n := len(treetest.All[*widget.Scroll](v)); n != 0 {
		t.Errorf("%d scrolled windows in the tree; the Rust list is bare", n)
	}
	if n := len(brightnessCards(v)); n != 1 {
		t.Errorf("the list holds %d items, want the one device", n)
	}
}

func TestABrightnessSliderWriteIsBoundedByTheOffLoopTimeout(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	source := &fakeBrightnessSource{devices: []brightness.Device{
		{Name: "intel_backlight", Type: brightness.TypeFirmware, Brightness: 50, Max: 100},
	}}
	ctx.Brightness = source
	v := openView(t, ctx, brightnessDropdown).(*brightnessView)
	v.write(source.devices, 30)()
	deadlines := source.recordedDeadlines()
	if len(deadlines) != 1 || deadlines[0] <= 0 || deadlines[0] > offLoopTimeout {
		t.Errorf("the write ran with %v left, want one write with a deadline within %v", deadlines, offLoopTimeout)
	}
}

// The empty state follows mod.rs:96-111: the description wraps,
// centers, and caps at 32 characters — only the description; the
// title stays as the template builds it.
func TestBrightnessEmptyStateIconAndDescription(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.Brightness = &fakeBrightnessSource{}
	v := openView(t, ctx, brightnessDropdown).(*brightnessView)
	if v.body.Visible() != "empty" {
		t.Fatalf("page %q, want empty", v.body.Visible())
	}
	empty := treetest.WithClass(v, "brightness-empty")
	if len(empty) != 1 || !widget.HasClass(empty[0], "empty-state") {
		t.Fatalf("empty state classes = %v, want brightness-empty + empty-state",
			len(empty))
	}
	desc := brightnessOne[*widget.Label](t, empty[0], "description")
	if !desc.Wrap() || desc.Alignment() != render.AlignCenter {
		t.Errorf("description wrap=%v align=%v, want wrapped and centered", desc.Wrap(), desc.Alignment())
	}
	if title := brightnessOne[*widget.Label](t, empty[0], "title"); title.Wrap() {
		t.Error("the title wraps")
	}
}

func TestFriendlyDeviceName(t *testing.T) {
	internal := i18n.T("dropdown-brightness-device-internal")
	external := i18n.T("dropdown-brightness-device-external")
	keyboard := i18n.T("dropdown-brightness-device-keyboard")
	for _, tc := range []struct {
		raw  string
		kind brightness.Type
		want string
	}{
		{"intel_backlight", brightness.TypeRaw, internal},
		{"amdgpu_bl0", brightness.TypeRaw, internal},
		{"acpi_video0", brightness.TypeRaw, internal},
		{"nvidia_0", brightness.TypeRaw, internal},
		{"panel", brightness.TypeFirmware, internal},
		{"panel", brightness.TypePlatform, internal},
		{"ddcci5", brightness.TypeDDC, external},
		{"dev-i2c-3", brightness.TypeRaw, external},
		// The keyboard check runs before the backlight one.
		{"tpacpi::kbd_backlight", brightness.TypePlatform, keyboard},
		{"Keyboard", brightness.TypeRaw, keyboard},
		// Nothing matches: the prettified identifier, separators collapsed.
		{"my_panel-x  two", brightness.TypeRaw, "My Panel X Two"},
		{"élan", brightness.TypeRaw, "Élan"},
	} {
		if got := friendlyDeviceName(tc.raw, tc.kind); got != tc.want {
			t.Errorf("friendlyDeviceName(%q, %v) = %q, want %q", tc.raw, tc.kind, got, tc.want)
		}
	}
}

func TestDisplaysNameNamesEachKindOnceInOrder(t *testing.T) {
	internal := i18n.T("dropdown-brightness-device-internal")
	external := i18n.T("dropdown-brightness-device-external")
	if got := displaysName([]brightness.Device{{Name: "intel_backlight", Type: brightness.TypeFirmware}}); got != internal {
		t.Errorf("one panel = %q, want %q", got, internal)
	}
	got := displaysName([]brightness.Device{
		{Name: "intel_backlight", Type: brightness.TypeFirmware},
		{Name: "ddci2c-12", Type: brightness.TypeDDC},
		{Name: "ddci2c-14", Type: brightness.TypeDDC},
	})
	if want := internal + " · " + external; got != want {
		t.Errorf("a panel and two monitors = %q, want %q", got, want)
	}
}

// brightnessCards is the device cards in the list, in order.
func brightnessCards(v *brightnessView) []widget.Widget {
	return treetest.WithClass(v.list, "brightness-device")
}

func TestBrightnessDropdownEmptyWithoutDevices(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	v := openView(t, ctx, brightnessDropdown).(*brightnessView)
	if v.body.Visible() != "empty" {
		t.Errorf("no service: page %q, want empty", v.body.Visible())
	}
	ctx.Brightness = &fakeBrightnessSource{}
	v = openView(t, ctx, brightnessDropdown).(*brightnessView)
	if v.body.Visible() != "empty" {
		t.Errorf("no devices: page %q, want empty", v.body.Visible())
	}
}

func TestTheBrightnessDropdownSetsEveryDisplayToOneLevel(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	source := &fakeBrightnessSource{devices: []brightness.Device{
		{Name: "intel_backlight", Type: brightness.TypeFirmware, Brightness: 60, Max: 100},
		{Name: "ddci2c-12", Type: brightness.TypeDDC, Brightness: 20, Max: 100},
	}}
	ctx.Brightness = source
	v := openView(t, ctx, brightnessDropdown).(*brightnessView)
	if v.body.Visible() != "devices" || len(brightnessCards(v)) != 1 {
		t.Fatalf("page %q with %d rows, want one row for both displays", v.body.Visible(), len(brightnessCards(v)))
	}
	if got := onHeadlessLoop(v.ctx.loop, v.slider.Value); got != 40 {
		t.Errorf("slider = %v, want the mean 40", got)
	}
	doOnLoopOf(ctx, func() { v.slider.Knob.SetValue(70) })
	waitHeadless(t, ctx.loop, "both writes", func() bool { return len(source.recorded()) == 2 })
	want := []brightnessSet{{"intel_backlight", 70}, {"ddci2c-12", 70}}
	if got := source.recorded(); !slices.Equal(got, want) {
		t.Errorf("sets = %+v, want %+v", got, want)
	}
}

func TestTheBrightnessDropdownWritesNothingUntilTheSliderMoves(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	source := &fakeBrightnessSource{devices: []brightness.Device{
		{Name: "intel_backlight", Type: brightness.TypeFirmware, Brightness: 60, Max: 100},
		{Name: "ddci2c-12", Type: brightness.TypeDDC, Brightness: 20, Max: 100},
	}}
	ctx.Brightness = source
	openView(t, ctx, brightnessDropdown)
	time.Sleep(quietWindow)
	if got := source.recorded(); len(got) != 0 {
		t.Errorf("opening the dropdown evened the displays out: %+v", got)
	}
}

// A level change moves the slider; no device shows the empty state;
// the follow loop stops on close.
func TestBrightnessDropdownFollowsLevels(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	source := &fakeBrightnessSource{
		devices: []brightness.Device{{Name: "intel_backlight", Brightness: 20, Max: 100}},
		ticks:   make(chan struct{}, 1),
	}
	ctx.Brightness = source
	v := openView(t, ctx, brightnessDropdown).(*brightnessView)
	slider := onHeadlessLoop(v.ctx.loop, func() *widgets.DebouncedSlider { return v.slider })

	source.setDevices([]brightness.Device{{Name: "intel_backlight", Brightness: 80, Max: 100}})
	source.ticks <- struct{}{}
	waitHeadless(t, ctx.loop, "the level update", func() bool { return slider.Value() == 80 })
	if len(source.recorded()) != 0 {
		t.Error("a backend level change wrote the device back")
	}

	source.setDevices(nil)
	source.ticks <- struct{}{}
	waitHeadless(t, v.ctx.loop, "the empty page", func() bool { return v.body.Visible() == "empty" })

	closeView(ctx, v)
	source.setDevices([]brightness.Device{{Name: "intel_backlight", Brightness: 5, Max: 100}})
	select {
	case source.ticks <- struct{}{}:
	default:
	}
	// A tick after close never lands: the page stays empty.
	time.Sleep(quietWindow)
	if onHeadlessLoop(v.ctx.loop, func() string { return v.body.Visible() }) != "empty" {
		t.Fatal("a tick after close rebuilt the closed dropdown")
	}
}

// The device card hugs its rows: the page stack sizes each page on its
// own, so the card does not grow to the empty state's height.
func TestBrightnessCardHugsItsRows(t *testing.T) {
	ctx := styledContext(t, config.Defaults())
	ctx.Brightness = &fakeBrightnessSource{devices: []brightness.Device{
		{Name: "ddcci5", Type: brightness.TypeDDC, Brightness: 10, Max: 100},
	}}
	v := openView(t, ctx, brightnessDropdown).(*brightnessView)
	attachTheme(ctx, v)
	arrangeDropdown(ctx, v, 320, 600)
	card := treetest.WithClass(v, "brightness-devices")[0]
	rows := treetest.WithClass(v.list, "brightness-device")[0]
	if extra := boundsOf(card).H - boundsOf(rows).H; extra > 2 {
		t.Errorf("the card is %dpx taller than its one row", extra)
	}
}

// A slow display's stale level, read while the slider's write is still
// running, does not snap the slider back: the write lands first, and
// only then does the device's level count again.
func TestBrightnessSliderHoldsWhileItsWriteRuns(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	gate := make(chan struct{})
	source := &fakeBrightnessSource{devices: []brightness.Device{{Name: "ddcci5", Type: brightness.TypeDDC, Brightness: 50, Max: 100}}, gate: gate}
	ctx.Brightness = source
	v := openView(t, ctx, brightnessDropdown).(*brightnessView)
	slider := v.slider
	onHeadlessLoop(ctx.loop, func() bool { slider.Knob.SetValue(70); return true })
	waitHeadless(t, ctx.loop, "the write to start", func() bool { return len(source.recorded()) == 1 })
	onHeadlessLoop(v.ctx.loop, func() bool { v.apply(v.read(t.Context())); return true })
	if got := onHeadlessLoop(ctx.loop, slider.Value); got != 70 {
		t.Errorf("the display's stale level moved the slider to %v while its write ran", got)
	}
	close(gate)
}

// Without automatic brightness the dropdown has no card for it.
func TestBrightnessDropdownWithoutAutomaticBrightness(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.Brightness = &fakeBrightnessSource{}
	v := openView(t, ctx, brightnessDropdown).(*brightnessView)
	if n := len(treetest.WithClass(v, "brightness-auto")); n != 0 || v.auto != nil {
		t.Errorf("%d automatic brightness cards without automatic brightness", n)
	}
}

// The automatic brightness card shows only while it runs: following,
// it says so; paused, it offers the button handing control back, which
// resumes it off the loop.
func TestBrightnessDropdownShowsAndResumesAutomaticBrightness(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.Brightness = &fakeBrightnessSource{}
	auto := &fakeAutoBrightness{}
	ctx.AutoBrightness = auto
	v := openView(t, ctx, brightnessDropdown).(*brightnessView)
	card := v.auto
	if onHeadlessLoop(card.ctx.loop, card.card.Visible) {
		t.Fatal("the card shows while the user alone sets the backlight")
	}

	auto.set(brightness.ControlFollowing)
	waitHeadless(t, card.ctx.loop, "the following card", func() bool {
		return card.card.Visible() && itemText(card.item, "description") == i18n.T("dropdown-brightness-auto-following")
	})
	if onHeadlessLoop(card.ctx.loop, card.resume.Visible) {
		t.Error("following automatic brightness offers to resume")
	}

	auto.set(brightness.ControlPaused)
	waitHeadless(t, card.ctx.loop, "the paused card", func() bool {
		return card.resume.Visible() && itemText(card.item, "description") == i18n.T("dropdown-brightness-auto-paused")
	})
	onHeadlessLoop(card.ctx.loop, func() bool { card.resume.OnClick(); return true })
	waitHeadless(t, card.ctx.loop, "the resume call", func() bool { return auto.resumed() == 1 })

	auto.set(brightness.ControlManual)
	waitHeadless(t, card.ctx.loop, "the card gone", func() bool { return !card.card.Visible() })
}

// A change while the dropdown is hidden does not reach it; showing it
// again shows the control it missed.
func TestBrightnessDropdownStopsFollowingControlWhileHidden(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.Brightness = &fakeBrightnessSource{}
	auto := &fakeAutoBrightness{}
	ctx.AutoBrightness = auto
	v := openView(t, ctx, brightnessDropdown).(*brightnessView)
	hideView(ctx, v)
	auto.set(brightness.ControlFollowing)
	time.Sleep(quietWindow)
	if onHeadlessLoop(v.ctx.loop, v.auto.card.Visible) {
		t.Error("a change while hidden showed the card")
	}
	reopenView(ctx, v)
	if !onHeadlessLoop(v.ctx.loop, v.auto.card.Visible) {
		t.Error("showing the dropdown again did not show the control it missed")
	}
}
