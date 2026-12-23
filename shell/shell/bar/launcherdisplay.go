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
	if ctx.SetConfig != nil && ctx.Themes != nil {
		d.Appearance = launcherAppearance{current: current, themes: ctx.Themes, set: ctx.SetConfig}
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
	set     func(path string, value any, done func(error))
}

func (a launcherAppearance) Styling() config.StylingConfig { return a.current().Styling }

func (a launcherAppearance) Themes() []config.ThemeEntry { return a.themes() }

// Write implements search.Appearance through writeConfig.
func (a launcherAppearance) Write(ctx context.Context, writes []config.Write) error {
	return writeConfig(ctx, a.set, writes)
}

// launcherConfig is the config service's writes as the launcher's
// aliases and favourites are saved through them.
type launcherConfig struct {
	set func(path string, value any, done func(error))
}

// Write implements search.ConfigWriter through writeConfig.
func (c launcherConfig) Write(ctx context.Context, writes []config.Write) error {
	return writeConfig(ctx, c.set, writes)
}

// writeConfig queues every write through set and waits until each is
// saved or refused, at most launcherLoopTimeout.
func writeConfig(ctx context.Context, set func(path string, value any, done func(error)), writes []config.Write) error {
	ctx, cancel := context.WithTimeout(ctx, launcherLoopTimeout)
	defer cancel()
	saved := make(chan error, len(writes))
	for _, w := range writes {
		set(w.Path, w.Value, func(err error) { saved <- err })
	}
	errs := make([]error, 0, len(writes))
	for range writes {
		select {
		case err := <-saved:
			errs = append(errs, err)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return errors.Join(errs...)
}
