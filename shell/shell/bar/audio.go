package bar

import (
	"context"
	"errors"
	"math"
	"strconv"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/ui/widget"
)

// volumePercent is the level the module displays: the channel average
// as a percentage, rounded.
func volumePercent(dev pulse.Device) float64 {
	return math.Round(dev.Volume.AveragePercentage())
}

// presentDevice is the device a default read found, nil when there is
// no default device; any other failure is the read's error.
func presentDevice(dev pulse.Device, err error) (*pulse.Device, error) {
	switch {
	case err == nil:
		return &dev, nil
	case errors.Is(err, pulse.ErrNoDefaultDevice):
		return nil, nil
	}
	return nil, err
}

// levelVars are a device's format values, the speaker's or the
// microphone's: its percent.
func levelVars(dev pulse.Device) map[string]any { return percentVars(volumePercent(dev)) }

// levelDescription is a device's level as its tooltip reads it: the
// percentage, marked muted while it is.
func levelDescription(dev pulse.Device) string {
	level := strconv.Itoa(int(volumePercent(dev))) + "%"
	if dev.Muted {
		return shelllocale.T("bar-audio-muted", i18n.Str("level", level))
	}
	return level
}

// audioFace is what the button shows for the default output, if any.
type audioFace struct {
	visible     bool
	icon        config.IconChoice
	label       string
	level       float64
	description string
}

// audioFaceOf is the face cfg gives the default output; the module shows
// only while there is one.
func audioFaceOf(cfg config.AudioConfig, speaker *pulse.Device) audioFace {
	if speaker == nil {
		return audioFace{}
	}
	return audioFace{
		visible:     true,
		icon:        speakerIcon(cfg, *speaker),
		label:       jinja.RenderOr(cfg.Format, levelVars(*speaker)),
		level:       volumePercent(*speaker),
		description: levelDescription(*speaker),
	}
}

// speakerIcon picks the speaker icon: the muted icon wins, then the
// level list spans 1..100 across icons 0..n-1 (0% takes the first),
// over the rounded average.
func speakerIcon(cfg config.AudioConfig, dev pulse.Device) config.IconChoice {
	return cfg.SpeakerIcon(int(volumePercent(dev)), dev.Muted)
}

// audioModule is the audio module: the speaker's level and mute,
// refreshed on audio changes.
type audioModule struct {
	gate   firstRead
	ctx    ModuleContext
	source pulse.Source
	btn    *barButton
	icon   *widget.Icon
	chrome moduleChrome
	face   audioFace
	// applied is false until the first read shows.
	applied bool
}

func newAudio(ctx ModuleContext) (Module, error) {
	if ctx.Pulse == nil {
		return nil, errors.New("audio: no audio source available")
	}
	m := newAudioModule(ctx, ctx.Pulse)
	followReads(ctx, "audio", &m.gate, readFollow[*pulse.Device]{subscribe: infallibleStop(ctx.Pulse.Subscribe), read: m.read, apply: m.apply})
	return m, nil
}

// newAudioModule builds the button around source, before any read.
func newAudioModule(ctx ModuleContext, source pulse.Source) *audioModule {
	m := &audioModule{ctx: ctx, source: source}
	m.icon = barview.ChoiceIcon(ctx.Config.Audio.Icon().IconChoice, barview.IconPx)
	m.btn = newBarButton(ctx, m.icon, "")
	return m
}

func (m *audioModule) read(ctx context.Context) (*pulse.Device, error) {
	out, err := m.source.DefaultSink(ctx)
	return presentDevice(out.Device, err)
}

// apply shows one read of the default output.
func (m *audioModule) apply(speaker *pulse.Device) {
	cfg := m.ctx.Config.Audio
	f := audioFaceOf(cfg, speaker)
	m.face, m.applied = f, true
	if f.visible {
		barview.ShowIcon(m.icon, f.icon)
		m.btn.ApplyThresholds(f.level, cfg.Thresholds)
	} else {
		m.btn.SetThresholds(config.ThresholdColors{})
	}
	m.btn.SetLabel(f.label)
	m.btn.SetDescription(f.description)
	m.showChrome()
}

func (m *audioModule) showChrome() {
	if m.chrome != nil {
		m.chrome.SetVisible(m.applied && m.face.visible)
	}
}

func (m *audioModule) setChrome(c moduleChrome) {
	m.chrome = c
	m.showChrome()
}

func (m *audioModule) Root() widget.Widget { return m.btn }

func (m *audioModule) button() *barButton { return m.btn }
