package settings

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/settings/internal/locale"
)

func pickerOf(t *testing.T, k *kit, spec rowSpec) *presetPicker[int64] {
	t.Helper()
	p, ok := partAt[*presetPicker[int64]](fieldControl(k, k.store, spec).widget())
	if !ok {
		t.Fatalf("%s is not preset chips", spec.path)
	}
	return p
}

func lockGraceRow() rowSpec {
	return field("login.lock.grace-period-ms", durationChips(inMilliseconds, zeroAs(immediately), after(5*time.Second), after(time.Minute)))
}

func reminderRow() rowSpec {
	return field("portal.screen-cast.reminder-days", durationChips(inDays, after(7*day), after(30*day), after(90*day), zeroAs(never)))
}

func cyclingRow() rowSpec {
	return field("wallpaper.cycling-interval-minutes", durationChips(inMinutes, after(5*time.Minute), after(15*time.Minute), after(time.Hour)))
}

func chipLabels[T presetValue](p *presetPicker[T]) []string {
	labels := make([]string, len(p.presets))
	for i, pr := range p.presets {
		labels[i] = pr.label()
	}
	return labels
}

func TestADurationChipWritesItsMilliseconds(t *testing.T) {
	k := testKit(t, "")
	p := pickerOf(t, k, lockGraceRow())
	if p.active() != 0 || p.typed.Visible() {
		t.Fatalf("the default 0 shows chip %d, custom shown %v", p.active(), p.typed.Visible())
	}
	pressChip(p.root.ChoiceChips, 2)
	if v := k.store.value("login.lock.grace-period-ms"); v != int64(60000) {
		t.Errorf("choosing 1 minute stored %v", v)
	}
	pressChip(p.root.ChoiceChips, 0)
	if v := k.store.value("login.lock.grace-period-ms"); v != int64(0) {
		t.Errorf("choosing Immediately stored %v", v)
	}
}

func TestADurationOffTheChipsShowsAsCustomSeconds(t *testing.T) {
	k := testKit(t, "login:\n  lock:\n    grace-period-ms: 1500\n")
	p := pickerOf(t, k, lockGraceRow())
	if p.active() != 3 || !p.typed.Visible() {
		t.Fatalf("1500 ms shows chip %d, custom shown %v", p.active(), p.typed.Visible())
	}
	if got := p.custom.root.Value(); got != 1.5 {
		t.Errorf("1500 ms reads %v seconds", got)
	}
	p.custom.root.OnValueChanged(2.5)
	if v := k.store.value("login.lock.grace-period-ms"); v != int64(2500) {
		t.Errorf("typing 2.5 seconds stored %v", v)
	}
}

func TestPickingCustomKeepsTheValueUntilOneIsTyped(t *testing.T) {
	k := testKit(t, "login:\n  lock:\n    grace-period-ms: 5000\n")
	p := pickerOf(t, k, lockGraceRow())
	if p.typed.Visible() {
		t.Fatal("a preset value shows the custom field")
	}
	pressChip(p.root.ChoiceChips, 3)
	if !p.typed.Visible() {
		t.Error("choosing Custom hides the field to type in")
	}
	if v := k.store.value("login.lock.grace-period-ms"); v != int64(5000) {
		t.Errorf("choosing Custom changed the value to %v", v)
	}
	p.refresh()
	if p.active() != 3 || !p.typed.Visible() {
		t.Errorf("a refresh while choosing Custom shows chip %d, custom shown %v", p.active(), p.typed.Visible())
	}
	pressChip(p.root.ChoiceChips, 1)
	p.refresh()
	if p.active() != 1 || p.typed.Visible() {
		t.Errorf("picking a preset after Custom shows chip %d, custom shown %v", p.active(), p.typed.Visible())
	}
}

func TestDayChipsReadAsWordsAndStoreDays(t *testing.T) {
	k := testKit(t, "")
	p := pickerOf(t, k, reminderRow())
	tr := locale.T()
	want := []string{
		tr.Get("settings-duration-days", i18n.Int("n", 7)), tr.Get("settings-duration-days", i18n.Int("n", 30)),
		tr.Get("settings-duration-days", i18n.Int("n", 90)), tr.Get("settings-duration-never"),
	}
	got := chipLabels(p)
	if len(got) != len(want) || p.root.Len() != len(want)+1 {
		t.Fatalf("chips %q and %d buttons, want %q and Custom", got, p.root.Len(), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("chip %d reads %q, want %q", i, got[i], want[i])
		}
	}
	if p.active() != 1 || p.typed.Visible() {
		t.Fatalf("the default 30 days shows chip %d, custom shown %v", p.active(), p.typed.Visible())
	}
	pressChip(p.root.ChoiceChips, 3)
	if v := k.store.value("portal.screen-cast.reminder-days"); v != int64(0) {
		t.Errorf("Never stored %v", v)
	}
	pressChip(p.root.ChoiceChips, 0)
	if v := k.store.value("portal.screen-cast.reminder-days"); v != int64(7) {
		t.Errorf("7 days stored %v", v)
	}
}

func TestADayCountOffTheChipsShowsAsCustomDays(t *testing.T) {
	k := testKit(t, "portal:\n  screen-cast:\n    reminder-days: 12\n")
	p := pickerOf(t, k, reminderRow())
	if p.active() != 4 || !p.typed.Visible() || p.custom.root.Value() != 12 {
		t.Fatalf("12 days shows chip %d, number shown %v at %v", p.active(), p.typed.Visible(), p.custom.root.Value())
	}
	pressChip(p.root.ChoiceChips, 2)
	if p.typed.Visible() || k.store.value("portal.screen-cast.reminder-days") != int64(90) {
		t.Fatalf("90 days: number shown %v, stored %v", p.typed.Visible(), k.store.value("portal.screen-cast.reminder-days"))
	}
	p.custom.root.OnValueChanged(45)
	p.refresh()
	if p.active() != 4 || k.store.value("portal.screen-cast.reminder-days") != int64(45) {
		t.Fatalf("typing 45 shows chip %d, stored %v", p.active(), k.store.value("portal.screen-cast.reminder-days"))
	}
}

func TestMinuteChipsStoreMinutesAndCustomTakesAnyOther(t *testing.T) {
	k := testKit(t, "wallpaper:\n  cycling-interval-minutes: 15\n")
	p := pickerOf(t, k, cyclingRow())
	if p.active() != 1 || p.typed.Visible() {
		t.Fatalf("15 minutes shows chip %d, custom shown %v", p.active(), p.typed.Visible())
	}
	pressChip(p.root.ChoiceChips, 2)
	if got := k.store.value("wallpaper.cycling-interval-minutes"); got != int64(60) {
		t.Errorf("choosing an hour stored %v", got)
	}
	pressChip(p.root.ChoiceChips, 3)
	p.custom.root.OnValueChanged(42)
	if got := k.store.value("wallpaper.cycling-interval-minutes"); got != int64(42) {
		t.Errorf("typing 42 stored %v", got)
	}
	k = testKit(t, "wallpaper:\n  cycling-interval-minutes: 7\n")
	p = pickerOf(t, k, cyclingRow())
	if p.active() != 3 || !p.typed.Visible() || p.custom.root.Value() != 7 {
		t.Fatalf("7 minutes shows chip %d, number shown %v at %v", p.active(), p.typed.Visible(), p.custom.root.Value())
	}
}

func TestADurationChipReadsAsWords(t *testing.T) {
	tr := locale.T()
	for _, tc := range []struct {
		choice durationChoice
		want   string
	}{
		{zeroAs(never), tr.Get("settings-duration-never")},
		{zeroAs(immediately), tr.Get("settings-duration-immediately")},
		{after(time.Second), "1 second"},
		{after(1500 * time.Millisecond), "\u20681.5\u2069 seconds"},
		{after(5 * time.Minute), "\u20685\u2069 minutes"},
		{after(time.Hour), tr.Get("settings-duration-hours", i18n.Int("n", 1))},
		{after(90 * time.Minute), tr.Get("settings-duration-minutes", i18n.Int("n", 90))},
		{after(day), tr.Get("settings-duration-days", i18n.Int("n", 1))},
		{after(36 * time.Hour), tr.Get("settings-duration-hours", i18n.Int("n", 36))},
		{after(2 * time.Second), tr.Get("settings-duration-seconds", i18n.Int("n", 2))},
		{zeroAs(off), tr.Get("settings-duration-off")},
	} {
		if got := tc.choice.label(); got != tc.want {
			t.Errorf("%v reads %q, want %q", tc.choice, got, tc.want)
		}
	}
}

func TestAChipOffItsFieldsUnitIsRefused(t *testing.T) {
	for name, build := range map[string]func(){
		"a second in minutes": func() { durationChips(inMinutes, after(time.Second)) },
		"an hour in days":     func() { durationChips(inDays, after(time.Hour)) },
		"a zero duration":     func() { after(0) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("%s was accepted", name)
				}
			}()
			build()
		})
	}
}

func TestTheTimesThatWereTypedArePickedFromChips(t *testing.T) {
	for _, c := range []struct{ page, path string }{
		{passwordsID, repromptPath},
		{"privacy", "portal.screen-cast.reminder-days"},
		{"notifications", "modules.notifications.popup-duration-ms"},
		{"osd", "osd.duration-ms"},
		{"lock", "login.lock.grace-period-ms"},
		{"lock", "login.lock.blank-timeout-ms"},
		{"cpu", "modules.cpu.poll-interval-ms"},
		{"netstat", "modules.netstat.poll-interval-ms"},
		{"ram", "modules.ram.poll-interval-ms"},
		{"storage", "modules.storage.poll-interval-ms"},
		{"weather", "modules.weather.refresh-interval-seconds"},
		{"screenshot", "modules.screenshot.thumbnail-ms"},
		{"recorder", "modules.recorder.start-delay-ms"},
		{"recorder", "modules.recorder.replay.seconds"},
	} {
		k := testKit(t, "")
		pickerOf(t, k, pageRow(t, c.page, c.path))
	}
}

func pollRow() rowSpec {
	return field("modules.netstat.poll-interval-ms", durationChips(inMilliseconds, after(time.Second), after(2*time.Second), after(5*time.Second), after(10*time.Second)))
}

func TestAPollIntervalReadsInSecondsAndOffersNoOff(t *testing.T) {
	k := testKit(t, "")
	p := pickerOf(t, k, pollRow())
	tr := locale.T()
	want := []string{
		tr.Get("settings-duration-seconds", i18n.Int("n", 1)), tr.Get("settings-duration-seconds", i18n.Int("n", 2)),
		tr.Get("settings-duration-seconds", i18n.Int("n", 5)), tr.Get("settings-duration-seconds", i18n.Int("n", 10)),
	}
	if got := chipLabels(p); !slices.Equal(got, want) || p.root.Len() != len(want)+1 {
		t.Fatalf("chips %q and %d buttons, want %q and Custom", got, p.root.Len(), want)
	}
	if p.active() != 1 {
		t.Fatalf("the default 2 s shows chip %d", p.active())
	}
	pressChip(p.root.ChoiceChips, 2)
	if v := k.store.value("modules.netstat.poll-interval-ms"); v != int64(5000) {
		t.Errorf("5 seconds stored %v", v)
	}
}

func TestACustomPollIntervalStopsAtAQuarterSecond(t *testing.T) {
	k := testKit(t, "modules:\n  netstat:\n    poll-interval-ms: 750\n")
	p := pickerOf(t, k, pollRow())
	if !p.typed.Visible() || p.custom.root.Value() != 0.75 {
		t.Fatalf("750 ms: number shown %v at %v", p.typed.Visible(), p.custom.root.Value())
	}
	if lo, _ := p.custom.root.Range(); lo != shortestPeriod.Seconds() {
		t.Fatalf("the custom number starts at %v, want %v", lo, shortestPeriod.Seconds())
	}
	p.custom.root.SetValue(0)
	p.custom.root.OnValueChanged(p.custom.root.Value())
	if v := k.store.value("modules.netstat.poll-interval-ms"); v != shortestPeriod.Milliseconds() {
		t.Errorf("typing 0 stored %v, want the shortest interval", v)
	}
}

func TestAnOffChipStoresZeroAndLetsCustomReachIt(t *testing.T) {
	k := testKit(t, "")
	p := pickerOf(t, k, field("modules.screenshot.thumbnail-ms", durationChips(inMilliseconds, after(3*time.Second), after(5*time.Second), after(10*time.Second), zeroAs(off))))
	if got := chipLabels(p); got[3] != locale.T().Get("settings-duration-off") {
		t.Fatalf("chips %q, want Off after the presets", got)
	}
	pressChip(p.root.ChoiceChips, 3)
	if v := k.store.value("modules.screenshot.thumbnail-ms"); v != int64(0) {
		t.Errorf("Off stored %v", v)
	}
	if lo, _ := p.custom.root.Range(); lo != 0 {
		t.Errorf("with an Off chip the custom number starts at %v, want 0", lo)
	}
}

func TestSecondChipsStoreSecondsAndCustomTakesSeconds(t *testing.T) {
	k := testKit(t, "")
	p := pickerOf(t, k, field("modules.weather.refresh-interval-seconds", durationChips(inSeconds, after(15*time.Minute), after(time.Hour))))
	if got := chipLabels(p); got[1] != locale.T().Get("settings-duration-hours", i18n.Int("n", 1)) {
		t.Errorf("3600 s reads %q", got[1])
	}
	pressChip(p.root.ChoiceChips, 1)
	if v := k.store.value("modules.weather.refresh-interval-seconds"); v != int64(3600) {
		t.Errorf("an hour stored %v", v)
	}
	pressChip(p.root.ChoiceChips, 2)
	p.custom.root.OnValueChanged(90)
	if v := k.store.value("modules.weather.refresh-interval-seconds"); v != int64(90) {
		t.Errorf("typing 90 seconds stored %v", v)
	}
	if lo, _ := p.custom.root.Range(); lo != 1 {
		t.Errorf("without a zero chip the custom seconds start at %v, want 1", lo)
	}
}

func TestTheCustomNumberNamesItsUnit(t *testing.T) {
	for _, c := range []struct {
		spec rowSpec
		unit unit
	}{
		{lockGraceRow(), unitSeconds},
		{cyclingRow(), unitMinutes},
		{reminderRow(), unitDays},
		{field("launcher.history.max-size", countChips(inEntries, 25)), unitEntries},
	} {
		k := testKit(t, "")
		p := pickerOf(t, k, c.spec)
		if labels := treetest.Labels(p.typed); !slices.Contains(labels, c.unit.addon()) {
			t.Errorf("%s's custom number reads %q, want %q beside it", c.spec.path, labels, c.unit.addon())
		}
	}
}

func TestACountChipWritesItsNumberAndCustomTakesAnyOther(t *testing.T) {
	k := testKit(t, "")
	p := pickerOf(t, k, field("launcher.history.max-size", countChips(inEntries, 25, 50, 100, 500)))
	if got := chipLabels(p); len(got) != 4 || got[0] != "25" || got[3] != "500" {
		t.Errorf("count chips read %q", got)
	}
	if p.active() != 0 || p.typed.Visible() {
		t.Fatalf("the default 25 shows chip %d, custom shown %v", p.active(), p.typed.Visible())
	}
	pressChip(p.root.ChoiceChips, 2)
	if v := k.store.value("launcher.history.max-size"); v != int64(100) {
		t.Errorf("choosing 100 stored %v", v)
	}
	pressChip(p.root.ChoiceChips, 4)
	p.custom.root.OnValueChanged(30)
	if v := k.store.value("launcher.history.max-size"); v != int64(30) {
		t.Errorf("typing 30 stored %v", v)
	}
	if p.active() != 4 || !p.typed.Visible() {
		t.Errorf("30 entries shows chip %d, custom shown %v", p.active(), p.typed.Visible())
	}
}

func TestTheFramerateIsPickedFromChipsInFramesPerSecond(t *testing.T) {
	k := testKit(t, "")
	p := pickerOf(t, k, pageRow(t, "recorder", "modules.recorder.framerate"))
	tr := locale.T()
	want := []string{tr.Get("settings-framerate", i18n.Int("n", 30)), tr.Get("settings-framerate", i18n.Int("n", 60)), tr.Get("settings-framerate", i18n.Int("n", 120))}
	if got := chipLabels(p); !slices.Equal(got, want) {
		t.Fatalf("chips %q, want %q", got, want)
	}
	if p.active() != 1 {
		t.Errorf("the default 60 fps shows chip %d", p.active())
	}
	pressChip(p.root.ChoiceChips, 2)
	if v := k.store.value("modules.recorder.framerate"); v != int64(120) {
		t.Errorf("120 fps stored %v", v)
	}
	k = testKit(t, "modules:\n  recorder:\n    framerate: 24\n")
	p = pickerOf(t, k, pageRow(t, "recorder", "modules.recorder.framerate"))
	if !p.typed.Visible() || p.custom.root.Value() != 24 || !slices.Contains(treetest.Labels(p.typed), tr.Get("settings-framerate-unit")) {
		t.Errorf("24 fps: number shown %v at %v, beside %q", p.typed.Visible(), p.custom.root.Value(), treetest.Labels(p.typed))
	}
	if lo, _ := p.custom.root.Range(); lo != 1 {
		t.Errorf("the custom framerate starts at %v, want 1", lo)
	}
}

func TestModuleDurationsAreChipsInTheirFieldsUnit(t *testing.T) {
	tr := locale.T()
	for _, tc := range []struct {
		page, path string
		first      string
		pick       int
		stored     int64
	}{
		{"bitwarden", "modules.bitwarden.clipboard-clear-seconds", tr.Get("settings-duration-seconds", i18n.Int("n", 10)), 2, 60},
		{"idle-inhibit", "modules.idle-inhibit.startup-minutes", tr.Get("settings-duration-minutes", i18n.Int("n", 15)), 3, 120},
		{displaysID, "modules.nightlight.transition-minutes", tr.Get("settings-duration-instant"), 0, 0},
		{"cpu", "modules.cpu.poll-interval-ms", tr.Get("settings-duration-seconds", i18n.Int("n", 1)), 0, 1000},
		{"ram", "modules.ram.poll-interval-ms", tr.Get("settings-duration-seconds", i18n.Int("n", 1)), 3, 10000},
	} {
		k := testKit(t, "")
		p := pickerOf(t, k, pageRow(t, tc.page, tc.path))
		if got := chipLabels(p)[0]; got != tc.first {
			t.Errorf("%s: the first chip reads %q, want %q", tc.path, got, tc.first)
		}
		pressChip(p.root.ChoiceChips, tc.pick)
		if v := k.store.value(tc.path); v != tc.stored {
			t.Errorf("%s: chip %d stored %v, want %d", tc.path, tc.pick, v, tc.stored)
		}
	}
}

func TestZeroReadsAsWhatItMeansOrIsNoChoice(t *testing.T) {
	tr := locale.T()
	k := testKit(t, "")
	labels := chipLabels(pickerOf(t, k, pageRow(t, "idle-inhibit", "modules.idle-inhibit.startup-minutes")))
	if got := labels[len(labels)-1]; got != tr.Get("settings-duration-until-off") {
		t.Errorf("an indefinite keep-awake reads %q", got)
	}
	poll := pickerOf(t, k, pageRow(t, "cpu", "modules.cpu.poll-interval-ms"))
	if slices.ContainsFunc(poll.presets, func(pr preset[int64]) bool { return pr.value == 0 }) {
		t.Errorf("the poll interval offers 0 among %q", chipLabels(poll))
	}
	if lo, _ := poll.custom.root.Range(); lo <= 0 {
		t.Errorf("a custom poll interval reaches %v", lo)
	}
}

func TestEveryMonitorsDefaultPollIntervalIsAPreset(t *testing.T) {
	for _, m := range []string{"cpu", "ram", "storage", "netstat"} {
		k := testKit(t, "")
		p := pickerOf(t, k, pageRow(t, m, "modules."+m+".poll-interval-ms"))
		if p.typed.Visible() {
			t.Errorf("%s's default poll interval %v shows as custom", m, k.store.value("modules."+m+".poll-interval-ms"))
		}
	}
}

func scalePicker(t *testing.T, yaml string) (*kit, *presetPicker[float64]) {
	t.Helper()
	k := testKit(t, yaml)
	p, ok := partAt[*presetPicker[float64]](fieldControl(k, k.store, pageRow(t, "fonts", "styling.scale")).widget())
	if !ok {
		t.Fatal("the scale is not step chips")
	}
	return k, p
}

func TestTheScaleSnapsToStepsInPercent(t *testing.T) {
	k, p := scalePicker(t, "")
	got := make([]string, len(p.presets))
	for i, pr := range p.presets {
		got[i] = pr.label()
	}
	want := []string{scalePercent(0.75), scalePercent(1), scalePercent(1.25), scalePercent(1.5), scalePercent(1.75), scalePercent(2)}
	if !slices.Equal(got, want) || want[1] != unitPercent.format(0)(100) {
		t.Fatalf("steps %q, want %q", got, want)
	}
	if p.active() != 1 || p.typed.Visible() {
		t.Fatalf("the default 1.0 shows chip %d, custom shown %v", p.active(), p.typed.Visible())
	}
	pressChip(p.root.ChoiceChips, 3)
	if v := k.store.value("styling.scale"); v != 1.5 {
		t.Fatalf("150 %% stored %v", v)
	}
}

func TestAScaleBetweenTheStepsIsCustomWithinTheShellsRange(t *testing.T) {
	k, p := scalePicker(t, "styling:\n  scale: 1.1\n")
	if p.active() != len(p.presets) || !p.typed.Visible() {
		t.Fatalf("1.1 shows chip %d, custom shown %v", p.active(), p.typed.Visible())
	}
	if v := p.custom.root.Value(); v < 1.09 || v > 1.11 {
		t.Fatalf("the custom spin shows %v", v)
	}
	if lo, hi := p.custom.root.Range(); lo != 0.25 || hi != 3 {
		t.Errorf("a custom scale reaches %v to %v, want the shell's 0.25 to 3", lo, hi)
	}
	p.custom.root.OnValueChanged(2.5)
	if v := k.store.value("styling.scale"); v != 2.5 {
		t.Fatalf("a custom 2.5 stored %v", v)
	}
}

// Custom… chosen over a preset value lets go once the value changes to
// another preset from elsewhere: another display selected, a reset.
func TestCustomLetsGoWhenTheValueChangesUnderIt(t *testing.T) {
	k := testKit(t, "login:\n  lock:\n    grace-period-ms: 5000\n")
	p := pickerOf(t, k, lockGraceRow())
	pressChip(p.root.ChoiceChips, 3)
	if err := k.store.set("login.lock.grace-period-ms", int64(60000)); err != nil {
		t.Fatal(err)
	}
	p.refresh()
	if p.active() != 2 || p.typed.Visible() {
		t.Errorf("a minute stored under Custom… shows chip %d, the input shown %v", p.active(), p.typed.Visible())
	}
}

// The number a Custom… choice shows ("640 px") was its own width, wider
// than the page's other number fields, which share one. Its field takes
// the page's spins' width, without widening them.
func TestACustomChoicesNumberTakesItsPagesSpinWidth(t *testing.T) {
	win := laidOutPage(t, "share-picker:\n  resize-size: 640\n", "privacy", sweepW)
	for _, d := range win.page.advanced {
		d.setOpen(true)
	}
	layOut(win, sweepW)
	var custom *number
	for _, p := range partsIn[*presetPicker[int64]](win.page) {
		if shown(p.typed) {
			custom = p.custom
		}
	}
	if custom == nil {
		t.Fatal("the privacy page shows no Custom… number")
	}
	others := 0
	for _, n := range partsIn[*unitNumber](win.page) {
		if !shown(n.widget()) {
			continue
		}
		others++
		if got, want := custom.root.Bounds().W, n.spinButton().Bounds().W; got != want {
			t.Errorf("the Custom… number is %dpx wide, the page's spins %dpx", got, want)
		}
	}
	if others == 0 {
		t.Fatal("the privacy page shows no other number field")
	}
}
