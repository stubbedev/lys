package bar

import (
	"context"
	"errors"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/ui/widget"
)

// microphoneRead is one read of what the microphone module shows: the
// default input (nil without one) and what captures the user.
type microphoneRead struct {
	mic     *pulse.Device
	capture captureState
}

// microphoneFace is what the button shows for one read.
type microphoneFace struct {
	visible  bool
	micIcon  config.IconChoice
	micShown bool
	// micCapturing lights the microphone icon: an app records it.
	micCapturing bool
	cameraShown  bool
	screenShown  bool
	label        string
	description  string
}

// microphoneFaceOf is the face cfg gives r. The module shows while there
// is a microphone, unless hide-when-idle keeps it for captures, and
// while anything captures.
func microphoneFaceOf(cfg config.MicrophoneConfig, r microphoneRead) microphoneFace {
	f := microphoneFace{
		micCapturing: len(r.capture.mics) > 0,
		cameraShown:  len(r.capture.cameras) > 0,
		screenShown:  len(r.capture.shares) > 0,
	}
	resting := r.mic != nil && !cfg.HideWhenIdle
	f.micShown = cfg.IconShow && (f.micCapturing || resting)
	f.visible = resting || !r.capture.idle()
	f.micIcon = cfg.MicIcon(r.mic != nil && r.mic.Muted)
	var state []string
	if r.mic != nil {
		f.label = jinja.RenderOr(cfg.Format, levelVars(*r.mic))
		state = append(state, levelDescription(*r.mic))
	}
	for _, c := range []struct {
		on  bool
		key string
	}{{f.micCapturing, "bar-microphone-capture-mic"}, {f.cameraShown, "bar-microphone-capture-camera"}, {f.screenShown, "bar-microphone-capture-screen"}} {
		if c.on {
			state = append(state, shelllocale.T(c.key))
		}
	}
	f.description = strings.Join(state, ", ")
	return f
}

// microphoneModule is the microphone module: the microphone's level and
// mute and the capture indicator, refreshed on audio, camera and
// screen-share changes.
type microphoneModule struct {
	gate   firstRead
	ctx    ModuleContext
	source pulse.Source
	btn    *barButton

	mic, camera, screen *widget.Icon
	chrome              moduleChrome
	face                microphoneFace
	// applied is false until the first read shows.
	applied bool
}

func newMicrophone(ctx ModuleContext) (Module, error) {
	if ctx.Pulse == nil {
		return nil, errors.New("microphone: no audio source available")
	}
	m := newMicrophoneModule(ctx, ctx.Pulse)
	reads := followReads(ctx, "microphone", &m.gate, readFollow[microphoneRead]{subscribe: infallibleStop(ctx.Pulse.Subscribe), read: m.read, apply: m.apply})
	for _, feed := range captureFeeds(ctx) {
		ticks, stop := feed()
		reads.on(ticks, stop)
	}
	return m, nil
}

// newMicrophoneModule builds the button around source, before any read.
func newMicrophoneModule(ctx ModuleContext, source pulse.Source) *microphoneModule {
	cfg := ctx.Config.Microphone
	m := &microphoneModule{ctx: ctx, source: source}
	icons := widget.NewBox(widget.Row, 2, 0)
	icons.AddClass("microphone-icons")
	capture := captureStyle(cfg)
	for _, slot := range []struct {
		icon  **widget.Icon
		face  config.IconChoice
		class string
		style string
	}{
		{&m.mic, cfg.MicIcon(false), "microphone-mic", ""},
		{&m.camera, config.IconChoice{Name: cfg.CaptureCameraIcon}, "microphone-capture-camera", capture},
		{&m.screen, config.IconChoice{Name: cfg.CaptureScreenIcon}, "microphone-capture-screen", capture},
	} {
		icon := barview.ChoiceIcon(slot.face, barview.IconPx)
		icon.AddClass("bar-button-icon", slot.class)
		icon.SetInlineStyle(slot.style)
		icon.SetVisible(false)
		icons.Append(icon, false)
		*slot.icon = icon
	}
	m.btn = newBarButtonAround(ctx, icons)
	return m
}

// captureStyle colors an icon of the capture indicator.
func captureStyle(cfg config.MicrophoneConfig) string {
	return "color: " + cfg.CaptureColor.ToCSS() + ";"
}

func (m *microphoneModule) read(ctx context.Context) (microphoneRead, error) {
	in, err := m.source.DefaultSource(ctx)
	mic, err := presentDevice(in.Device, err)
	if err != nil {
		return microphoneRead{}, err
	}
	return microphoneRead{mic: mic, capture: readCapture(m.ctx)}, nil
}

// apply shows one read.
func (m *microphoneModule) apply(r microphoneRead) {
	cfg := m.ctx.Config.Microphone
	f := microphoneFaceOf(cfg, r)
	m.face, m.applied = f, true
	m.mic.SetVisible(f.micShown)
	barview.ShowIcon(m.mic, f.micIcon)
	if f.micCapturing {
		m.mic.AddClass("capturing")
		m.mic.SetInlineStyle(captureStyle(cfg))
	} else {
		m.mic.RemoveClass("capturing")
		m.mic.SetInlineStyle("")
	}
	m.camera.SetVisible(f.cameraShown)
	m.screen.SetVisible(f.screenShown)
	m.btn.SetLabel(f.label)
	m.btn.SetDescription(f.description)
	m.showChrome()
}

func (m *microphoneModule) showChrome() {
	if m.chrome != nil {
		m.chrome.SetVisible(m.applied && m.face.visible)
	}
}

func (m *microphoneModule) setChrome(c moduleChrome) {
	m.chrome = c
	m.showChrome()
}

func (m *microphoneModule) Root() widget.Widget { return m.btn }

func (m *microphoneModule) button() *barButton { return m.btn }
