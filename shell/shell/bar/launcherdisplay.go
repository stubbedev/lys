package bar

import (
	"context"
	"errors"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// launcherLoopTimeout bounds a launcher action's wait for the bar's loop
// and for a config write to be saved.
const launcherLoopTimeout = 5 * time.Second

// displayDeps are the brightness, night light and appearance services
// the launcher's display sources read, each left nil where the shell
// runs without it.
func displayDeps(ctx ModuleContext, current func() *config.Config) search.DisplayDeps {
	var d search.DisplayDeps
	if ctx.OutputBrightness != nil {
		d.Brightness = ctx.OutputBrightness
	}
	if ctx.KeyboardLight != nil {
		d.KeyboardBacklight = ctx.KeyboardLight
	}
	if ctx.Nightlight != nil {
		d.NightLight = launcherNightLight{svc: ctx.Nightlight, invoke: ctx.Invoke}
	}
	if ctx.WriteConfig != nil && ctx.Themes != nil {
		d.Appearance = launcherAppearance{current: current, themes: ctx.Themes, write: ctx.WriteConfig}
	}
	return d
}

// onLoopWait runs fn on the loop invoke hands it to and returns what it
// returned, or ctx's error, or a timeout's, once neither came first: a
// retired generation drops what it is handed.
func onLoopWait[T any](ctx context.Context, invoke func(func()), fn func() T) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, launcherLoopTimeout)
	defer cancel()
	got := make(chan T, 1)
	invoke(func() { got <- fn() })
	select {
	case v := <-got:
		return v, nil
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

// launcherNightLight is the night light service as the launcher drives
// it, every call made on the bar's loop.
type launcherNightLight struct {
	svc    *nightlightService
	invoke func(func())
}

// nightLightNow is the night light's state and whether it runs.
type nightLightNow struct {
	state   search.NightLightState
	running bool
}

func (n launcherNightLight) State(ctx context.Context) (search.NightLightState, bool, error) {
	now, err := onLoopWait(ctx, n.invoke, func() nightLightNow {
		s := n.svc
		return nightLightNow{
			state:   search.NightLightState{On: s.showing(), Kelvin: s.cfg.Temperature},
			running: s.connected && s.unavailable == nil,
		}
	})
	return now.state, now.running, err
}

func (n launcherNightLight) SetOn(ctx context.Context, on bool) error {
	refused, err := onLoopWait(ctx, n.invoke, func() error { return n.svc.setEnabled(on) })
	return errors.Join(err, refused)
}

func (n launcherNightLight) SetTemperature(ctx context.Context, kelvin uint32) error {
	refused, err := onLoopWait(ctx, n.invoke, func() error { return n.svc.setTemperature(kelvin) })
	return errors.Join(err, refused)
}

// launcherAppearance is the config's [styling] as the launcher reads and
// writes it: the live config, the theme presets, and the config service's
// writes.
type launcherAppearance struct {
	current func() *config.Config
	themes  func() []config.ThemeEntry
	write   configWrite
}

func (a launcherAppearance) Styling() config.StylingConfig { return a.current().Styling }

func (a launcherAppearance) Themes() []config.ThemeEntry { return a.themes() }

// Write implements search.AppearanceSettings through writeConfig.
func (a launcherAppearance) Write(ctx context.Context, writes []config.Write) error {
	changes := make([]config.Change, len(writes))
	for i, w := range writes {
		changes[i] = config.Set(w.Path, w.Value)
	}
	return writeConfig(ctx, a.write, changes...)
}

// launcherConfig is the config service's writes as the launcher's
// aliases, favourites and hotkeys are saved through them.
type launcherConfig struct{ write configWrite }

// Write implements search.ConfigWriter through writeConfig.
func (c launcherConfig) Write(ctx context.Context, change config.Change) error {
	return writeConfig(ctx, c.write, change)
}

// writeConfig makes changes through write and waits until they are saved
// or refused, at most launcherLoopTimeout.
func writeConfig(ctx context.Context, write configWrite, changes ...config.Change) error {
	ctx, cancel := context.WithTimeout(ctx, launcherLoopTimeout)
	defer cancel()
	saved := make(chan error, 1)
	write(changes, func(err error) { saved <- err })
	select {
	case err := <-saved:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
