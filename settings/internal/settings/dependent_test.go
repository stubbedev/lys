package settings

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/ui/widget"
)

func TestARowFollowsTheSwitchThatEnablesIt(t *testing.T) {
	k := testKit(t, "bar:\n  dropdown-shadow: false\n")
	spec := pageSpec{id: "deps", header: "settings-page-overview", sections: []sectionSpec{{title: "settings-section-general", rows: []rowSpec{
		field("bar.dropdown-shadow"), field("bar.dropdown-opacity", enabledBy("bar.dropdown-shadow")),
	}}}}
	p := buildPage(k, spec)
	dependent := p.rows[1]
	if widget.IsEnabled(dependent.widget()) {
		t.Fatal("a row is enabled while its switch is off")
	}
	if err := p.rows[0].be.place("bar.dropdown-shadow").set(true); err != nil {
		t.Fatal(err)
	}
	if !widget.IsEnabled(dependent.widget()) || !widget.IsEnabled(p.rows[0].widget()) {
		t.Errorf("with the switch on the row is enabled %v, the switch %v", widget.IsEnabled(dependent.widget()), widget.IsEnabled(p.rows[0].widget()))
	}
}

func fractionOver(t *testing.T, stored *any) *slider {
	t.Helper()
	var r rowSpec
	fraction(&r)
	s := memoryPlace(stored, nil)
	return mustPartAt[*slider](r.editor(testKit(t, ""), s, config.FieldMeta{}).widget())
}

func TestAFractionShowsAndWritesAWholePercent(t *testing.T) {
	var stored any = 0.35
	c := fractionOver(t, &stored)
	if got := c.root.Value(); got != 35 {
		t.Fatalf("0.35 shows as %v", got)
	}
	c.root.OnCommit(80)
	if stored != 0.8 {
		t.Errorf("80%% stored %v, want 0.8", stored)
	}
	stored = int64(1)
	c = fractionOver(t, &stored)
	if got := c.root.Value(); got != 100 {
		t.Errorf("a whole 1 shows as %v", got)
	}
}

func TestSoftPixelsKeepAValuePastTheSlider(t *testing.T) {
	var r rowSpec
	softPixels(0, 48)(&r)
	var stored any = int64(400)
	s := memoryPlace(&stored, nil)
	c := mustPartAt[*softRange](r.editor(testKit(t, ""), s, config.FieldMeta{Kind: config.FieldInt, Min: 0, Max: 1 << 31}).widget())
	if got := c.number.root.Value(); got != 400 {
		t.Fatalf("400 px reads %v in the number", got)
	}
	c.root.OnCommit(12)
	if stored != int64(12) {
		t.Errorf("the slider stored %v", stored)
	}
}

func rowOf(t *testing.T, p *settingsPage, path string) *fieldRow {
	t.Helper()
	i := slices.IndexFunc(p.rows, func(r *fieldRow) bool { return r.path == path && !r.action })
	if i < 0 {
		t.Fatalf("no %s row", path)
	}
	return p.rows[i]
}

func setRow(t *testing.T, p *settingsPage, path string, v any) {
	t.Helper()
	r := rowOf(t, p, path)
	if err := r.be.place(path).set(v); err != nil {
		t.Fatal(err)
	}
}

func layoutPage(t *testing.T, k *kit, id string) *settingsPage {
	t.Helper()
	spec, ok := pageByID(layout(k.store.svc.Config(), bothParts), id)
	if !ok {
		t.Fatalf("no %s page", id)
	}
	return buildPage(k, spec)
}

func TestARowWithNoEffectHidesUntilItHasOne(t *testing.T) {
	k := testKit(t, "bar:\n  button-group-border-location: none\n  button-variant: basic\n")
	p := layoutPage(t, k, "bar")
	width, color := rowOf(t, p, "bar.button-group-border-width"), rowOf(t, p, "bar.button-group-border-color")
	padding := rowOf(t, p, "bar.button-icon-padding")
	if width.root.Visible() || color.root.Visible() {
		t.Fatalf("without a group border its width shows %v and its color %v", width.root.Visible(), color.root.Visible())
	}
	if padding.root.Visible() {
		t.Fatal("the icon padding shows on a basic button, which has no icon container")
	}
	setRow(t, p, "bar.button-group-border-location", "all")
	if !width.root.Visible() || !color.root.Visible() {
		t.Errorf("with a border its width shows %v and its color %v", width.root.Visible(), color.root.Visible())
	}
	setRow(t, p, "bar.button-variant", "icon-square")
	if !padding.root.Visible() {
		t.Error("the icon padding stays hidden on an icon-square button")
	}
}

func TestRevealingAHiddenRowLandsOnTheRowThatHidesIt(t *testing.T) {
	k := testKit(t, "bar:\n  border-location: none\n")
	p := layoutPage(t, k, "bar")
	i := slices.IndexFunc(p.targets, func(r *fieldRow) bool { return r != nil && r.path == "bar.border-width" })
	if got := p.reveal(i, nil); got == nil || got.path != "bar.border-location" {
		t.Fatalf("revealing the hidden border width landed on %v", got)
	}
	setRow(t, p, "bar.border-location", "top")
	if got := p.reveal(i, nil); got == nil || got.path != "bar.border-width" {
		t.Errorf("revealing the shown border width landed on %v", got)
	}
}

func TestARowFollowingAFieldWithoutARowIsAPageBug(t *testing.T) {
	k := testKit(t, "")
	spec := pageSpec{id: "deps", header: "settings-page-overview", sections: []sectionSpec{{title: "settings-section-general", rows: []rowSpec{
		field("bar.border-width", shownWhen("bar.border-location", valueNot("none"))),
	}}}}
	defer func() {
		if recover() == nil {
			t.Error("a row following a field the page has no row for built")
		}
	}()
	buildPage(k, spec)
}

func TestTheDockRowsFollowTheDockSwitch(t *testing.T) {
	k := testKit(t, "dock:\n  enabled: false\n  auto-hide: false\n  hover-zoom: true\n")
	p := layoutPage(t, k, "dock")
	icon, delay, zoom := rowOf(t, p, "dock.icon-size"), rowOf(t, p, "dock.auto-hide-delay-ms"), rowOf(t, p, "dock.hover-zoom-size")
	if widget.IsEnabled(icon.widget()) {
		t.Error("the dock's icon size is editable while the dock is off")
	}
	if delay.root.Visible() || !zoom.root.Visible() {
		t.Errorf("without auto-hide the delay shows %v; with hover zoom its size shows %v", delay.root.Visible(), zoom.root.Visible())
	}
	setRow(t, p, "dock.enabled", true)
	setRow(t, p, "dock.auto-hide", true)
	if !widget.IsEnabled(icon.widget()) || !delay.root.Visible() {
		t.Errorf("with the dock on the icon size is enabled %v; with auto-hide the delay shows %v", widget.IsEnabled(icon.widget()), delay.root.Visible())
	}
	setRow(t, p, "dock.hover-zoom", false)
	if zoom.root.Visible() {
		t.Error("the zoom size shows with hover zoom off")
	}
}

func TestADurationReadsInWholeMilliseconds(t *testing.T) {
	for ms, want := range map[float64]string{0: "0 ms", 1: "1 ms", 150: "150 ms", 1499.6: "1500 ms"} {
		if got := i18n.Unisolated(unitMilliseconds.format(0)(ms)); got != want {
			t.Errorf("%v ms reads %q, want %q", ms, got, want)
		}
	}
}

func TestDurationsAreSlidersThatKeepALongerValue(t *testing.T) {
	k := testKit(t, "animations:\n  duration-ms: 5000\n  ui-duration-ms: 150\ndock:\n  enabled: true\n  auto-hide: true\n")
	motion := layoutPage(t, k, "motion")
	long, ok := partAt[*softRange](rowOf(t, motion, "animations.duration-ms").ctl.widget())
	if !ok {
		t.Fatalf("the animation duration is a %T", rowOf(t, motion, "animations.duration-ms").ctl)
	}
	if got, end := long.number.root.Value(), long.root.Knob.Value(); got != 5000 || end != animationSliderMS {
		t.Errorf("5 s reads %v in the number and %v on the slider", got, end)
	}
	short := mustPartAt[*softRange](rowOf(t, motion, "animations.ui-duration-ms").ctl.widget())
	short.root.OnCommit(300)
	if got := k.store.value("animations.ui-duration-ms"); got != int64(300) {
		t.Errorf("sliding the UI duration to 300 ms stored %v", got)
	}
	dock := layoutPage(t, k, "dock")
	if _, ok := partAt[*softRange](rowOf(t, dock, "dock.auto-hide-delay-ms").ctl.widget()); !ok {
		t.Errorf("the dock's hide delay is a %T, not a slider", rowOf(t, dock, "dock.auto-hide-delay-ms").ctl)
	}
}

func speedCards(t *testing.T, configYAML string) (*kit, *choiceCards) {
	t.Helper()
	k := testKit(t, configYAML)
	return k, mustPartAt[*choiceCards](fieldControl(k, k.store, speedRow()).widget())
}

func TestASpeedSetsTheThreeDurationsTogether(t *testing.T) {
	k, c := speedCards(t, "")
	if c.current != "normal" {
		t.Fatalf("the default durations read as %q, want normal", c.current)
	}
	c.choose("fast")
	want := map[string]int64{"animations.duration-ms": 100, "animations.ui-duration-ms": 125, "animations.interaction-duration-ms": 75}
	for path, ms := range want {
		if got := k.store.value(path); got != ms {
			t.Errorf("fast stored %s = %v, want %d", path, got, ms)
		}
	}
	if c.current != "fast" {
		t.Errorf("after choosing fast the cards show %q", c.current)
	}
	c.choose("instant")
	if got := k.store.value("animations.ui-duration-ms"); got != int64(0) {
		t.Errorf("instant stored a UI duration of %v", got)
	}
}

func TestDurationsNoSpeedGivesShowNoSpeedChosen(t *testing.T) {
	_, c := speedCards(t, "animations:\n  duration-ms: 200\n  ui-duration-ms: 900\n")
	if c.current != "" {
		t.Errorf("hand-set durations read as the speed %q", c.current)
	}
	if err := speedSlot(c.cards[0].k).set("warp"); err == nil {
		t.Error("an unknown speed was accepted")
	}
}

func TestTheMotionRowsRestWhileAnimationsAreOff(t *testing.T) {
	k := testKit(t, "animations:\n  enabled: false\n")
	p := layoutPage(t, k, "motion")
	speed := p.rows[slices.IndexFunc(p.rows, func(r *fieldRow) bool { return r.action && r.path == "animations.duration-ms" })]
	transition, exact := rowOf(t, p, "animations.transition"), rowOf(t, p, "animations.duration-ms")
	if widget.IsEnabled(speed.widget()) || widget.IsEnabled(transition.widget()) || widget.IsEnabled(exact.widget()) {
		t.Fatalf("with animations off the speed is enabled %v, the transition %v, the duration %v", widget.IsEnabled(speed.widget()), widget.IsEnabled(transition.widget()), widget.IsEnabled(exact.widget()))
	}
	if !widget.IsEnabled(rowOf(t, p, "animations.reduced-motion").widget()) {
		t.Error("reduce motion rests with the animations it is about")
	}
	setRow(t, p, "animations.enabled", true)
	if !widget.IsEnabled(speed.widget()) || !widget.IsEnabled(transition.widget()) {
		t.Error("turning animations on left their rows disabled")
	}
}

// With Show title bars off, Windows' title bar rows stayed at full
// contrast, Launcher's Sorting Method did while Sort Results was off, and
// Recorder's Microphone Device and webcam rows while their switches were
// off, though none does anything then. Each follows the switch it depends
// on: disabled while it is off, enabled while it is on.
func TestRowsOfAnOffFeatureFollowItsSwitch(t *testing.T) {
	for _, tc := range []struct {
		page, master string
		dependent    func(path string) bool
	}{
		{"wm-windows", "titlebars.floating", func(path string) bool {
			return strings.HasPrefix(path, "titlebars.") && path != "titlebars.floating"
		}},
		{"launcher", "launcher.sort", func(path string) bool { return path == "launcher.sorting-method" }},
		{"recorder", "modules.recorder.microphone", func(path string) bool { return path == "modules.recorder.microphone-device" }},
		{"recorder", "modules.recorder.webcam-enabled", func(path string) bool {
			return path == "modules.recorder.webcam-device" || path == config.RecorderWebcamXPath
		}},
	} {
		p, ok := pageByID(layout(config.Defaults(), parts{shell: true, wm: true}), tc.page)
		if !ok {
			t.Fatalf("no %s page", tc.page)
		}
		governed := 0
		for _, s := range p.sections {
			for _, r := range s.flatRows() {
				path := r.path
				if !tc.dependent(path) {
					continue
				}
				governed++
				if r.enabledWhen.path != tc.master || r.enabledWhen.holds(placeHolding(false)) || !r.enabledWhen.holds(placeHolding(true)) {
					t.Errorf("%s: %s is enabled by %q, want by the switch %s", tc.page, path, r.enabledWhen.path, tc.master)
				}
			}
		}
		if governed == 0 {
			t.Errorf("%s shows no row depending on %s", tc.page, tc.master)
		}
	}
	win := laidOutPage(t, "launcher:\n  sort: false\n", "launcher", sweepW)
	for _, r := range win.page.rows {
		if r.path == "launcher.sorting-method" && widget.IsEnabled(r.widget()) {
			t.Error("Sorting Method is enabled with Sort Results off")
		}
	}
}
