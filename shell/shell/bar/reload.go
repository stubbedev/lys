package bar

import (
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/stubbedev/lys/desktop/config"
)

// settings are the parts of the config that a surface is built from, by
// their paths: it is built again when one of them changed.
type settings []string

func (s settings) touchedBy(changed config.Changes) bool {
	return slices.ContainsFunc(s, changed.Touch)
}

// besideBars are the settings that no bar and no dropdown is built from, or
// that both follow as they stand. The recorder's capture settings, which its
// dropdown writes, only shape the next recording: rebuilding for them would
// close the dropdown being edited. The dropdown sizes, which a drag of a
// dropdown's edge writes, resize the built dropdowns, the night light follows
// the strength the brightness dropdown writes, and accessibilitySettings
// restyle the open bars.
var besideBars = append(settings{
	"dock", "dropdowns", "osd", "login", "share-picker", "launcher", "wallpaper", "portal", "agents", "calendar",
	"clipboard", "colorpicker", "idle", "passwords", "drives", "notes", "mcp",
	"modules.nightlight.temperature",
	"modules.recorder.microphone", "modules.recorder.microphone-device", "modules.recorder.system-audio",
	"modules.recorder.webcam-enabled", "modules.recorder.webcam-device", "modules.recorder.webcam-x", "modules.recorder.webcam-y",
}, accessibilitySettings...)

var accessibilitySettings = settings{"styling.high-contrast", "styling.reduce-transparency"}

// barSettings are what the bars and their dropdowns are built from: every
// setting that besideBars does not name, so that a new one rebuilds them.
var barSettings = sync.OnceValue(func() settings {
	return slices.DeleteFunc(settings(config.LeafPaths()), func(path string) bool {
		return slices.ContainsFunc(besideBars, func(above string) bool { return path == above || strings.HasPrefix(path, above+".") })
	})
})

var (
	dockSettings = settings{"dock", "general", "styling", "animations", "bar.scale", "modules.systray.item-gap", "launcher.terminal"}
	// dayWidgetsSettings are what the widgets on the wallpaper are built from.
	dayWidgetsSettings = settings{"wallpaper.widgets", "general", "styling", "bar.dropdown-opacity", "modules.clock"}
)

// publishedConfig is a config and what changed in it; a config.Service is one.
type publishedConfig interface {
	Config() *config.Config
	Changes() config.Cursor
}

// reloadQueue applies the published config on the loop, coalescing what is
// published before the loop gets to it into one apply of the latest, with
// all that changed since the one before.
type reloadQueue struct {
	invoke func(func())
	apply  func(next *config.Config, changed config.Changes)
	source publishedConfig
	queued atomic.Bool

	// Only on the loop: how far the changes were followed, and whether the
	// config was another before that.
	changes config.Cursor
	missed  bool
}

func newReloadQueue(applied *config.Config, source publishedConfig, invoke func(func()), apply func(next *config.Config, changed config.Changes)) *reloadQueue {
	q := &reloadQueue{invoke: invoke, apply: apply, source: source, changes: source.Changes()}
	q.missed = source.Config() != applied
	return q
}

// push queues an apply. It runs on any goroutine, once a change is published.
func (q *reloadQueue) push() {
	if q.queued.CompareAndSwap(false, true) {
		q.invoke(q.flush)
	}
}

func (q *reloadQueue) flush() {
	q.queued.Store(false)
	changed := q.changes.Next()
	if q.missed {
		changed, q.missed = config.ChangesOf(""), false
	}
	if changed.Any() {
		q.apply(q.source.Config(), changed)
	}
}
