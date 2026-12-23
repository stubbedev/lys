package bar

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/shell/service/brightness"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

func TestAShellWithoutTheServicesOffersNoDisplaySources(t *testing.T) {
	d := displayDeps(ModuleContext{}, func() *config.Config { return config.Defaults() })
	if d.Brightness != nil || d.KeyboardBacklight != nil || d.NightLight != nil || d.Appearance != nil {
		t.Errorf("deps %+v, want none", d)
	}
}

func TestTheDisplaySourcesReadTheShellsServices(t *testing.T) {
	ctx := ModuleContext{
		OutputBrightness: brightness.NewOutputs(nil, func() (string, bool) { return "", false }, func() float64 { return 0 }),
		Nightlight:       &nightlightService{},
		WriteConfig:      func([]config.Change, func(error)) {},
		Themes:           config.BuiltinThemes,
	}
	d := displayDeps(ctx, func() *config.Config { return config.Defaults() })
	if d.Brightness == nil || d.NightLight == nil || d.Appearance == nil || d.KeyboardBacklight != nil {
		t.Errorf("deps %+v", d)
	}
}

func TestWaitingForTheLoopEndsWithTheContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := onLoopWait(ctx, func(func()) {}, func() int { return 1 }); !errors.Is(err, context.Canceled) {
		t.Errorf("a loop that dropped the work: %v, want the context's end", err)
	}
	if got, err := onLoopWait(context.Background(), func(fn func()) { fn() }, func() int { return 7 }); err != nil || got != 7 {
		t.Errorf("a loop that ran it: %v %v", got, err)
	}
}

func TestTheNightLightIsReadOnTheLoop(t *testing.T) {
	loop := newHeadlessLoop()
	svc := &nightlightService{connected: true, enabled: true, cfg: config.NightlightConfig{Temperature: 3800}}
	n := launcherNightLight{svc: svc, invoke: loop.Invoke}
	st, running, err := n.State(context.Background())
	if err != nil || !running || st != (search.NightLightState{On: true, Kelvin: 3800}) {
		t.Errorf("state %+v %v %v", st, running, err)
	}
	svc.unavailable = errors.New("no gamma control")
	if _, running, err := n.State(context.Background()); err != nil || running {
		t.Errorf("an unavailable night light runs: %v %v", running, err)
	}
}

func TestAppearanceWritesWaitForEachToBeSaved(t *testing.T) {
	var paths []string
	refused := errors.New("not a color")
	a := launcherAppearance{
		current: config.Defaults, themes: config.BuiltinThemes,
		write: func(changes []config.Change, done func(error)) {
			var err error
			for _, c := range changes {
				paths = append(paths, c.Path)
				if c.Path == config.PalettePath("primary") {
					err = refused
				}
			}
			go done(err)
		},
	}
	if err := a.Write(context.Background(), []config.Write{{Path: config.AppearancePath, Value: "dark"}}); err != nil {
		t.Errorf("a saved write: %v", err)
	}
	if err := a.Write(context.Background(), []config.Write{{Path: config.AppearancePath, Value: "dark"}, {Path: config.PalettePath("primary"), Value: "x"}}); !errors.Is(err, refused) {
		t.Errorf("a refused write: %v", err)
	}
	if want := []string{config.AppearancePath, config.AppearancePath, config.PalettePath("primary")}; !slices.Equal(paths, want) {
		t.Errorf("paths %q", paths)
	}
	never := launcherAppearance{write: func([]config.Change, func(error)) {}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := never.Write(ctx, []config.Write{{Path: config.AppearancePath, Value: "dark"}}); !errors.Is(err, context.Canceled) {
		t.Errorf("a write never saved: %v", err)
	}
}
