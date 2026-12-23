package wallpaper

import (
	"log"
	"maps"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/wallpaper/extract"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/shell/service/wallpaper"
)

// SetConfig applies a reloaded config: the extraction settings and the
// [wallpaper] changes, wallpaper.oled-dim included. Monitors that appear later take their state from
// the new snapshot, and the next swap plays the new [animations]
// transition. Call it on the loop goroutine.
func (s *Shell) SetConfig(cfg *config.Config) {
	old := s.cfg
	s.cfg, s.anims = cfg.Wallpaper, cfg.Animations
	applyStyling(s.svc, cfg.Styling.ColorExtractor)
	applyWallpaperChange(s.svc, old, cfg.Wallpaper)
	s.dim.option = cfg.Wallpaper.OLEDDim
	s.applyDim()
}

// applyStyling hands the service the extraction tool and theming
// output; the service re-extracts only when either changed.
func applyStyling(svc *wallpaper.Service, cfg config.ColorExtractorConfig) {
	svc.SetExtractor(extract.FromConfig(cfg))
	svc.SetThemingOutput(cfg.ThemingMonitor)
}

// applyWallpaperChange applies what changed between two [wallpaper]
// snapshots: cycling started or stopped when its directory or order did,
// its interval and shared image, and the fit and image of every output
// whose own changed. A changed cycle shows every output its image again,
// as at start-up.
func applyWallpaperChange(svc *wallpaper.Service, old, next config.WallpaperConfig) {
	cycleChanged := next.CyclingDirectory != old.CyclingDirectory || next.CyclingMode != old.CyclingMode
	if cycleChanged {
		if next.CyclingDirectory == "" {
			svc.StopCycling()
		} else {
			startCycling(svc, next)
		}
	}
	if next.CyclingIntervalMins != old.CyclingIntervalMins {
		svc.SetCyclingInterval(cyclingInterval(next))
	}
	if next.CyclingSameImage != old.CyclingSameImage {
		svc.SetSharedCycle(next.CyclingSameImage)
	}
	cycling := svc.CyclingConfig() != nil
	for _, output := range outputs(svc) {
		if fit := configuredFit(next, output); fit != configuredFit(old, output) {
			setFit(svc, output, fit)
		}
		if shown := configuredImages(next, output, cycling); cycleChanged || shown != configuredImages(old, output, cycling) {
			shown.show(svc, output)
		}
	}
}

func startCycling(svc *wallpaper.Service, cfg config.WallpaperConfig) {
	if err := svc.StartCycling(cfg.CyclingDirectory, cyclingInterval(cfg), cfg.CyclingMode); err != nil {
		log.Printf("wallpaper: cannot cycle through %s: %v", cfg.CyclingDirectory, err)
	}
}

func outputs(svc *wallpaper.Service) []string { return slices.Sorted(maps.Keys(svc.Shown())) }

func cyclingInterval(cfg config.WallpaperConfig) time.Duration {
	return intconv.Duration(cfg.CyclingIntervalMins, time.Minute)
}

func setFit(svc *wallpaper.Service, output string, fit wallpapermode.FitMode) {
	if err := svc.SetFit(output, fit); err != nil {
		log.Printf("wallpaper: cannot scale the wallpaper: %v", err)
	}
}

// configuredFit is an output's fit mode: its own entry's, else the global
// one.
func configuredFit(cfg config.WallpaperConfig, output string) wallpapermode.FitMode {
	if m, ok := cfg.Monitor(output); ok {
		return m.FitMode
	}
	return cfg.FitMode
}

// images are what the config has an output show: the image of its own
// entry, and the single one for when it has none that can be shown. Either
// is "" when the config names none.
type images struct{ own, single string }

// configuredImages are output's images; a running cycle takes the place of
// the single one.
func configuredImages(cfg config.WallpaperConfig, output string, cycling bool) images {
	m, _ := cfg.Monitor(output)
	if cycling {
		return images{own: m.Wallpaper}
	}
	return images{own: m.Wallpaper, single: cfg.Wallpaper}
}

// show sets the first image that can be shown on output, which keeps what
// it shows when there is none.
func (i images) show(svc *wallpaper.Service, output string) {
	for _, path := range [...]string{i.own, i.single} {
		if path == "" {
			continue
		}
		err := svc.Set(output, path)
		if err == nil {
			return
		}
		log.Printf("wallpaper: cannot show the configured wallpaper of %s: %v", output, err)
	}
}
