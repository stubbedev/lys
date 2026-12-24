package bar

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
	"github.com/stubbedev/lys/power/profile"
	"github.com/stubbedev/lys/shell/internal/apptest"
)

// fakePPSource is the scripted power-profiles source, safe across a
// follow goroutine and the test. SetActive records the profile and, as
// the daemon does, makes it active.
type fakePPSource struct {
	mu    sync.Mutex
	snap  powerprofiles.Snapshot
	set   []string
	err   error
	ticks chan struct{}
	// setErr fails SetActive, leaving the profile as it was; setGate,
	// when set, keeps SetActive waiting until it closes.
	setErr  error
	setGate chan struct{}
	reads   readHold
}

func (f *fakePPSource) Read(context.Context) (powerprofiles.Snapshot, error) {
	f.reads.wait()
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snap, f.err
}

func (f *fakePPSource) SetActive(_ context.Context, name string) error {
	if f.setGate != nil {
		<-f.setGate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.set = append(f.set, name)
	if f.setErr != nil {
		return f.setErr
	}
	f.snap.Active = name
	return nil
}

func TestTheShownProfileIsTheActiveOneOrBalanced(t *testing.T) {
	for _, p := range profile.All() {
		if got := profileOf(string(p)); got != p {
			t.Errorf("active %q shows %q", p, got)
		}
	}
	for _, name := range []string{"", "mystery", "Performance"} {
		if got := profileOf(name); got != profile.Balanced {
			t.Errorf("unknown profile %q shows %q, want balanced", name, got)
		}
	}
}

// sets are the SetActive arguments so far.
func (f *fakePPSource) sets() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.set)
}

// Subscribe hands out ticks, or a closed channel when none is scripted.
func (f *fakePPSource) Subscribe(context.Context) (<-chan struct{}, func() error, error) {
	if f.ticks != nil {
		return f.ticks, func() error { return nil }, nil
	}
	ticks := make(chan struct{})
	close(ticks)
	return ticks, func() error { return nil }, nil
}

func TestPowerProfilesLabel(t *testing.T) {
	if got := powerProfilesLabel("{{ profile }}", "balanced"); got != "balanced" {
		t.Errorf("= %q", got)
	}
	if got := powerProfilesLabel("[{{ profile }}]", "performance"); got != "[performance]" {
		t.Errorf("= %q", got)
	}
}

func TestLoadFileAppliesPowerProfiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	good := "modules:\n  power-profiles:\n    format: \"P: {{ profile }}\"\n    label-show: true\n    icon-performance: ld-zap-symbolic\n"
	if err := osWrite(path, good); err != nil {
		t.Fatal(err)
	}
	c, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if c.PowerProfiles.Format != "P: {{ profile }}" || !c.PowerProfiles.LabelShow {
		t.Errorf("config = %+v", c.PowerProfiles)
	}
	if got := c.PowerProfiles.Icons()[profile.Performance].Name; got != symbolic.Zap {
		t.Errorf("performance icon = %q", got)
	}
	// The schema's default left-click is :cycle.
	if c.PowerProfiles.Clicks().LeftClick.String() != ":cycle" {
		t.Errorf("left-click = %q", c.PowerProfiles.Clicks().LeftClick.String())
	}

	if err := osWrite(path, "modules:\n  power-profiles:\n    format: \"\"\n"); err != nil {
		t.Fatal(err)
	}
	// The schema puts no constraint on the format string.
	if _, err := config.LoadFile(path); err != nil {
		t.Errorf("empty format: accepted by the schema, got %v", err)
	}
}

func TestPowerProfilesModuleCycles(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	src := &fakePPSource{snap: powerprofiles.Snapshot{
		Available: true,
		Active:    powerprofiles.ProfileBalanced,
		Profiles:  []string{powerprofiles.ProfileBalanced, powerprofiles.ProfilePerformance},
	}}
	ctx.PowerProfiles = src

	module, err := createOnHeadlessLoop(config.ModulePowerProfiles, ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	pp, ok := module.(*powerProfilesModule)
	if !ok {
		t.Fatalf("Create = %T", module)
	}
	// The :cycle shell action is the module's own.
	pp.RunAction(config.ParseClickAction(":cycle"))
	waitHeadless(t, ctx.loop, "the cycle reached the daemon", func() bool { return len(src.sets()) == 1 })
	if src.sets()[0] != powerprofiles.ProfilePerformance {
		t.Errorf("set = %v, want [performance]", src.sets())
	}
	// A dropdown action falls through to the shared executor (a no-op
	// log, not a profile write).
	pp.RunAction(config.ParseClickAction("dropdown:power"))
	if len(src.sets()) != 1 {
		t.Errorf("dropdown action reached the daemon: %v", src.sets())
	}
}

func TestNewPowerProfilesRequiresSource(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	ctx.PowerProfiles = nil
	if _, err := createOnHeadlessLoop(config.ModulePowerProfiles, ctx); err == nil {
		t.Fatal("no daemon: want an error, got a module")
	}
}

// The active profile's color-* rides the button's threshold colors (icon
// and label), and an unknown profile reads as balanced, icon and color.
func TestPowerProfilesColorsAndUnknown(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	src := &fakePPSource{snap: powerprofiles.Snapshot{Available: true, Active: powerprofiles.ProfilePerformance}}
	ctx.PowerProfiles = src
	module, err := createOnHeadlessLoop(config.ModulePowerProfiles, ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	pp := module.(*powerProfilesModule)
	check := func(state string, color config.ColorValue, icon string) {
		t.Helper()
		th := pp.btn.Thresholds()
		if th.IconColor == nil || th.LabelColor == nil || *th.IconColor != color || *th.LabelColor != color {
			t.Errorf("%s: thresholds %+v, want icon and label %v", state, th, color)
		}
		if pp.icon.Name() != icon || pp.btn.Label().Color() != 0 {
			t.Errorf("%s: icon %q ink %#08x, want %q in the stylesheet's ink", state, pp.icon.Name(), pp.btn.Label().Color(), icon)
		}
	}
	check("performance", cfg.PowerProfiles.ColorPerformance, cfg.PowerProfiles.Icons()[profile.Performance].Name)
	src.snap = powerprofiles.Snapshot{Available: true, Active: "mystery"}
	if err := readAndApply(pp.src.Read, pp.apply); err != nil {
		t.Fatal(err)
	}
	check("unknown", cfg.PowerProfiles.ColorBalanced, cfg.PowerProfiles.Icons()[profile.Balanced].Name)
}

func TestPowerProfilesCycleLeavesTheLoop(t *testing.T) {
	h := newHeldRead(t)
	src := &fakePPSource{snap: powerprofiles.Snapshot{Available: true, Active: powerprofiles.ProfileBalanced, Profiles: []string{powerprofiles.ProfileBalanced, powerprofiles.ProfilePerformance}}}
	ctx := newTestContext(t, config.Defaults())
	m := &powerProfilesModule{ctx: ctx, src: heldPower{src, h}, snap: src.snap}
	h.held.Store(true)
	returned := make(chan struct{})
	go func() {
		m.cycle()
		close(returned)
	}()
	apptest.Answer(t, "the click returned", returned)
	apptest.Answer(t, "the write reached the daemon", h.started)
	h.free()
	waitHeadless(t, ctx.loop, "the write finished", func() bool { return len(src.sets()) == 1 })
}

func cycleModule(t *testing.T, src *fakePPSource) (*powerProfilesModule, chan string) {
	t.Helper()
	ctx := newTestContext(t, config.Defaults())
	toasts := make(chan string, 2)
	ctx.Toast = func(label, _ string) { toasts <- label }
	src.snap = powerprofiles.Snapshot{
		Available: true, Active: powerprofiles.ProfileBalanced,
		Profiles: []string{powerprofiles.ProfileBalanced, powerprofiles.ProfilePerformance},
	}
	return &powerProfilesModule{ctx: ctx, src: src, snap: src.snap}, toasts
}

func TestAFailedCycleToastsWhy(t *testing.T) {
	src := &fakePPSource{setErr: errors.New("net.hadess.PowerProfiles: denied")}
	m, toasts := cycleModule(t, src)
	m.cycle()
	awaitWork(t, "the cycle's write", m.ctx.gen.waitWork)
	var got string
	select {
	case got = <-toasts:
	default:
	}
	if want := shelllocale.T("power-profiles-switch-failed"); got != want {
		t.Errorf("toast = %q, want %q", got, want)
	}
}

func TestACycleThatGoesThroughToastsNothing(t *testing.T) {
	src := &fakePPSource{}
	m, toasts := cycleModule(t, src)
	m.cycle()
	waitHeadless(t, m.ctx.loop, "the write", func() bool { return len(src.sets()) == 1 })
	awaitWork(t, "the cycle's write", m.ctx.gen.waitWork)
	select {
	case got := <-toasts:
		t.Errorf("a good cycle toasted %q", got)
	default:
	}
}
