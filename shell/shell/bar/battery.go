package bar

import (
	"errors"
	"math"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/desktop/service/powersupply"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/ui/widget"
)

// batteryLabel renders the format template: the only variable its
// context carries is "percent" (rounded), and the braces are
// whitespace-insensitive. No battery maps to the unavailable label.
func batteryLabel(format string, percentage float64, present bool) string {
	if !present {
		return shelllocale.T("bar-battery-unavailable")
	}
	return jinja.RenderOr(format, batteryVars(percentage))
}

func batteryVars(percentage float64) map[string]any {
	return map[string]any{"percent": int64(math.Round(percentage))}
}

// battery is the module: a label fed from the battery snapshot,
// refreshed on PropertiesChanged.
type battery struct {
	ctx    ModuleContext
	source powersupply.Source
	btn    *barButton
	icon   *widget.Icon
	firstRead
}

func newBattery(ctx ModuleContext) (Module, error) {
	if ctx.App == nil {
		// Headless construction has no loop to subscribe on.
		return nil, errors.New("battery: requires the application loop")
	}
	if ctx.Battery == nil {
		return nil, errors.New("battery: no battery source available")
	}
	m := &battery{ctx: ctx, source: ctx.Battery}
	m.icon = barview.Icon(ctx.Config.Battery.Icon())
	m.btn = newBarButton(ctx, m.icon, "")
	followReads(ctx, "battery", &m.firstRead, readFollow[powersupply.Device]{subscribe: m.source.Subscribe, read: m.source.Read, apply: m.apply})
	return m, nil
}

// apply updates the label and state icon for the device.
func (m *battery) apply(dev powersupply.Device) {
	cfg := m.ctx.Config.Battery
	label := batteryLabel(cfg.Format, dev.Percentage, dev.IsPresent)
	m.btn.ApplyThresholds(dev.Percentage, m.ctx.Config.Thresholds.Battery)
	m.btn.SetLabel(label)
	if m.icon != nil {
		barview.ShowIcon(m.icon, batteryIcon(cfg, dev))
	}
}

// batteryIcon is the battery's icon: alert when absent or unknown,
// charging when charging, else the level list bucketed by percentage, a
// battery held at its charge limit among them.
func batteryIcon(cfg config.BatteryConfig, dev powersupply.Device) config.IconChoice {
	switch {
	case !dev.IsPresent || dev.State == powersupply.StateUnknown:
		return cfg.AlertChoice()
	case batteryCharging(dev.State):
		return config.IconChoice{Name: cfg.ChargingIcon, State: config.BatteryCharging}
	}
	return cfg.LevelIcon(dev.Percentage)
}

func (m *battery) Root() widget.Widget { return m.btn }

func (m *battery) button() *barButton { return m.btn }
