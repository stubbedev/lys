package search

import (
	"context"
	"errors"
	"log"
	"math"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/shell/service/brightnessipc"
	"github.com/stubbedev/lys/shell/service/kbdlight"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/nightlightipc"
)

// The icons of display rows.
var (
	iconBrightness        launcher.Icon = launcher.IconName(symbolic.Sun)
	iconKeyboardBacklight launcher.Icon = launcher.IconName(symbolic.Keyboard)
	iconNightLight        launcher.Icon = launcher.IconName(symbolic.Sunset)
)

// The words that start a brightness answer: `bright 60`, `brightness`.
const (
	brightPrefix      = "bright "
	brightnessPrefix  = "brightness "
	brightnessStep    = 10
	nightLightPrefix  = "night "
	nightLightKelvinK = "k"
)

// DisplayDeps is what the brightness, night light, displays and
// appearance sources read, each nil where the shell has none.
type DisplayDeps struct {
	Brightness        BrightnessControl
	KeyboardBacklight KeyboardBacklight
	NightLight        NightLight
	Appearance        AppearanceSettings
	// Outputs are the compositor's outputs the Displays source changes,
	// and Changes the change of them waiting to be kept; Displays needs
	// both.
	Outputs DisplayOutputs
	Changes *DisplayChanges
}

// BrightnessControl is the outputs' brightness (brightness.Outputs); an
// output "" is the focused one.
type BrightnessControl interface {
	Level(ctx context.Context, output string) (brightnessipc.Level, error)
	Set(ctx context.Context, output string, c brightnessipc.Change) (float64, error)
}

// KeyboardBacklight is the keyboard backlights (kbdlight.Light).
type KeyboardBacklight interface {
	Levels(ctx context.Context) ([]kbdlight.Level, error)
	Set(ctx context.Context, name string, raw uint32) error
}

// NewBrightness is the brightness answer over control and the keyboard
// backlight's levels over keyboard; a nil one offers none of its rows.
func NewBrightness(control BrightnessControl, keyboard KeyboardBacklight) []Provider {
	var out []Provider
	if control != nil {
		out = append(out, &BrightnessAnswer{control: control})
	}
	if keyboard != nil {
		out = append(out, &KeyboardBacklightLevels{keyboard: keyboard})
	}
	return out
}

// BrightnessAnswer answers `bright` with the focused output's brightness
// and a slider, and `bright N` with setting it. Any other query asks
// nothing.
type BrightnessAnswer struct{ control BrightnessControl }

// Spec implements Provider.
func (*BrightnessAnswer) Spec() Spec {
	return Spec{Section: SectionAnswer, MinQuery: len(strings.TrimSpace(brightPrefix))}
}

func (*BrightnessAnswer) prefixes() []string { return []string{"bright", "brightness"} }

// Asks implements Selective: a query led by `bright` or `brightness`.
func (*BrightnessAnswer) Asks(query string) bool {
	_, ok := brightnessArg(query)
	return ok
}

// brightnessArg is what follows `bright` or `brightness` in query.
func brightnessArg(query string) (string, bool) {
	if arg, ok := typedArg(query, brightnessPrefix); ok {
		return arg, true
	}
	return typedArg(query, brightPrefix)
}

// brightnessLevel is the row of output's level.
type brightnessLevel struct{ output string }

// brightnessTarget is the row setting the focused output to percent.
type brightnessTarget struct{ percent uint8 }

// rangeNote is a row saying a typed value is out of its range.
type rangeNote struct{ says string }

// Query implements Querier.
func (b *BrightnessAnswer) Query(ctx context.Context, query string, publish func([]Entry)) {
	arg, ok := brightnessArg(query)
	if !ok {
		return
	}
	if arg == "" {
		level, err := b.control.Level(ctx, "")
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("launcher: brightness: %v", err)
			}
			return
		}
		publish([]Entry{b.levelEntry(level)})
		return
	}
	if percent, ok := typedPercent(arg); ok {
		title := shelllocale.T("launcher-brightness-set", i18n.Int("percent", int64(percent)))
		publish([]Entry{{ID: "brightness:set", Title: title, Subtitle: shelllocale.T("launcher-brightness-focused"), Icon: iconBrightness, Data: brightnessTarget{percent: percent}}})
		return
	}
	if _, digits := typedUint(strings.TrimSuffix(arg, "%")); digits {
		says := shelllocale.T("launcher-brightness-range")
		publish([]Entry{{ID: "brightness:range", Title: says, Icon: iconBrightness, Data: rangeNote{says: says}}})
	}
}

// levelEntry is an output's level, its slider setting it.
func (b *BrightnessAnswer) levelEntry(level brightnessipc.Level) Entry {
	output := level.Output
	return Entry{
		ID: "brightness:" + output, Title: shelllocale.T("launcher-brightness-level", i18n.Int("percent", int64(math.Round(level.Percent)))),
		Subtitle: output, Icon: iconBrightness, Data: brightnessLevel{output: output},
		Preview: launcher.Preview{Level: &launcher.PreviewLevel{Percent: level.Percent, Set: func(ctx context.Context, percent float64) error {
			c, err := brightnessipc.Absolute(math.Round(percent))
			if err != nil {
				return err
			}
			_, err = b.control.Set(ctx, output, c)
			return err
		}}},
	}
}

// Actions implements Provider.
func (b *BrightnessAnswer) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case brightnessTarget:
		return []Action{{Title: e.Title, Icon: symbolic.Sun, Run: func(ctx context.Context) Outcome {
			c, err := brightnessipc.Absolute(float64(d.percent))
			if err != nil {
				return failed(e.Title, err)
			}
			if _, err := b.control.Set(ctx, "", c); err != nil {
				return failed(e.Title, err)
			}
			return Close{}
		}}}
	case brightnessLevel:
		step := func(titleKey, icon string, delta int32) Action {
			title := shelllocale.T(titleKey)
			return Action{Title: title, Icon: icon, Run: func(ctx context.Context) Outcome {
				_, err := b.control.Set(ctx, d.output, brightnessipc.Relative(delta))
				if errors.Is(err, dbusx.ErrNotFound) || errors.Is(err, dbusx.ErrUnavailable) {
					return Failed{Summary: shelllocale.T("launcher-brightness-gone", i18n.Str("output", d.output)), Err: err}
				}
				if err != nil {
					return failed(title, err)
				}
				return Reload{}
			}}
		}
		return []Action{step("launcher-action-brighter", symbolic.Sun, brightnessStep), step("launcher-action-dimmer", symbolic.SunDim, -brightnessStep)}
	case rangeNote:
		return []Action{noteAction(d.says)}
	}
	return nil
}

// noteAction is a row's one action when it only says something: Enter
// says it in the footer and does nothing else.
func noteAction(says string) Action {
	return Action{Title: says, Run: func(context.Context) Outcome { return Stay{Message: says} }}
}

// KeyboardBacklightLevels offers each keyboard backlight's levels, the
// current one marked, from two typed letters.
type KeyboardBacklightLevels struct{ keyboard KeyboardBacklight }

// Spec implements Provider.
func (*KeyboardBacklightLevels) Spec() Spec { return Spec{Section: SectionCommands, MinQuery: 2} }

// keyboardLevel is a keyboard backlight's level row.
type keyboardLevel struct {
	name string
	raw  uint32
}

// maxKeyboardSteps is the most levels a backlight's rows name one by
// one; one with more is offered in quarters.
const maxKeyboardSteps = 10

// keyboardSteps are the raw levels offered of a backlight reaching top.
func keyboardSteps(top uint32) []uint32 {
	if top <= maxKeyboardSteps {
		out := make([]uint32, 0, top+1)
		for raw := range top + 1 {
			out = append(out, raw)
		}
		return out
	}
	return []uint32{0, top / 4, top / 2, top * 3 / 4, top}
}

// keyboardLevelName is how a level reads: Off, its number when the
// backlight has few, else its percent.
func keyboardLevelName(raw, top uint32) string {
	switch {
	case raw == 0:
		return shelllocale.T("launcher-keyboard-backlight-off")
	case top <= maxKeyboardSteps:
		return strconv.FormatUint(uint64(raw), 10)
	}
	return strconv.FormatUint(uint64(raw)*100/uint64(top), 10) + "%"
}

// Load implements Loader: no rows for a machine without a keyboard
// backlight, or whose backlights cannot be read, which is logged.
func (k *KeyboardBacklightLevels) Load(ctx context.Context, publish func([]Entry)) {
	levels, err := k.keyboard.Levels(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("launcher: keyboard backlight: %v", err)
		}
		return
	}
	var entries []Entry
	for _, lv := range levels {
		if lv.Max == 0 {
			continue
		}
		for _, raw := range keyboardSteps(lv.Max) {
			e := Entry{
				ID: "keyboard-backlight:" + lv.Name + ":" + strconv.FormatUint(uint64(raw), 10), Learn: "keyboard-backlight",
				Title: shelllocale.T("launcher-keyboard-backlight", i18n.Str("level", keyboardLevelName(raw, lv.Max))), Icon: iconKeyboardBacklight,
				Keywords: "keyboard backlight light keys kbd", Data: keyboardLevel{name: lv.Name, raw: raw},
			}
			if len(levels) > 1 {
				e.Subtitle = lv.Name
			}
			if raw == lv.Raw {
				e.Hint = shelllocale.T("launcher-current")
			}
			entries = append(entries, e)
		}
	}
	publish(entries)
}

// Actions implements Provider: set the level, while the backlight is
// still there.
func (k *KeyboardBacklightLevels) Actions(e Entry) []Action {
	d, ok := e.Data.(keyboardLevel)
	if !ok {
		return nil
	}
	return []Action{{Title: e.Title, Icon: symbolic.Keyboard, Run: func(ctx context.Context) Outcome {
		err := k.keyboard.Set(ctx, d.name, d.raw)
		if errors.Is(err, kbdlight.ErrNoBacklight) {
			return Failed{Summary: shelllocale.T("launcher-keyboard-backlight-gone"), Err: err}
		}
		if err != nil {
			return failed(e.Title, err)
		}
		return Close{}
	}}}
}

// NightLightState is the night light as it is now: on or off, and the
// temperature it shows at night.
type NightLightState struct {
	On     bool
	Kelvin uint32
}

// NightLight is the shell's night light and its schedule.
type NightLight interface {
	// State is the night light now, false while it does not run.
	State(ctx context.Context) (NightLightState, bool, error)
	SetOn(ctx context.Context, on bool) error
	// SetTemperature sets the night's temperature, and keeps it.
	SetTemperature(ctx context.Context, kelvin uint32) error
}

// NightLightRows turns the night light on or off, from two typed
// letters, and answers `night 4000k` with that temperature.
type NightLightRows struct {
	light NightLight
	// running is whether the night light ran when the rows were last
	// loaded: only then does `night N` answer.
	running atomic.Bool
}

// NewNightLight offers light; nil offers nothing.
func NewNightLight(light NightLight) *NightLightRows { return &NightLightRows{light: light} }

// Spec implements Provider.
func (*NightLightRows) Spec() Spec { return Spec{Section: SectionCommands, MinQuery: 2} }

func (*NightLightRows) prefixes() []string { return []string{"night"} }

// nightLightSwitch is the row turning the night light on or off.
type nightLightSwitch struct{ on bool }

// nightLightKelvin is the row setting the night's temperature.
type nightLightKelvin struct{ kelvin uint32 }

// Load implements Loader: one row turning the night light on or off,
// none while it does not run.
func (n *NightLightRows) Load(ctx context.Context, publish func([]Entry)) {
	if n.light == nil {
		return
	}
	st, running, err := n.light.State(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("launcher: night light: %v", err)
		}
		return
	}
	n.running.Store(running)
	if !running {
		return
	}
	titleKey, icon := "launcher-nightlight-on", iconNightLight
	if st.On {
		titleKey, icon = "launcher-nightlight-off", iconBrightness
	}
	publish([]Entry{{
		ID: "nightlight", Learn: "nightlight", Title: shelllocale.T(titleKey), Icon: icon,
		Subtitle: shelllocale.T("launcher-nightlight-temperature", i18n.Int("kelvin", int64(st.Kelvin))),
		Keywords: "night light nightlight blue light filter warm screen color temperature", Data: nightLightSwitch{on: !st.On},
	}})
}

// nightLightKelvinOf is text as a temperature, `4000k` or `4000`.
func nightLightKelvinOf(text string) (uint32, bool) {
	if len(text) > len(nightLightKelvinK) && strings.EqualFold(text[len(text)-len(nightLightKelvinK):], nightLightKelvinK) {
		text = strings.TrimSpace(text[:len(text)-len(nightLightKelvinK)])
	}
	return typedUint(text)
}

// Answer implements Answerer: `night N` while the night light runs,
// saying so when N is out of its range. It allocates nothing for any
// other query.
func (n *NightLightRows) Answer(query string) []Entry {
	if n.light == nil || !n.running.Load() {
		return nil
	}
	arg, ok := typedArg(query, nightLightPrefix)
	if !ok {
		return nil
	}
	kelvin, ok := nightLightKelvinOf(arg)
	if !ok {
		return nil
	}
	if nightlightipc.CheckTemp(kelvin) != nil {
		says := shelllocale.T("launcher-nightlight-range", i18n.Int("lowest", nightlightipc.MinTemp), i18n.Int("highest", nightlightipc.MaxTemp))
		return []Entry{{ID: "nightlight:range", Title: says, Icon: iconNightLight, Data: rangeNote{says: says}}}
	}
	return []Entry{{
		ID: "nightlight:kelvin", Title: shelllocale.T("launcher-nightlight-set", i18n.Int("kelvin", int64(kelvin))), Icon: iconNightLight,
		Data: nightLightKelvin{kelvin: kelvin},
	}}
}

// errNightLightGone is a night light that stopped since it was listed.
var errNightLightGone = errors.New("the night light no longer runs")

// Actions implements Provider: switch, or set the temperature and turn
// it on, while the night light still runs.
func (n *NightLightRows) Actions(e Entry) []Action {
	var do func(ctx context.Context, st NightLightState) error
	switch d := e.Data.(type) {
	case nightLightSwitch:
		do = func(ctx context.Context, _ NightLightState) error { return n.light.SetOn(ctx, d.on) }
	case nightLightKelvin:
		do = func(ctx context.Context, st NightLightState) error {
			if err := n.light.SetTemperature(ctx, d.kelvin); err != nil {
				return err
			}
			if st.On {
				return nil
			}
			return n.light.SetOn(ctx, true)
		}
	case rangeNote:
		return []Action{noteAction(d.says)}
	default:
		return nil
	}
	return []Action{{Title: e.Title, Icon: symbolic.Sunset, Run: func(ctx context.Context) Outcome {
		st, running, err := n.light.State(ctx)
		if err != nil {
			return failed(e.Title, err)
		}
		if !running {
			return Failed{Summary: shelllocale.T("launcher-nightlight-gone"), Err: errNightLightGone}
		}
		if err := do(ctx, st); err != nil {
			return failed(e.Title, err)
		}
		return Close{}
	}}}
}
