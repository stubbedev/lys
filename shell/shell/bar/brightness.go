package bar

import (
	"context"
	"errors"
	"log"
	"math"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/brightness"
	"github.com/stubbedev/lys/shell/service/kbdlight"
	"github.com/stubbedev/lys/ui/widget"
)

// brightnessNoDevice is NO_DEVICE_LABEL.
const brightnessNoDevice = "--%"

// brightnessAutoIcon stands in for the level icon while automatic
// brightness follows the room's light.
const brightnessAutoIcon = symbolic.SunMoon

// brightnessLabel is helpers.rs's format_label: the one variable is
// the rounded percent.
func brightnessLabel(format string, percent float64) string {
	return jinja.RenderOr(format, percentVars(percent))
}

func percentVars(percent float64) map[string]any {
	return map[string]any{"percent": int64(math.Round(percent))}
}

// autoBrightnessSource is lys-power's automatic brightness
// (*brightness.Auto).
type autoBrightnessSource interface {
	Control() brightness.Control
	Subscribe() (<-chan struct{}, func())
	Resume(ctx context.Context) error
}

// startAutoBrightness follows automatic brightness on the shell's
// session bus for every bar, leaving ctx.AutoBrightness nil without a
// bus, and holds keyboard off in a bright room unless it is nil; the
// returned func stops following.
func startAutoBrightness(ctx *ModuleContext, conn *dbus.Conn, keyboard *kbdlight.Light) func() {
	if conn == nil {
		return func() {}
	}
	auto, err := brightness.FollowAuto(conn, logutil.Logged("brightness"))
	if err != nil {
		log.Printf("brightness: %v", err)
		return func() {}
	}
	ctx.AutoBrightness = auto
	stopRoom := func() {}
	if keyboard != nil {
		stopRoom = followBrightRoom(auto, keyboard)
	}
	return func() {
		stopRoom()
		if err := auto.Close(); err != nil {
			log.Printf("brightness: %v", err)
		}
	}
}

// followControl applies who sets the backlight now, then each change
// of it until life ends; without automatic brightness it is
// ControlManual for good.
func followControl(mc ModuleContext, life context.Context, auto autoBrightnessSource, apply func(brightness.Control)) {
	if auto == nil {
		apply(brightness.ControlManual)
		return
	}
	ticks, stop := auto.Subscribe()
	apply(auto.Control())
	mc.Go(func() {
		defer stop()
		for {
			select {
			case <-life.Done():
				return
			case _, ok := <-ticks:
				if !ok {
					return
				}
				control := auto.Control()
				mc.Invoke(func() {
					if life.Err() == nil {
						apply(control)
					}
				})
			}
		}
	})
}

// brightnessModule is the bar button: the mean percentage across
// backlights with its level icon, refreshed on sysfs changes, and
// automatic brightness's icon while it follows the room's light.
type brightnessModule struct {
	ctx     ModuleContext
	source  brightness.Source
	btn     *barButton
	icon    *widget.Icon
	devices []brightness.Device
	control brightness.Control
	firstRead
}

func newBrightness(ctx ModuleContext) (Module, error) {
	if ctx.Brightness == nil {
		return nil, errors.New("brightness: no backlight source available")
	}
	cfg := ctx.Config.Brightness
	m := &brightnessModule{ctx: ctx, source: ctx.Brightness}
	m.icon = barview.Icon(cfg.Icon())
	m.btn = newBarButton(ctx, m.icon, "")
	followControl(ctx, ctx.Life(), ctx.AutoBrightness, m.applyControl)
	followReads(ctx, "brightness", &m.firstRead, readFollow[[]brightness.Device]{subscribe: infallibleStop(ctx.Brightness.Subscribe), read: m.source.Devices, apply: m.apply})
	return m, nil
}

func (m *brightnessModule) apply(devices []brightness.Device) {
	m.devices = devices
	m.show()
}

func (m *brightnessModule) applyControl(control brightness.Control) {
	m.control = control
	m.show()
}

// show is refresh_display: the label and icon for the mean level and
// its threshold colors, or "--%" and the first icon without a device;
// the automatic icon while automatic brightness follows, and who sets
// the backlight in the description.
func (m *brightnessModule) show() {
	cfg := m.ctx.Config.Brightness
	percent, ok := brightness.AveragePercentage(m.devices)
	label := brightnessNoDevice
	if ok {
		label = brightnessLabel(cfg.Format, percent)
	}
	m.btn.SetLabel(label)
	m.btn.SetDescription(brightnessDescription(m.control, label))
	m.setIcon(brightnessIcon(cfg, m.control, percent))
	if ok {
		m.btn.ApplyThresholds(percent, cfg.Thresholds)
	}
}

// brightnessDescription is the module's state in words: the label
// alone while the user sets the backlight, and whether automatic
// brightness follows or is paused otherwise.
func brightnessDescription(control brightness.Control, label string) string {
	words, ok := brightnessControlWords(control)
	if !ok {
		return ""
	}
	return shelllocale.T(words.bar, i18n.Str("level", label))
}

// brightnessWords are the messages automatic brightness is described
// by: the bar's line, which takes the level, and the dropdown card's.
type brightnessWords struct {
	bar, card string
}

// brightnessControlWords is control's words; false while the user alone
// sets the backlight.
func brightnessControlWords(control brightness.Control) (brightnessWords, bool) {
	switch control {
	case brightness.ControlFollowing:
		return brightnessWords{bar: "bar-brightness-following", card: "dropdown-brightness-auto-following"}, true
	case brightness.ControlPaused:
		return brightnessWords{bar: "bar-brightness-paused", card: "dropdown-brightness-auto-paused"}, true
	}
	return brightnessWords{}, false
}

// brightnessIcon is the level icon at percent, the automatic icon while
// automatic brightness follows.
func brightnessIcon(cfg config.BrightnessConfig, control brightness.Control, percent float64) config.IconChoice {
	if control == brightness.ControlFollowing {
		return config.IconChoice{Name: brightnessAutoIcon}
	}
	return cfg.LevelIcon(percent)
}

func (m *brightnessModule) setIcon(choice config.IconChoice) {
	if m.icon != nil && choice.Name != "" {
		barview.ShowIcon(m.icon, choice)
	}
}

func (m *brightnessModule) Root() widget.Widget { return m.btn }

func (m *brightnessModule) button() *barButton { return m.btn }
