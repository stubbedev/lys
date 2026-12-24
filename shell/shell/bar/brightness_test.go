package bar

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/backlight/backlighttest"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/brightness"
)

func TestBrightnessLabel(t *testing.T) {
	if got := brightnessLabel("{{ percent }}%", 42.6); got != "43%" {
		t.Errorf("= %q, want 43%%", got)
	}
	if got := brightnessLabel("{{ percent }}", 0); got != "0" {
		t.Errorf("= %q, want 0", got)
	}
}

func TestBrightnessModuleShowsAverageAndRestyles(t *testing.T) {
	cfg := config.Defaults()
	cv := config.TokenStatusWarning.Color()
	above := config.ThresholdEntry{Above: ptrF(80), LabelColor: &cv}
	cfg.Brightness.Thresholds = []config.ThresholdEntry{above}

	source := backlighttest.NewSource(
		brightness.Device{Brightness: 4000, Max: 10000},
		brightness.Device{Brightness: 6000, Max: 10000},
	)
	style := computeStyle(cfg, styling.Default())
	m := &brightnessModule{
		ctx:    headless(t, ModuleContext{Config: cfg, Font: testFont(t), Clock: testWall(t), Style: &style}),
		source: source,
	}
	m.btn = newBarButton(m.ctx, m.icon, "")
	if err := readAndApply(m.source.Devices, m.apply); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if got := m.btn.Label().Text(); got != "50%" {
		t.Errorf("label = %q, want 50%%", got)
	}
	if strings.Contains(m.btn.InlineStyle(), "--bar-btn-label-color: "+cv.ToCSS()) {
		t.Errorf("the threshold colored the button at 50%%: %q", m.btn.InlineStyle())
	}

	source.Replug(brightness.Device{Brightness: 9000, Max: 10000})
	if err := readAndApply(m.source.Devices, m.apply); err != nil {
		t.Fatal(err)
	}
	if got := m.btn.Label().Text(); got != "90%" {
		t.Errorf("label = %q, want 90%%", got)
	}
	if !strings.Contains(m.btn.InlineStyle(), "--bar-btn-label-color: "+cv.ToCSS()) {
		t.Errorf("at 90%% the button vars = %q, want the status-warning threshold", m.btn.InlineStyle())
	}
}

func TestBrightnessNoDevicesShowsDashes(t *testing.T) {
	cfg := config.Defaults()
	source := backlighttest.NewSource()
	style := computeStyle(cfg, styling.Default())
	m := &brightnessModule{
		ctx:    headless(t, ModuleContext{Config: cfg, Font: testFont(t), Clock: testWall(t), Style: &style}),
		source: source,
	}
	m.btn = newBarButton(m.ctx, m.icon, "")
	if err := readAndApply(m.source.Devices, m.apply); err != nil {
		t.Fatal(err)
	}
	if got := m.btn.Label().Text(); got != "--%" {
		t.Errorf("label = %q, want --%%", got)
	}
}

func TestNewBrightnessRequiresSource(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	ctx.Brightness = nil
	if _, err := createOnHeadlessLoop(config.ModuleBrightness, ctx); err == nil {
		t.Fatal("nil source: want an error, got a module")
	}
}

func TestLoadFileAppliesBrightness(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := "modules:\n  brightness:\n    format: \"L {{ percent }}\"\n    min-brightness: 5\n    enable-external: false\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if c.Brightness.Format != "L {{ percent }}" || c.Brightness.MinBrightness != 5 || c.Brightness.EnableExternal {
		t.Errorf("config = %+v", c.Brightness)
	}
}

func TestLoadFileRejectsBadBrightness(t *testing.T) {
	for _, content := range []string{
		"modules:\n  brightness:\n    min-brightness: -1\n",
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

// The module's icon is the level icon for the mean brightness; without
// a device it is the first one.
func TestBrightnessModuleIconFollowsTheLevel(t *testing.T) {
	cfg := config.Defaults()
	cfg.Brightness.LevelIcons = []string{"low", "high"}
	ctx := newTestContext(t, cfg)
	source := backlighttest.NewSource(brightness.Device{Brightness: 9000, Max: 10000})
	ctx.Brightness = source
	module, err := createOnHeadlessLoop(config.ModuleBrightness, ctx)
	if err != nil {
		t.Fatal(err)
	}
	m := module.(*brightnessModule)
	if m.icon == nil || m.icon.Name() != "high" {
		t.Fatalf("icon at 90%% = %v, want high", m.icon)
	}
	source.Replug()
	if err := readAndApply(m.source.Devices, m.apply); err != nil {
		t.Fatal(err)
	}
	if m.icon.Name() != "low" || m.btn.Label().Text() != "--%" {
		t.Errorf("no device: icon %q label %q", m.icon.Name(), m.btn.Label().Text())
	}
}

func TestBrightnessStepActionHoldsTheConfiguredFloor(t *testing.T) {
	cfg := config.Defaults()
	if cfg.Brightness.MinBrightness != 5 {
		t.Fatalf("default min-brightness = %d, want 5", cfg.Brightness.MinBrightness)
	}
	ctx := newTestContext(t, cfg)
	source := backlighttest.NewSource(
		brightness.Device{Name: "panel", Brightness: 80, Max: 1000},
		brightness.Device{Name: "monitor", Brightness: 50, Max: 100},
	)
	ctx.Brightness = source
	runClickAction(ctx, config.ParseClickAction("brightness:-10"))
	waitForSets := func(n int) []backlighttest.Write {
		t.Helper()
		waittest.Until(t, func() bool { return len(source.Writes()) >= n }, fmt.Sprintf("%d brightness writes", n))
		return source.Writes()
	}
	want := []backlighttest.Write{{Device: "panel", Percent: 5}, {Device: "monitor", Percent: 40}}
	if got := waitForSets(2); !slices.Equal(got, want) {
		t.Errorf("-10 wrote %v, want %v", got, want)
	}
	runClickAction(ctx, config.ParseClickAction("brightness:5"))
	if got := waitForSets(4)[2:]; !slices.Equal(got, []backlighttest.Write{{Device: "panel", Percent: 10}, {Device: "monitor", Percent: 45}}) {
		t.Errorf("+5 wrote %v, want a step from the level each took", got)
	}
}

// fakeAutoBrightness is a scripted automatic brightness, safe across
// the follow goroutine and the test.
type fakeAutoBrightness struct {
	mu      sync.Mutex
	control brightness.Control
	resumes int
	changes feed.Feed[struct{}]
}

func (f *fakeAutoBrightness) Control() brightness.Control {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.control
}

func (f *fakeAutoBrightness) Subscribe() (<-chan struct{}, func()) { return f.changes.Subscribe() }

func (f *fakeAutoBrightness) Resume(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resumes++
	return nil
}

func (f *fakeAutoBrightness) set(control brightness.Control) {
	f.mu.Lock()
	f.control = control
	f.mu.Unlock()
	f.changes.Publish(struct{}{})
}

func (f *fakeAutoBrightness) resumed() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.resumes
}

// The module shows who sets the backlight: the level icon and the
// plain level without automatic brightness, its icon while it follows
// the room's light, and the level icon again, described as paused,
// while a manual change holds it.
func TestBrightnessModuleShowsWhoSetsTheBacklight(t *testing.T) {
	cfg := config.Defaults()
	cfg.Brightness.LevelIcons = []string{"low", "high"}
	ctx := newTestContext(t, cfg)
	ctx.Brightness = backlighttest.NewSource(brightness.Device{Brightness: 9000, Max: 10000})
	auto := &fakeAutoBrightness{}
	ctx.AutoBrightness = auto
	module, err := createOnHeadlessLoop(config.ModuleBrightness, ctx)
	if err != nil {
		t.Fatal(err)
	}
	m := module.(*brightnessModule)
	following := shelllocale.T("bar-brightness-following", i18n.Str("level", "90%"))
	paused := shelllocale.T("bar-brightness-paused", i18n.Str("level", "90%"))
	shows := func(icon string, described, notDescribed []string) func() bool {
		return func() bool {
			tooltip := m.btn.TooltipText()
			if m.icon.Name() != icon || m.btn.Label().Text() != "90%" {
				return false
			}
			for _, d := range described {
				if !strings.Contains(tooltip, d) {
					return false
				}
			}
			for _, d := range notDescribed {
				if strings.Contains(tooltip, d) {
					return false
				}
			}
			return true
		}
	}
	manual := shows("high", []string{"90%"}, []string{following, paused})
	if !onHeadlessLoop(ctx.loop, manual) {
		t.Fatalf("manual: icon %q tooltip %q, want the level icon and the plain level", m.icon.Name(), m.btn.TooltipText())
	}
	auto.set(brightness.ControlFollowing)
	waitHeadless(t, ctx.loop, "the automatic icon and description", shows(brightnessAutoIcon, []string{following}, []string{paused}))
	auto.set(brightness.ControlPaused)
	waitHeadless(t, ctx.loop, "the level icon described as paused", shows("high", []string{paused}, []string{following}))
	auto.set(brightness.ControlManual)
	waitHeadless(t, ctx.loop, "the manual look again", manual)
}

// Without automatic brightness on the bus the module looks as it
// always did: the level icon, the level alone in its tooltip.
func TestBrightnessModuleWithoutAutomaticBrightness(t *testing.T) {
	cfg := config.Defaults()
	cfg.Brightness.LevelIcons = []string{"low", "high"}
	ctx := newTestContext(t, cfg)
	ctx.Brightness = backlighttest.NewSource(brightness.Device{Brightness: 2000, Max: 10000})
	module, err := createOnHeadlessLoop(config.ModuleBrightness, ctx)
	if err != nil {
		t.Fatal(err)
	}
	m := module.(*brightnessModule)
	if m.icon.Name() != "low" || m.control != brightness.ControlManual {
		t.Errorf("icon %q control %v, want the level icon under manual control", m.icon.Name(), m.control)
	}
	if got, want := m.btn.TooltipText(), barview.ModuleDescription(m.btn.Title(), "", "20%"); got != want {
		t.Errorf("tooltip %q, want %q", got, want)
	}
}

func TestBrightnessDescription(t *testing.T) {
	if got := brightnessDescription(brightness.ControlManual, "40%"); got != "" {
		t.Errorf("manual = %q, want the label to speak for itself", got)
	}
	if got, want := brightnessDescription(brightness.ControlFollowing, "40%"), shelllocale.T("bar-brightness-following", i18n.Str("level", "40%")); got != want {
		t.Errorf("following = %q, want %q", got, want)
	}
	if got, want := brightnessDescription(brightness.ControlPaused, "40%"), shelllocale.T("bar-brightness-paused", i18n.Str("level", "40%")); got != want {
		t.Errorf("paused = %q, want %q", got, want)
	}
}
