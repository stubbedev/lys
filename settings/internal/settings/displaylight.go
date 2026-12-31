package settings

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/brightnessipc"
	"github.com/stubbedev/lys/shell/service/nightlight"
	"github.com/stubbedev/lys/shell/service/nightlightipc"
	"github.com/stubbedev/lys/ui/widget"
)

// brightnessControl is lys-shell's brightness of the displays: the level
// of each one a backlight or DDC/CI monitor drives, and setting one.
type brightnessControl interface {
	// follow has handle take the levels now and each new ones, and failed
	// why there are none, until close.
	follow(handle func([]brightnessipc.Level), failed func(error)) error
	set(ctx context.Context, output string, change brightnessipc.Change) (float64, error)
	close() error
}

type shellBrightness struct {
	conn   *dbus.Conn
	client *brightnessipc.Client
}

func openBrightness(dial func() (*dbus.Conn, error)) (brightnessControl, error) {
	conn, err := dialShell(dial)
	if err != nil {
		return nil, err
	}
	return &shellBrightness{conn: conn, client: brightnessipc.NewClient(conn)}, nil
}

func (c *shellBrightness) follow(handle func([]brightnessipc.Level), failed func(error)) error {
	_, err := c.client.Follow(context.Background(), handle, failed)
	return err
}

func (c *shellBrightness) set(ctx context.Context, output string, change brightnessipc.Change) (float64, error) {
	return c.client.Set(ctx, output, change)
}

func (c *shellBrightness) close() error { return c.conn.Close() }

// displayLight is the brightness of the displays the Displays page
// shows, as lys-shell last told it.
type displayLight struct {
	ctl    brightnessControl
	levels map[string]float64
	err    error
	known  bool
}

func (p *displaysPanel) followBrightness() {
	type opened struct {
		ctl brightnessControl
		err error
	}
	asyncAlways(p.k, func() opened {
		ctl, err := p.k.brightness()
		if err != nil {
			return opened{err: err}
		}
		if err := ctl.follow(
			func(levels []brightnessipc.Level) { p.k.invoke(func() { p.brightnessTold(levels, nil) }) },
			func(err error) { p.k.invoke(func() { p.brightnessTold(nil, err) }) },
		); err != nil {
			return opened{err: errors.Join(err, ctl.close())}
		}
		return opened{ctl: ctl}
	}, func(o opened) {
		switch {
		case p.closed && o.ctl != nil:
			_ = o.ctl.close()
		case o.err != nil:
			p.brightnessTold(nil, o.err)
		default:
			p.light.ctl = o.ctl
		}
	})
}

func (p *displaysPanel) brightnessTold(levels []brightnessipc.Level, err error) {
	if p.closed {
		return
	}
	p.light.known, p.light.err = true, err
	p.light.levels = make(map[string]float64, len(levels))
	for _, l := range levels {
		p.light.levels[l.Output] = l.Percent
	}
	p.showBrightness()
}

func (p *displaysPanel) setBrightness(v float64) {
	if p.light.ctl == nil || p.selected >= len(p.draft) {
		return
	}
	ctl, name := p.light.ctl, p.draft[p.selected].Name
	type result struct {
		level float64
		err   error
	}
	async(p.k, func() result {
		change, err := brightnessipc.Absolute(math.Round(v))
		if err != nil {
			return result{err: err}
		}
		level, err := callWithin(shellCallWait, func(ctx context.Context) (float64, error) { return ctl.set(ctx, name, change) })
		return result{level, err}
	}, func(r result) {
		if p.closed {
			return
		}
		if r.err != nil {
			p.fail("settings-displays-brightness-failed", r.err)
			return
		}
		p.light.levels[name] = r.level
		p.showBrightness()
	})
}

// showBrightness shows the selected display's level, or why there is
// none.
func (p *displaysPanel) showBrightness() {
	t := locale.T()
	p.lightRow.SetVisible(p.light.known && len(p.draft) > 0)
	if !p.light.known || len(p.draft) == 0 {
		return
	}
	level, ok := p.light.levels[p.draft[p.selected].Name]
	p.lightSlider.SetVisible(ok)
	switch {
	case p.light.err != nil:
		p.lightState.Unavailable("", t.Get("settings-displays-brightness-unavailable"), p.light.err)
	case !ok:
		p.lightState.Empty("", t.Get("settings-displays-brightness-none"))
	default:
		p.lightState.Clear()
		p.lightSlider.Set(level)
	}
}

func (p *displaysPanel) closeBrightness() {
	if p.light.ctl != nil {
		_ = p.light.ctl.close()
		p.light.ctl = nil
	}
}

// nightlightControl is lys-shell's night light, on or off, and a
// temperature shown for nightlightipc.PreviewLength.
type nightlightControl interface {
	switchControl[bool]
	preview(ctx context.Context, kelvin uint32) error
}

type shellNightlight struct {
	shellService
	client *nightlightipc.Client
}

func openNightlight(dial func() (*dbus.Conn, error)) (nightlightControl, error) {
	svc, err := openShellService(dial, nightlightipc.Address)
	if err != nil {
		return nil, err
	}
	return &shellNightlight{shellService: svc, client: nightlightipc.NewClient(svc.conn)}, nil
}

func (c *shellNightlight) read(ctx context.Context) (bool, error) {
	status, err := c.client.Status(ctx)
	return status.Enabled, err
}

func (c *shellNightlight) changes(ctx context.Context) (<-chan struct{}, error) {
	return c.ticks(ctx, "the night light")
}

func (c *shellNightlight) set(ctx context.Context, on bool) error {
	return c.client.SetEnabled(ctx, on)
}

func (c *shellNightlight) preview(ctx context.Context, kelvin uint32) error {
	return c.client.Preview(ctx, kelvin)
}

var nightlightSwitch = switchSpec[bool]{
	open: func(k *kit) (switchControl[bool], error) {
		ctl, err := k.nightlight()
		if err != nil {
			return nil, err
		}
		return ctl, nil
	},
	on:          func(on bool) bool { return on },
	words:       func(k *kit, on bool) (string, error) { return nightlightWords(k, on, k.clock.Now()) },
	label:       "settings-nightlight-now",
	loading:     "settings-shell-asking",
	unavailable: "settings-nightlight-unavailable",
	refused:     "settings-nightlight-refused",
}

func nightlightNow(k *kit) rowPart { return newShellSwitch(k, nightlightSwitch) }

// nightlightWords say whether the night light is on and, under a
// schedule, until when a switch holds: a switch made now lasts until
// the schedule's next change and the schedule then keeps it to the end
// of the night.
func nightlightWords(k *kit, on bool, now time.Time) (string, error) {
	t := locale.T()
	cfg := k.store.config(nightlightPath).Nightlight
	switch {
	case !cfg.AutoSchedule && on:
		return t.Get("settings-nightlight-is-on"), nil
	case !cfg.AutoSchedule:
		return t.Get("settings-nightlight-is-off"), nil
	case cfg.Schedule == config.NightlightScheduleSun && on:
		return t.Get("settings-nightlight-on-until-sunrise"), nil
	case cfg.Schedule == config.NightlightScheduleSun:
		return t.Get("settings-nightlight-turn-on-until-sunrise"), nil
	}
	morning := cfg.CustomHours.Hours().To()
	end := morning.On(now)
	if !end.After(now) {
		end = morning.On(now.AddDate(0, 0, 1))
	}
	at, err := shownTimeOfDay(k.host.timeLocale(), k.store, end, now)
	if on {
		return t.Get("settings-nightlight-on-until", i18n.Str("time", at)), err
	}
	return t.Get("settings-nightlight-turn-on-until", i18n.Str("time", at)), err
}

var kelvin = withEditor(func(k *kit, s valuePlace, _ config.FieldMeta) control {
	return newKelvinEditor(k, numberSlot(s, config.FieldInt))
})

// kelvinEditor is the night light's temperature: a slider tinted as the
// filter tints white, and a button showing the slider's temperature on
// the screen for nightlightipc.PreviewLength, on its row's title line so
// the slider's track ends where its page's other sliders' do.
type kelvinEditor struct {
	onBox
	k       *kit
	slider  *slider
	button  *widget.Button
	label   *widget.Label
	problem *inlineState
}

func newKelvinEditor(k *kit, s slot[float64]) *kelvinEditor {
	t := locale.T()
	e := &kelvinEditor{k: k}
	e.root = rootBox{gapBox(widget.Column), owned{e}}
	e.slider = newSlider(k, s, sliderSpec{lo: warmestKelvin, hi: coolestKelvin, precision: wholeNumbers, format: unitKelvin.format(0)})
	e.slider.root.Knob.SetTrack(kelvinTrack()...)
	e.label = k.label(t.Get("settings-nightlight-preview"))
	e.button = k.roleButton(roleSecondary, e.label, e.preview)
	e.button.SetTooltip(t.Get("settings-nightlight-preview-tooltip", i18n.Int("seconds", int64(nightlightipc.PreviewLength/time.Second))))
	e.problem = k.inlineState()
	e.root.Append(e.slider.widget(), false)
	e.root.Append(e.problem.widget(), false)
	return e
}

func (e *kelvinEditor) rowActions() []widget.Widget { return []widget.Widget{e.button} }

func (e *kelvinEditor) refresh() { e.slider.refresh() }

// preview asks lys-shell to show the slider's temperature, the button
// saying so until the preview ends.
func (e *kelvinEditor) preview() {
	t := locale.T()
	temp := uint32(math.Round(e.slider.root.Value()))
	e.previewing(true)
	e.problem.Clear()
	async(e.k, func() error {
		ctl, err := e.k.nightlight()
		if err != nil {
			return err
		}
		err = doWithin(shellCallWait, func(ctx context.Context) error { return ctl.preview(ctx, temp) })
		return errors.Join(err, ctl.close())
	}, func(err error) {
		if err != nil {
			e.previewing(false)
			e.problem.Error(t.Get("settings-nightlight-preview-failed"), err, nil)
			return
		}
		e.k.clock.AfterFunc(nightlightipc.PreviewLength, func() { e.k.invoke(func() { e.previewing(false) }) })
	})
}

func (e *kelvinEditor) previewing(on bool) {
	key := "settings-nightlight-preview"
	if on {
		key = "settings-nightlight-previewing"
	}
	e.label.SetText(locale.T().Get(key))
	e.button.SetEnabled(!on)
}

// kelvinTrack is white as the night light tints it, at even steps from
// the warmest temperature the slider offers to the coolest.
func kelvinTrack() []render.Color {
	out := make([]render.Color, kelvinStops)
	for i := range uint32(kelvinStops) {
		temp := warmestKelvin + (coolestKelvin-warmestKelvin)*i/(kelvinStops-1)
		setting, err := nightlight.NewSetting(temp, 100)
		if err != nil {
			panic(fmt.Sprintf("settings: the night light slider's %dK: %v", temp, err))
		}
		out[i] = tint(setting)
	}
	return out
}

func channel(scale float64) uint8 { return uint8(math.Round(scale * math.MaxUint8)) }
