package config

import (
	"log"
	"math"
	"path/filepath"
	"reflect"
	"slices"

	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
)

// WallpaperConfig is the `wallpaper` section: what each monitor shows
// and how. Resolution order: a cycling directory, else the single
// Wallpaper image; Monitors entries apply on top.
//
// Wallpaper rendering, cycling, and per-monitor overrides.
type WallpaperConfig struct {
	// A single image file to use as the wallpaper on all monitors. Leave empty
	// to use cycling and/or per-monitor overrides instead; a monitor none of
	// them gives an image shows the built-in wallpaper.
	Wallpaper string `cfg:"wallpaper"`
	// How the wallpaper is scaled to the screen. Per-monitor entries in
	// `wallpaper.monitors` override this.
	FitMode wallpapermode.FitMode `cfg:"fit-mode"`
	// Directory of images to cycle through. Set it to enable cycling; leave
	// empty to disable. Takes precedence over the single `wallpaper` image.
	CyclingDirectory string `cfg:"cycling-directory,type=Directory"`
	// Wallpaper cycling order.
	CyclingMode wallpapermode.CyclingMode `cfg:"cycling-mode"`
	// Time between wallpaper changes in minutes.
	CyclingIntervalMins CyclingInterval `cfg:"cycling-interval-mins"`
	// Show the same cycling wallpaper on all monitors. Only affects shuffle
	// mode since sequential already displays the same image.
	CyclingSameImage bool `cfg:"cycling-same-image"`
	// Directories the wallpaper picker (`lysctl launcher -show wallpaper`)
	// lists images from. Empty lists the cycling directory and the
	// `Wallpapers` folder of `XDG_PICTURES_DIR`.
	PickerDirectories []string `cfg:"picker-directories"`
	// Darken the wallpaper on OLED screens while the machine runs on its
	// battery, where dark pixels draw less power. A screen counts as OLED
	// when lys-wm reads so from its EDID; elsewhere the wallpaper is left
	// as it is.
	OLEDDim bool `cfg:"oled-dim"`
	// Per-monitor wallpaper and fit mode settings. Each entry targets a
	// monitor by connector name.
	//
	// ## Example
	//
	// ```yaml
	// wallpaper:
	//   monitors:
	//     - name: DP-1
	//       wallpaper: /home/me/pictures/wall-primary.png
	//       fit-mode: fill
	//     - name: HDMI-1
	//       wallpaper: /home/me/pictures/wall-secondary.png
	//       fit-mode: fit
	// ```
	Monitors []MonitorWallpaperConfig `cfg:"monitors"`
	// What lies on the wallpaper, under the windows.
	Widgets WallpaperWidgetsConfig `cfg:"widgets"`
}

// WallpaperWidgetsConfig is the `wallpaper.widgets` section.
//
// Your day on the wallpaper, under the windows: a click checks a todo off,
// joins a call, or opens Calendar or the note.
type WallpaperWidgetsConfig struct {
	// The widgets that show, the first one on top. Empty shows none.
	Show []WallpaperWidget `cfg:"show"`
	// The note that the `note` widget shows, as Notes names its file. Choose it
	// in the launcher (Show on Wallpaper) or in Settings; the widget shows
	// nothing until then.
	Note string `cfg:"note"`
	// Where on the screen they lie.
	Position ScreenPosition `cfg:"position"`
	// Outputs that show them, by connector name (e.g. `"DP-1"`), or `"*"` for
	// every output.
	Monitors []string `cfg:"monitors"`
}

// The paths of WallpaperWidgetsConfig.Show and Note.
const (
	WallpaperWidgetsPath    = "wallpaper.widgets.show"
	WallpaperWidgetNotePath = "wallpaper.widgets.note"
)

// Shown are the widgets that have something to show: a note only once one was
// chosen.
func (c WallpaperWidgetsConfig) Shown() []WallpaperWidget {
	if c.Note != "" {
		return c.Show
	}
	return slices.DeleteFunc(slices.Clone(c.Show), func(w WallpaperWidget) bool { return w == WallpaperNote })
}

// NoteShown is the note on the wallpaper, "" for none.
func (c WallpaperWidgetsConfig) NoteShown() string {
	if slices.Contains(c.Show, WallpaperNote) {
		return c.Note
	}
	return ""
}

// ShowsOn reports whether widgets show on the output named connector.
func (c WallpaperWidgetsConfig) ShowsOn(connector string) bool {
	return len(c.Shown()) > 0 && namesMonitor(c.Monitors, connector)
}

// WallpaperWidget is a widget of the wallpaper.
//
// A widget on the wallpaper.
type WallpaperWidget string

// The values of WallpaperWidget.
const (
	// The events of today that are not over.
	WallpaperAgenda WallpaperWidget = "agenda"
	// The todos for today and those that are late.
	WallpaperTodos WallpaperWidget = "todos"
	// The note chosen for the wallpaper.
	WallpaperNote WallpaperWidget = "note"
)

func (WallpaperWidget) variants() []string {
	return names(WallpaperAgenda, WallpaperTodos, WallpaperNote)
}

// DefaultsWallpaper returns the schema defaults.
func DefaultsWallpaper() WallpaperConfig {
	return WallpaperConfig{
		FitMode:             wallpapermode.FitFill,
		CyclingMode:         wallpapermode.CyclingSequential,
		CyclingIntervalMins: CyclingIntervalDefault,
		PickerDirectories:   []string{},
		Monitors:            []MonitorWallpaperConfig{},
		Widgets:             WallpaperWidgetsConfig{Show: []WallpaperWidget{}, Position: ScreenTopRight, Monitors: []string{"*"}},
	}
}

// PickerDirs is where the wallpaper picker looks: picker-directories,
// else the cycling directory and pictures' Wallpapers folder (pictures
// is XDG_PICTURES_DIR, "" when there is none).
func (w WallpaperConfig) PickerDirs(pictures string) []string {
	if len(w.PickerDirectories) > 0 {
		return w.PickerDirectories
	}
	var dirs []string
	if w.CyclingDirectory != "" {
		dirs = append(dirs, w.CyclingDirectory)
	}
	if pictures != "" {
		dirs = append(dirs, filepath.Join(pictures, "Wallpapers"))
	}
	return dirs
}

// Monitor finds the entry for a connector.
func (w WallpaperConfig) Monitor(name string) (MonitorWallpaperConfig, bool) {
	i := slices.IndexFunc(w.Monitors, func(m MonitorWallpaperConfig) bool { return m.Name == name })
	if i < 0 {
		return MonitorWallpaperConfig{}, false
	}
	return w.Monitors[i], true
}

// MonitorWallpaperConfig is one `wallpaper.monitors` entry, keyed by
// connector name.
//
// Per-monitor wallpaper configuration.
type MonitorWallpaperConfig struct {
	// Monitor name (e.g., "HDMI-1", "DP-1").
	Name string `cfg:"name,required"`
	// Image scaling mode for this monitor.
	FitMode wallpapermode.FitMode `cfg:"fit-mode,default"`
	// Wallpaper image path for this monitor.
	Wallpaper string `cfg:"wallpaper,default"`
}

func (MonitorWallpaperConfig) noStructDefault() {}

// CyclingInterval is the cycling period in minutes, at least 1.
//
// Cycling interval in minutes, minimum 1.
type CyclingInterval uint64

// The interval's floor and default.
const (
	CyclingIntervalMin     CyclingInterval = 1
	CyclingIntervalDefault CyclingInterval = 15
)

// UnmarshalConfig implements Unmarshaler: below the floor clamps with
// a warning rather than failing.
func (c *CyclingInterval) UnmarshalConfig(v any) error {
	n, err := decodeClamped[uint64](v, 0, math.MaxUint64, "cycling interval")
	if err != nil {
		return err
	}
	if CyclingInterval(n) < CyclingIntervalMin {
		log.Printf("config: cycling interval %d below minimum (%d), clamped", n, CyclingIntervalMin)
		n = uint64(CyclingIntervalMin)
	}
	*c = CyclingInterval(n)
	return nil
}

// MarshalConfig implements Marshaler.
func (c CyclingInterval) MarshalConfig() any { return encodeValue(reflect.ValueOf(uint64(c))) }

func (CyclingInterval) configSchema(*schemaGen) Schema {
	return rangedSchema(reflect.TypeFor[CyclingInterval](), int64(CyclingIntervalMin), nil)
}

// setDefaults is the entry's field defaults: fit-mode is Fill.
func (m *MonitorWallpaperConfig) setDefaults() { m.FitMode = wallpapermode.FitFill }
