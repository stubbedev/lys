package wallpaper

import (
	"log"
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
// snapshots: the global fit
// mode to every monitor; a new single image unless a cycling directory
// takes precedence; cycling started (or, with the directory cleared,
// stopped and the per-monitor and single images restored) when the
// directory or mode changed; the interval and shared-image flags; and
// every [[wallpaper.monitors]] entry when the list changed.
func applyWallpaperChange(svc *wallpaper.Service, old, next config.WallpaperConfig) {
	if next.FitMode != old.FitMode {
		setFit(svc, "", next.FitMode)
	}
	if next.Wallpaper != old.Wallpaper && next.Wallpaper != "" && next.CyclingDirectory == "" {
		if err := svc.Set("", next.Wallpaper); err != nil {
			log.Printf("wallpaper: cannot apply single-file wallpaper from config change: %v", err)
		}
	}
	if next.CyclingDirectory != old.CyclingDirectory || next.CyclingMode != old.CyclingMode {
		if next.CyclingDirectory == "" {
			svc.StopCycling()
			applyMonitorWallpapers(svc, connected(svc, next.Monitors))
			if next.Wallpaper != "" {
				if err := svc.Set("", next.Wallpaper); err != nil {
					log.Printf("wallpaper: cannot restore single-file wallpaper: %v", err)
				}
			}
		} else if err := svc.StartCycling(next.CyclingDirectory, cyclingInterval(next), next.CyclingMode); err != nil {
			log.Printf("wallpaper: could not apply cycling config change: %v", err)
		}
	}
	if next.CyclingIntervalMins != old.CyclingIntervalMins {
		svc.SetCyclingInterval(cyclingInterval(next))
	}
	if next.CyclingSameImage != old.CyclingSameImage {
		svc.SetSharedCycle(next.CyclingSameImage)
	}
	if !slices.Equal(next.Monitors, old.Monitors) {
		applyMonitorEntries(svc, next.Monitors)
	}
}

func cyclingInterval(cfg config.WallpaperConfig) time.Duration {
	return intconv.Duration(cfg.CyclingIntervalMins, time.Minute)
}

func setFit(svc *wallpaper.Service, output string, fit wallpapermode.FitMode) {
	if err := svc.SetFit(output, fit); err != nil {
		log.Printf("wallpaper: cannot scale the wallpaper: %v", err)
	}
}

// connected are the entries of the outputs that are there; the others wait
// for theirs to be plugged in (AddOutput).
func connected(svc *wallpaper.Service, monitors []config.MonitorWallpaperConfig) []config.MonitorWallpaperConfig {
	shown := svc.Shown()
	return slices.DeleteFunc(slices.Clone(monitors), func(m config.MonitorWallpaperConfig) bool {
		_, ok := shown[m.Name]
		return !ok
	})
}

// applyMonitorEntries applies the fit mode of each entry whose output is
// there, then its image when it names one.
func applyMonitorEntries(svc *wallpaper.Service, monitors []config.MonitorWallpaperConfig) {
	entries := connected(svc, monitors)
	for _, m := range entries {
		setFit(svc, m.Name, m.FitMode)
	}
	applyMonitorWallpapers(svc, entries)
}

func applyMonitorWallpapers(svc *wallpaper.Service, entries []config.MonitorWallpaperConfig) {
	for _, m := range entries {
		if m.Wallpaper == "" {
			continue
		}
		if err := svc.Set(m.Name, m.Wallpaper); err != nil {
			log.Printf("wallpaper: cannot apply the wallpaper of %s: %v", m.Name, err)
		}
	}
}
