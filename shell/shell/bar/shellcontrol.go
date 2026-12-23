package bar

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/lockclient"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/shell/service/widgetipc"
	"github.com/stubbedev/lys/shell/shell/osd"
	"github.com/stubbedev/lys/ui/app"
)

// shellControl is the running shell for Shell1.
type shellControl struct {
	app    *app.Application
	locker *lockclient.Client
}

func (c shellControl) Lock(ctx context.Context) error { return c.locker.Lock(ctx) }

func (c shellControl) Quit() { c.app.Invoke(c.app.Quit) }

func (c shellControl) Inspect() { c.app.Invoke(func() { c.app.SetInspect(true) }) }

// barControl is the bars for Bar1: it asks them on the loop.
type barControl struct {
	app     *app.Application
	bars    *surfaceSet[config.BarLayout]
	rt      *barRuntime
	focused func() (string, bool)
}

func (c barControl) onLoop(what, output string, do func(output string) error) error {
	return answerOnLoop(c.app, fmt.Sprintf("%s on %q", what, output), func() error { return do(output) })
}

func (c barControl) Show(output string) error { return c.onLoop("show the bar", output, c.bars.show) }

func (c barControl) Hide(output string) error { return c.onLoop("hide the bar", output, c.bars.hide) }

func (c barControl) Toggle(output string) error {
	return c.onLoop("toggle the bar", output, c.bars.toggle)
}

func (c barControl) Reveal(output string) error {
	return c.onLoop("reveal the bar", output, func(output string) error { return c.bars.peek(output, peekDuration) })
}

func (c barControl) Focus(output string) error {
	preferred, _ := c.focused()
	return c.onLoop("focus the bar", output, func(output string) error { return c.bars.walk(output, preferred) })
}

func (c barControl) ToggleDashboard(output string) error {
	if err := c.onLoop("find the bar", output, c.bars.find); err != nil {
		return err
	}
	return toggleDashboardOnLoop(c.app, c.rt, output, c.focused)
}

// widgetControl is the custom widgets and the OSD for Widget1.
type widgetControl struct {
	updates *customUpdates
	osd     *osd.Osd
	config  func() *config.Config
}

func (c widgetControl) ShowToast(toast widgetipc.Toast) error {
	event, err := osd.ToastEvent(toast, c.config().Osd)
	if err != nil {
		return err
	}
	c.osd.Show(event)
	return nil
}

func (c widgetControl) Update(id, output string) error {
	if _, ok := c.config().CustomByID(id); !ok {
		return dbusx.ErrNotFound.Errorf("no custom widget is called %q", id)
	}
	c.updates.dispatch(id, output)
	return nil
}

func widgetsConfigured(cfg *config.Config) widgetipc.Configured {
	configured := widgetipc.Configured{
		Widgets: make([]string, len(cfg.Custom)),
		Presets: make([]widgetipc.Preset, len(cfg.Osd.Presets)),
	}
	for i, def := range cfg.Custom {
		configured.Widgets[i] = def.Id
	}
	for i, preset := range cfg.Osd.Presets {
		configured.Presets[i] = osd.Preset(preset)
	}
	return configured
}
