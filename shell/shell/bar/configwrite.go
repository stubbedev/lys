package bar

import (
	"fmt"
	"reflect"

	"github.com/stubbedev/lys/desktop/config"
)

// changeConfig makes a change through ctx.WriteConfig and hands done its
// outcome on the loop: the error that refused or lost it, or nil once it
// is saved. done hears it even when the write itself remounted the bars
// and so retired the context's generation.
func (c ModuleContext) changeConfig(change config.Change, done func(error)) {
	if c.WriteConfig == nil {
		done(fmt.Errorf("config: set %s: the shell runs without a config service", change.Path))
		return
	}
	savedOnLoop(c.WriteConfig, c.onLoop)([]config.Change{change}, done)
}

// configWrite makes config changes and saves them, off the loop, then
// hands done the error that refused or lost them, or nil once they are
// saved.
type configWrite = func(changes []config.Change, done func(error))

// savedOnLoop is write with each outcome handed to its done through
// invoke, which must run it on the loop whatever generation is mounted.
func savedOnLoop(write configWrite, invoke func(func())) configWrite {
	return func(changes []config.Change, done func(error)) {
		write(changes, func(err error) { invoke(func() { done(err) }) })
	}
}

// barsAffected reports whether a reload changes anything the bars
// render. The recorder's capture settings, which its dropdown writes,
// only shape the next recording: rebuilding the bars for them would
// close the dropdown being edited, and no bar renders the emoji skin tone
// the launcher keeps from a pick. The dropdown sizes, which a drag of a
// dropdown's edge writes, resize the built dropdowns in place
// (dropdownRegistry.reconfigure). The night light follows the strength
// the brightness dropdown writes in place. High contrast and reduce
// transparency restyle the open bars instead (accessibilityChanged).
func barsAffected(old, next *config.Config) bool {
	if old == nil || next == nil {
		return true
	}
	a, b := *old, *next
	for _, c := range []*config.Config{&a, &b} {
		c.Styling.HighContrast, c.Styling.ReduceTransparency = false, false
		r := &c.Recorder
		r.Microphone, r.MicrophoneDevice, r.SystemAudio = false, "", false
		r.WebcamEnabled, r.WebcamDevice = false, ""
		r.WebcamX, r.WebcamY = 0, 0
		c.Launcher.Emoji.SkinTone = ""
		c.Dropdowns = config.DropdownsConfig{}
		c.Nightlight.Temperature = 0
	}
	return !reflect.DeepEqual(a, b)
}

// accessibilityChanged reports a change of high contrast or reduce
// transparency, which restyles the open bars without rebuilding them.
func accessibilityChanged(old, next *config.Config) bool {
	return old.Styling.HighContrast != next.Styling.HighContrast || old.Styling.ReduceTransparency != next.Styling.ReduceTransparency
}
