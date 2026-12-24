package bar

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/powersupply"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/upower"
	"github.com/stubbedev/lys/lib/upower/upowertest"
	"github.com/stubbedev/lys/shell/service/batterysource"
)

func TestBatteryLabel(t *testing.T) {
	if got := batteryLabel("{{ percent }}%", 75.0, true); got != "75%" {
		t.Errorf("= %q, want 75%%", got)
	}
	if got := batteryLabel("{{ percent }}", 100.0, true); got != "100" {
		t.Errorf("= %q, want 100", got)
	}
	if got := batteryLabel("Bat: {{ percent }}", 0.4, true); got != "Bat: 0" {
		t.Errorf("= %q, want rounding down to 0", got)
	}
	if got := batteryLabel("{{ percent }}%", 50.0, false); got != shelllocale.T("bar-battery-unavailable") {
		t.Errorf("absent battery = %q, want N/A", got)
	}
	if got := batteryLabel("{{percent}}%", 75.0, true); got != "75%" {
		t.Errorf("no-space braces = %q, want 75%%", got)
	}
	if got := batteryLabel("{{ percent }} / {{percent}}", 42.6, true); got != "43 / 43" {
		t.Errorf("repeated var = %q, want 43 twice", got)
	}
}

func TestThresholdMatching(t *testing.T) {
	// Thresholds match value >= above, value <= below, inclusive.
	above := config.ThresholdEntry{Above: ptrF(70)}
	if !above.Matches(80) || !above.Matches(70) {
		t.Error("above=70: 80 and 70 should match (inclusive)")
	}
	if above.Matches(69.9) {
		t.Error("above=70: 69.9 should not match")
	}
	both := config.ThresholdEntry{Above: ptrF(10), Below: ptrF(20)}
	if !both.Matches(15) || !both.Matches(10) || !both.Matches(20) {
		t.Error("10..20: 10, 15, and 20 should match")
	}
	if both.Matches(5) || both.Matches(25) {
		t.Error("10..20: 5 and 25 should not match")
	}
	if (config.ThresholdEntry{}).Matches(50) {
		t.Error("a threshold without bounds never matches")
	}
}

func TestEvaluateThresholdsLastMatchWinsPerColor(t *testing.T) {
	warn := config.TokenStatusWarning.Color()
	errc := config.TokenStatusError.Color()
	entries := []config.ThresholdEntry{
		{Above: ptrF(50), IconColor: &warn, LabelColor: &warn},
		{Above: ptrF(90), IconColor: &errc},
	}
	got := config.EvaluateThresholds(95, entries)
	if got.IconColor == nil || *got.IconColor != errc {
		t.Errorf("icon = %v, want the later error override", got.IconColor)
	}
	if got.LabelColor == nil || *got.LabelColor != warn {
		t.Errorf("label = %v, want the warning (the later entry sets no label color)", got.LabelColor)
	}
	if none := config.EvaluateThresholds(10, entries); none.IconColor != nil || none.LabelColor != nil {
		t.Errorf("below every bound = %+v, want no overrides", none)
	}
}

func ptrF(v float64) *float64 {
	p := new(float64)
	*p = v
	return p
}

// fakeBattery is a scriptable powersupply.Source, safe across a follow
// goroutine and the test.
type fakeBattery struct {
	mu          sync.Mutex
	dev         powersupply.Device
	ticks       chan struct{}
	read        chan struct{}
	peripherals []powersupply.Peripheral
	pticks      chan struct{}
	reads       readHold
}

type readHold struct {
	mu   sync.Mutex
	gate chan struct{}
}

func (h *readHold) hold() (release func()) {
	gate := make(chan struct{})
	h.mu.Lock()
	h.gate = gate
	h.mu.Unlock()
	return sync.OnceFunc(func() { close(gate) })
}

func (h *readHold) wait() {
	h.mu.Lock()
	gate := h.gate
	h.mu.Unlock()
	if gate != nil {
		<-gate
	}
}

func newFakeBattery(dev powersupply.Device) *fakeBattery {
	return &fakeBattery{dev: dev, ticks: make(chan struct{}, 4), read: make(chan struct{}, 1), pticks: make(chan struct{}, 4)}
}

func (f *fakeBattery) Read(context.Context) (powersupply.Device, error) {
	select {
	case f.read <- struct{}{}:
	default:
	}
	f.reads.wait()
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dev, nil
}

// update edits the scripted device.
func (f *fakeBattery) update(edit func(*powersupply.Device)) {
	f.mu.Lock()
	edit(&f.dev)
	f.mu.Unlock()
}

func (f *fakeBattery) Subscribe(ctx context.Context) (<-chan struct{}, func() error, error) {
	return f.ticks, func() error { return nil }, nil
}

func (f *fakeBattery) Push() { f.ticks <- struct{}{} }

func (f *fakeBattery) Peripherals(context.Context) ([]powersupply.Peripheral, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.peripherals), nil
}

func (f *fakeBattery) SubscribePeripherals(context.Context) (<-chan struct{}, func() error, error) {
	return f.pticks, func() error { return nil }, nil
}

// setPeripherals replaces the scripted peripherals and ticks their
// subscription.
func (f *fakeBattery) setPeripherals(list ...powersupply.Peripheral) {
	f.mu.Lock()
	f.peripherals = list
	f.mu.Unlock()
	f.pticks <- struct{}{}
}

func TestBatteryModuleRendersAndRestyles(t *testing.T) {
	cfg := config.Defaults()
	cv := config.TokenStatusError.Color()
	// label-color recolors the label; icon-color the icon.
	cfg.Thresholds.Battery = []config.ThresholdEntry{{Below: ptrF(20), LabelColor: &cv, IconColor: &cv}}
	cfg.Bar.Layout = []config.BarLayout{{Monitor: "*"}}

	source := newFakeBattery(powersupply.Device{Percentage: 75, State: powersupply.StateDischarging, IsPresent: true})
	style := computeStyle(cfg, styling.Default())
	ctx := headless(t, ModuleContext{Config: cfg, Font: testFont(t), Clock: testWall(t), Style: &style, Battery: source})
	// App is required by the module; Invoke is what the subscription
	// pumps through. Build with a nil App is refused, so run the module
	// lifecycle by hand here: construct, read, restyle.
	if _, err := createOnHeadlessLoop(config.ModuleBattery, ctx); err == nil {
		t.Fatal("nil App: want an error (no loop to subscribe on)")
	}

	// The refresh path itself is App-independent; drive it directly.
	m := &battery{ctx: ctx, source: source}
	m.icon = barview.Icon(cfg.Battery.Icon())
	m.btn = newBarButton(m.ctx, m.icon, "")
	if err := readAndApply(m.source.Read, m.apply); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if got := m.btn.Label().Text(); got != "75%" {
		t.Errorf("label = %q, want 75%%", got)
	}
	if strings.Contains(m.btn.InlineStyle(), "--bar-btn-icon-color: "+cv.ToCSS()) {
		t.Errorf("the threshold colored the button at 75%%: %q", m.btn.InlineStyle())
	}

	// Drop below the threshold: same template, error color.
	source.update(func(d *powersupply.Device) { d.Percentage = 12 })
	if err := readAndApply(m.source.Read, m.apply); err != nil {
		t.Fatal(err)
	}
	if got := m.btn.Label().Text(); got != "12%" {
		t.Errorf("label = %q, want 12%%", got)
	}
	if !strings.Contains(m.btn.InlineStyle(), "--bar-btn-icon-color: "+cv.ToCSS()) {
		t.Errorf("at 12%% the button vars = %q, want the status-error threshold", m.btn.InlineStyle())
	}
	// Back above: the defaults return.
	source.update(func(d *powersupply.Device) { d.Percentage = 60 })
	if err := readAndApply(m.source.Read, m.apply); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m.btn.InlineStyle(), cv.ToCSS()) {
		t.Errorf("above the bound: button vars = %q, want the threshold gone", m.btn.InlineStyle())
	}
}

// batteryIconNames drives a battery module on cfg through discharging
// at 75%, charging, held at the charge limit at 80% and absent, and
// returns the name its one icon widget shows at each.
func batteryIconNames(t *testing.T, cfg *config.Config) []string {
	t.Helper()
	source := newFakeBattery(powersupply.Device{Percentage: 75, State: powersupply.StateDischarging, IsPresent: true})
	style := computeStyle(cfg, styling.Default())
	ctx := headless(t, ModuleContext{Config: cfg, Font: testFont(t), Clock: testWall(t), Style: &style, Battery: source})
	m := &battery{ctx: ctx, source: source}
	m.icon = barview.Icon(cfg.Battery.Icon())
	m.btn = newBarButton(m.ctx, m.icon, "")
	if m.icon == nil {
		t.Fatal("the battery icon defaults on")
	}
	icon := m.icon
	var names []string
	for _, step := range []func(d *powersupply.Device){
		func(*powersupply.Device) {},
		func(d *powersupply.Device) { d.State = powersupply.StateCharging },
		func(d *powersupply.Device) { d.State, d.Percentage = powersupply.StatePendingCharge, 80 },
		func(d *powersupply.Device) { d.State, d.Percentage, d.IsPresent = powersupply.StateUnknown, 0, false },
	} {
		source.update(step)
		if err := readAndApply(m.source.Read, m.apply); err != nil {
			t.Fatal(err)
		}
		if m.icon != icon {
			t.Fatal("the battery rebuilt its icon")
		}
		names = append(names, icon.Name())
	}
	return names
}

// Plain icons swap by state: the level list, charging over it, the level
// list again at the charge limit, the alert icon absent. The default
// animated icon stays the one name while its state follows.
func TestBatteryStateIcon(t *testing.T) {
	plain := plainIcons()
	want := []string{"battery-full", plain.Battery.ChargingIcon, "battery-full", plain.Battery.AlertIcon}
	if got := batteryIconNames(t, plain); !slices.Equal(got, want) {
		t.Errorf("plain icons show %q, want %q", got, want)
	}
	if got := batteryIconNames(t, config.Defaults()); slices.ContainsFunc(got, func(n string) bool { return n != config.BatteryAnimatedIcon }) {
		t.Errorf("the default icon shows %q, want %s throughout", got, config.BatteryAnimatedIcon)
	}
}

func TestBatteryAbsentBatteryShowsNA(t *testing.T) {
	cfg := config.Defaults()
	source := newFakeBattery(powersupply.Device{})
	style := computeStyle(cfg, styling.Default())
	m := &battery{ctx: headless(t, ModuleContext{Config: cfg, Font: testFont(t), Clock: testWall(t), Style: &style, Battery: source}), source: source}
	m.btn = newBarButton(m.ctx, m.icon, "")
	if err := readAndApply(m.source.Read, m.apply); err != nil {
		t.Fatal(err)
	}
	if got := m.btn.Label().Text(); got != shelllocale.T("bar-battery-unavailable") {
		t.Errorf("label = %q, want N/A", got)
	}
}

func TestLoadFileAppliesBattery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := `
modules:
  battery:
    format: "Bat {{ percent }}"
    label: never
thresholds:
  battery:
    - below: 15
      icon-color: status-error
    - above: 90
      icon-color: status-success
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if c.Battery.Format != "Bat {{ percent }}" || c.Battery.Label != config.LabelNever {
		t.Errorf("format/label = %q/%q", c.Battery.Format, c.Battery.Label)
	}
	if len(c.Thresholds.Battery) != 2 {
		t.Fatalf("thresholds = %+v, want 2", c.Thresholds.Battery)
	}
	if c.Thresholds.Battery[0].Below == nil || *c.Thresholds.Battery[0].Below != 15 {
		t.Errorf("threshold[0] = %+v", c.Thresholds.Battery[0])
	}
	if c.Thresholds.Battery[1].IconColor == nil || c.Thresholds.Battery[1].IconColor.Token != config.TokenStatusSuccess || c.Thresholds.Battery[1].LabelColor != nil {
		t.Errorf("threshold[1] = %+v", c.Thresholds.Battery[1])
	}
}

func TestLoadFileRejectsBadBattery(t *testing.T) {
	for _, content := range []string{
		"thresholds:\n  battery:\n    - below: 10\n      icon-color: nope\n",
		"thresholds:\n  battery:\n    - below: low\n",
		"thresholds:\n  battery:\n    - below: 10\n      label-color: nope\n",
	} {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.LoadFile(path); err == nil {
			t.Errorf("%q: want a load error, got nil", content)
		}
	}
}

func testFont(t *testing.T) render.Font { return treetest.Font(t) }

// TestABatteryChangeOnTheBusRepaintsTheModule drives the module from a
// fake UPower on a private bus: the change arrives as a PropertiesChanged,
// the module reads the new sample and repaints, with nothing polling.
func TestABatteryChangeOnTheBusRepaintsTheModule(t *testing.T) {
	cfg := config.Defaults()
	bus := dbustest.Start(t)
	fake := upowertest.Serve(t, bus.Conn(t))
	fake.Add(t, upowertest.BatteryPath, upowertest.Battery(80, upower.StateCharging))
	fake.Add(t, upowertest.LinePowerPath, upowertest.LinePower(true))

	source := batterysource.New(bus.Conn(t))
	style := computeStyle(cfg, styling.Default())
	ctx := headless(t, ModuleContext{Config: cfg, Font: testFont(t), Clock: testWall(t), Style: &style, Battery: source})
	m := &battery{ctx: ctx, source: source}
	m.icon = barview.Icon(cfg.Battery.Icon())
	m.btn = newBarButton(ctx, m.icon, "")
	followReads(ctx, "battery", &m.firstRead, readFollow[powersupply.Device]{subscribe: m.source.Subscribe, read: m.source.Read, apply: m.apply})
	waitForText(t, m.ctx.loop, m.btn.Label(), "80%")

	fake.Set(t, upowertest.BatteryPath, map[string]any{"Percentage": 79.0, "State": uint32(upower.StateDischarging)})
	fake.SetOnBattery(t, true)
	waitForText(t, m.ctx.loop, m.btn.Label(), "79%")
	if got := onHeadlessLoop(m.ctx.loop, func() string { return m.btn.InlineStyle() }); len(got) == 0 {
		t.Error("the repainted button carries no style")
	}
}

// TestABusWithoutUPowerShowsAnUnavailableBattery reads the module's
// source with no UPower to answer: the battery is unknown, not a level of
// its own.
func TestABusWithoutUPowerShowsAnUnavailableBattery(t *testing.T) {
	cfg := config.Defaults()
	source := batterysource.New(dbustest.Start(t).Conn(t))
	style := computeStyle(cfg, styling.Default())
	ctx := headless(t, ModuleContext{Config: cfg, Font: testFont(t), Clock: testWall(t), Style: &style, Battery: source})
	m := &battery{ctx: ctx, source: source}
	m.icon = barview.Icon(cfg.Battery.Icon())
	m.btn = newBarButton(ctx, m.icon, "")
	if err := readAndApply(m.source.Read, m.apply); err != nil {
		t.Fatalf("reading without UPower: %v", err)
	}
	if got := m.btn.Label().Text(); got != shelllocale.T("bar-battery-unavailable") {
		t.Errorf("label = %q, want %s", got, shelllocale.T("bar-battery-unavailable"))
	}
}

func TestBatteryDropdownStateAndTime(t *testing.T) {
	for state, id := range map[powersupply.DeviceState]string{
		powersupply.StateCharging:      "dropdown-battery-charging",
		powersupply.StatePendingCharge: "dropdown-battery-not-charging",
		powersupply.StateFullyCharged:  "dropdown-battery-plugged-in",
		powersupply.StateDischarging:   "dropdown-battery-on-battery",
		powersupply.StateUnknown:       "dropdown-battery-on-battery",
	} {
		if got := batteryStateLabel(powersupply.Device{State: state}); got != shelllocale.T(id) {
			t.Errorf("state %d = %q, want %s", state, got, id)
		}
	}
	hm := shelllocale.T("dropdown-battery-duration-hm", i18n.Str("hours", "3"), i18n.Str("minutes", "04"))
	discharging := powersupply.Device{State: powersupply.StateDischarging, TimeToEmpty: 3*time.Hour + 4*time.Minute, TimeToFull: time.Hour}
	if got := batteryTimeDisplay(discharging); got != shelllocale.T("dropdown-battery-time-remaining", i18n.Str("duration", hm)) {
		t.Errorf("discharging = %q", got)
	}
	m := shelllocale.T("dropdown-battery-duration-m", i18n.Str("minutes", "18"))
	charging := powersupply.Device{State: powersupply.StateCharging, TimeToEmpty: 5 * time.Hour, TimeToFull: 18 * time.Minute}
	if got := batteryTimeDisplay(charging); got != shelllocale.T("dropdown-battery-time-until-full", i18n.Str("duration", m)) {
		t.Errorf("charging = %q", got)
	}
	// Unknown times (0) show nothing, whichever side the state reads.
	if got := batteryTimeDisplay(powersupply.Device{State: powersupply.StateCharging, TimeToEmpty: time.Hour}); got != "" {
		t.Errorf("charging without time-to-full = %q, want empty", got)
	}
}
