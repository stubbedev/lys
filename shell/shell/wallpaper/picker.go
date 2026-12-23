package wallpaper

import (
	"context"
	"errors"
	"fmt"
	"image"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/wallpaper"
)

// Picker is what the launcher's wallpaper picker sets wallpapers
// through: the running service for previews and the live view, and the
// config for what is kept.
type Picker struct {
	svc         *wallpaper.Service
	config      func() *config.Config
	writeConfig func(changes []config.Change, done func(error))
	pictures    func() (string, error)
	thumbs      *thumbnail.Thumbnailer
	mime        *mime.Database
}

// NewPicker serves the picker from the shell's service; writeConfig queues
// config changes to make and save, and hands done their outcome on the UI
// loop: the error that refused or lost them, or nil once they are saved.
func (s *Shell) NewPicker(cfg func() *config.Config, writeConfig func(changes []config.Change, done func(error)), db *mime.Database) *Picker {
	return &Picker{
		svc: s.svc, config: cfg, writeConfig: writeConfig, pictures: func() (string, error) { return wallpaper.PicturesDir(xdg.OS) },
		thumbs: thumbnail.New(thumbnail.Defaults(xdg.OS, db)), mime: db,
	}
}

// Images lists the pictures of the picker's directories. A pictures
// folder user-dirs.dirs cannot say is left out, and the error names it.
func (p *Picker) Images() ([]string, error) {
	pictures, err := p.pictures()
	images, listErr := wallpaper.PickerImages(p.config().Wallpaper.PickerDirs(pictures))
	return images, errors.Join(err, listErr)
}

// Shown is the image monitor shows, "" for none.
func (p *Picker) Shown(monitor string) string {
	path, _ := p.svc.Wallpaper(monitor)
	return path
}

// Preview shows path on monitor ("" every monitor) without setting it.
func (p *Picker) Preview(path, monitor string) error { return p.svc.Preview(monitor, path) }

// EndPreview shows the set images again.
func (p *Picker) EndPreview() { p.svc.EndPreview() }

// Commit sets path on monitor, or every monitor when monitor is empty,
// and saves it: the monitor's own entry, or the global image with every
// entry's image cleared, in one config change whose outcome saved hears.
// A wallpaper that cannot be set is the error returned, and nothing is
// saved.
func (p *Picker) Commit(path, monitor string, saved func(error)) error {
	if err := p.svc.Set(monitor, path); err != nil {
		return fmt.Errorf("setting the wallpaper: %w", err)
	}
	p.writeConfig([]config.Change{commitChange(path, monitor)}, saved)
	return nil
}

// LoadThumbnail is path's large thumbnail, from the thumbnail cache or
// made and saved there.
func (p *Picker) LoadThumbnail(path string) (image.Image, error) {
	return p.thumbs.Image(context.Background(), path, p.mime.TypeByName(path), thumbnail.LargePx)
}

// commitChange keeps path on monitor, or on every monitor when monitor is
// empty.
func commitChange(path, monitor string) config.Change {
	if monitor == "" {
		return config.Change{Path: "wallpaper", To: func(cur *config.Config) (any, bool) {
			monitors := slices.Clone(cur.Wallpaper.Monitors)
			for i := range monitors {
				monitors[i].Wallpaper = ""
			}
			return map[string]any{"wallpaper": path, "monitors": config.Encode(monitors)}, true
		}}
	}
	return config.Change{Path: "wallpaper.monitors", To: func(cur *config.Config) (any, bool) {
		monitors := slices.Clone(cur.Wallpaper.Monitors)
		at := slices.IndexFunc(monitors, func(m config.MonitorWallpaperConfig) bool { return m.Name == monitor })
		if at < 0 {
			at = len(monitors)
			monitors = append(monitors, config.MonitorWallpaperConfig{Name: monitor, FitMode: cur.Wallpaper.FitMode})
		}
		monitors[at].Wallpaper = path
		return config.Encode(monitors), true
	}}
}
