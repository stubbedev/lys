package wallpaper

import (
	"maps"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/shell/service/wallpaper"
)

func TestReloadAppliesTheGlobalFitModeOnlyWhenItChanged(t *testing.T) {
	svc := newSvc("DP-1", "DP-2")
	old := config.DefaultsWallpaper()
	setFit(svc, "DP-2", wallpapermode.FitCenter)

	// Another field changed: DP-2's own fit mode stays.
	next := old
	next.CyclingSameImage = true
	applyWallpaperChange(svc, old, next)
	if got := svc.Shown()["DP-2"].FitMode; got != wallpapermode.FitCenter {
		t.Errorf("an unrelated change reset DP-2's fit mode to %v", got)
	}

	next.FitMode = wallpapermode.FitStretch
	applyWallpaperChange(svc, old, next)
	for _, m := range []string{"DP-1", "DP-2"} {
		if got := svc.Shown()[m].FitMode; got != wallpapermode.FitStretch {
			t.Errorf("%s fit mode = %v, want the new global stretch", m, got)
		}
	}
}

func TestReloadSingleImageYieldsToACyclingDirectory(t *testing.T) {
	dir := files(t, "a.png", "b.png", "single.png")
	svc := newSvc("DP-1")
	old := config.DefaultsWallpaper()

	next := old
	next.Wallpaper = filepath.Join(dir, "single.png")
	applyWallpaperChange(svc, old, next)
	if got, _ := svc.Wallpaper("DP-1"); got != next.Wallpaper {
		t.Fatalf("single image = %q, want %q", got, next.Wallpaper)
	}

	// With a cycling directory set, a new single image is ignored.
	cycling := next
	cycling.CyclingDirectory = dir
	applyWallpaperChange(svc, next, cycling)
	if svc.CyclingConfig() == nil {
		t.Fatal("setting cycling-directory did not start cycling")
	}
	changed := cycling
	changed.Wallpaper = filepath.Join(dir, "a.png")
	before, _ := svc.Wallpaper("DP-1")
	applyWallpaperChange(svc, cycling, changed)
	if got, _ := svc.Wallpaper("DP-1"); got != before {
		t.Errorf("a single image replaced the cycle's %q with %q", before, got)
	}
}

func TestReloadClearingTheCycleRestoresTheConfiguredImages(t *testing.T) {
	dir := files(t, "a.png", "b.png", "single.png", "own.png")
	svc := newSvc("DP-1", "DP-2")
	cycling := config.DefaultsWallpaper()
	cycling.CyclingDirectory = dir
	cycling.Wallpaper = filepath.Join(dir, "single.png")
	cycling.Monitors = []config.MonitorWallpaperConfig{{Name: "DP-2", FitMode: wallpapermode.FitFill, Wallpaper: filepath.Join(dir, "own.png")}}
	applyWallpaperChange(svc, config.DefaultsWallpaper(), cycling)
	if svc.CyclingConfig() == nil {
		t.Fatal("cycling did not start")
	}

	cleared := cycling
	cleared.CyclingDirectory = ""
	applyWallpaperChange(svc, cycling, cleared)
	if svc.CyclingConfig() != nil {
		t.Fatal("clearing cycling-directory left cycling on")
	}
	started := newSvc("DP-1", "DP-2")
	Bootstrap(started, cleared)
	for output, want := range map[string]string{"DP-1": cycling.Wallpaper, "DP-2": cycling.Monitors[0].Wallpaper} {
		if got, _ := svc.Wallpaper(output); got != want {
			t.Errorf("%s = %q, want its configured %q", output, got, want)
		}
		if got, _ := started.Wallpaper(output); got != want {
			t.Errorf("%s = %q at start-up, want %q as after the reload", output, got, want)
		}
	}
}

// A change applies to the outputs whose own fit or image it changes: an
// entry stands over a new global one, an output whose entry went falls
// back to the global one, and one the change leaves alone keeps what was
// set on it since.
func TestReloadChangesOnlyTheOutputsItsChangeIsAbout(t *testing.T) {
	dir := files(t, "single.png", "other.png", "own.png", "set.png")
	at := func(name string) string { return filepath.Join(dir, name) }
	own := config.MonitorWallpaperConfig{Name: "DP-2", FitMode: wallpapermode.FitCenter, Wallpaper: at("own.png")}
	type shown = map[string]wallpaper.Output
	for name, c := range map[string]struct {
		change func(*config.WallpaperConfig)
		want   shown
	}{
		"a new global fit": {
			func(cfg *config.WallpaperConfig) { cfg.FitMode = wallpapermode.FitStretch },
			shown{"DP-1": {Wallpaper: at("set.png"), FitMode: wallpapermode.FitStretch}, "DP-2": {Wallpaper: at("own.png"), Own: at("own.png"), FitMode: wallpapermode.FitCenter}},
		},
		"a new single image": {
			func(cfg *config.WallpaperConfig) { cfg.Wallpaper = at("other.png") },
			shown{"DP-1": {Wallpaper: at("other.png"), FitMode: wallpapermode.FitFill}, "DP-2": {Wallpaper: at("own.png"), Own: at("own.png"), FitMode: wallpapermode.FitCenter}},
		},
		"an entry gone": {
			func(cfg *config.WallpaperConfig) { cfg.Monitors = nil },
			shown{"DP-1": {Wallpaper: at("set.png"), FitMode: wallpapermode.FitFill}, "DP-2": {Wallpaper: at("single.png"), FitMode: wallpapermode.FitFill}},
		},
		"no single image": {
			func(cfg *config.WallpaperConfig) { cfg.Wallpaper = "" },
			shown{"DP-1": {FitMode: wallpapermode.FitFill}, "DP-2": {Wallpaper: at("own.png"), Own: at("own.png"), FitMode: wallpapermode.FitCenter}},
		},
		"no image at all": {
			func(cfg *config.WallpaperConfig) { cfg.Wallpaper, cfg.Monitors = "", nil },
			shown{"DP-1": {FitMode: wallpapermode.FitFill}, "DP-2": {FitMode: wallpapermode.FitFill}},
		},
		"nothing of theirs": {
			func(cfg *config.WallpaperConfig) { cfg.OLEDDim = !cfg.OLEDDim },
			shown{"DP-1": {Wallpaper: at("set.png"), FitMode: wallpapermode.FitFill}, "DP-2": {Wallpaper: at("own.png"), Own: at("own.png"), FitMode: wallpapermode.FitCenter}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc := newSvc("DP-1", "DP-2")
			old := wcfg(own)
			old.Wallpaper = at("single.png")
			Bootstrap(svc, old)
			if err := svc.Set("DP-1", at("set.png")); err != nil {
				t.Fatal(err)
			}
			next := old
			c.change(&next)
			applyWallpaperChange(svc, old, next)
			if got := svc.Shown(); !maps.Equal(got, c.want) {
				t.Errorf("shown = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestAReloadedEntryStandsOverTheCycle(t *testing.T) {
	cycle := files(t, "1.png", "2.png", "3.png")
	own := filepath.Join(files(t, "own.png"), "own.png")
	first, second, third := filepath.Join(cycle, "1.png"), filepath.Join(cycle, "2.png"), filepath.Join(cycle, "3.png")
	svc := newSvc("DP-1", "DP-2")
	cfg := config.DefaultsWallpaper()
	reload := func(change func(*config.WallpaperConfig)) {
		next := cfg
		change(&next)
		applyWallpaperChange(svc, cfg, next)
		cfg = next
	}
	shows := func(when, one, two string) {
		t.Helper()
		if got := svc.Shown(); got["DP-1"].Wallpaper != one || got["DP-2"].Wallpaper != two {
			t.Errorf("%s: %q and %q, want %q and %q", when, got["DP-1"].Wallpaper, got["DP-2"].Wallpaper, one, two)
		}
	}
	step := func() {
		t.Helper()
		if err := svc.Next(); err != nil {
			t.Fatal(err)
		}
	}
	reload(func(c *config.WallpaperConfig) { c.CyclingDirectory = cycle })
	shows("a cycle", first, first)
	reload(func(c *config.WallpaperConfig) {
		c.Monitors = []config.MonitorWallpaperConfig{{Name: "DP-2", FitMode: c.FitMode, Wallpaper: own}}
	})
	shows("an entry", first, own)
	step()
	shows("a step", second, own)
	reload(func(c *config.WallpaperConfig) { c.Monitors = nil })
	shows("the entry gone", second, second)
	step()
	shows("a step after", third, third)
	reload(func(c *config.WallpaperConfig) { c.CyclingDirectory = "" })
	shows("nothing configured", "", "")
}

func TestReloadAppliesChangedMonitorEntries(t *testing.T) {
	dir := files(t, "own.png")
	svc := newSvc("DP-1", "DP-2")
	old := config.DefaultsWallpaper()
	next := old
	next.Monitors = []config.MonitorWallpaperConfig{
		{Name: "DP-1", FitMode: wallpapermode.FitCenter, Wallpaper: filepath.Join(dir, "own.png")},
		{Name: "", FitMode: wallpapermode.FitStretch, Wallpaper: filepath.Join(dir, "own.png")},
	}
	applyWallpaperChange(svc, old, next)
	if got, _ := svc.Wallpaper("DP-1"); got != filepath.Join(dir, "own.png") {
		t.Errorf("DP-1 = %q, want its entry's image", got)
	}
	if got := svc.Shown()["DP-1"].FitMode; got != wallpapermode.FitCenter {
		t.Errorf("DP-1 fit = %v, want center", got)
	}
	if got, _ := svc.Wallpaper("DP-2"); got != "" {
		t.Errorf("DP-2 = %q; a nameless entry must not apply anywhere", got)
	}
}

// SetConfig hands the service the new theming output and keeps the new
// [wallpaper] for monitors that appear later.
func TestSetConfigUpdatesThemingAndTheHotplugSnapshot(t *testing.T) {
	svc := newSvc("DP-1")
	s := &Shell{svc: svc, cfg: config.DefaultsWallpaper()}
	cfg := config.Defaults()
	cfg.Styling.ColorExtractor.ThemingMonitor = "DP-1"
	cfg.Wallpaper.FitMode = wallpapermode.FitFit
	cfg.Animations.Transition = config.AnimationSlideDown
	if transitionOf(s.anims).Kind == TransitionSlideDown {
		t.Fatal("the transition moved before the reload")
	}
	s.SetConfig(cfg)
	if got := transitionOf(s.anims).Kind; got != TransitionSlideDown {
		t.Errorf("transition after the reload = %v, want the new slide-down", got)
	}
	if got := svc.State().ThemingOutput; got != "DP-1" {
		t.Errorf("theming output = %q, want DP-1", got)
	}
	if got := configuredFit(s.cfg, "HDMI-1"); got != wallpapermode.FitFit {
		t.Errorf("hotplug fit mode = %v, want the reloaded tile", got)
	}
}
