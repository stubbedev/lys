package bar

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/shell/service/privacy"
	"github.com/stubbedev/lys/shell/service/screenshare"
	"github.com/stubbedev/lys/ui/widget"
)

func TestTheMicrophoneFaceShowsTheInputsLevelAndMute(t *testing.T) {
	cfg := config.DefaultsMicrophone()
	f := microphoneFaceOf(cfg, microphoneRead{mic: device(80, false)})
	if !f.visible || !f.micShown || f.micIcon != cfg.MicIcon(false) || f.micCapturing || f.label != "80%" || f.description != "80%" {
		t.Errorf("live microphone: %+v, want its icon and its own level", f)
	}

	f = microphoneFaceOf(cfg, microphoneRead{mic: device(80, true)})
	if !f.micShown || f.micIcon != cfg.MicIcon(true) || f.label != "80%" {
		t.Errorf("muted microphone: %+v, want the muted icon", f)
	}
	if want := shelllocale.T("bar-audio-muted", i18n.Str("level", "80%")); f.description != want {
		t.Errorf("muted description %q, want %q", f.description, want)
	}

	cfg.Format = "Mic {{ percent }}"
	if f := microphoneFaceOf(cfg, microphoneRead{mic: device(33, false)}); f.label != "Mic 33" {
		t.Errorf("label %q, want the format over the input's level", f.label)
	}
	if f := microphoneFaceOf(cfg, microphoneRead{}); f.visible || f.micShown || f.label != "" || f.description != "" {
		t.Errorf("no microphone and nothing capturing: %+v, want it hidden", f)
	}
	cfg.IconShow = false
	if f := microphoneFaceOf(cfg, microphoneRead{mic: device(80, false), capture: captureState{mics: []privacy.MicUser{{Name: "Firefox"}}}}); f.micShown || !f.visible {
		t.Errorf("icon-show off: %+v, want the module without its microphone icon", f)
	}
}

func TestHideWhenIdleShowsTheMicrophoneOnlyWhileSomethingCaptures(t *testing.T) {
	cfg := config.DefaultsMicrophone()
	cfg.HideWhenIdle = true
	mic := device(80, false)
	if f := microphoneFaceOf(cfg, microphoneRead{mic: mic}); f.visible || f.micShown {
		t.Errorf("hide-when-idle with nothing capturing: %+v, want the module hidden", f)
	}
	if f := microphoneFaceOf(cfg, microphoneRead{mic: mic, capture: captureState{mics: []privacy.MicUser{{Name: "Firefox"}}}}); !f.visible || !f.micShown || !f.micCapturing {
		t.Errorf("hide-when-idle while an app records: %+v, want the lit microphone", f)
	}
	if f := microphoneFaceOf(cfg, microphoneRead{mic: mic, capture: captureState{cameras: []privacy.CameraUser{{PID: 7}}}}); !f.visible || f.micShown || !f.cameraShown {
		t.Errorf("hide-when-idle while a camera is in use: %+v, want the camera alone", f)
	}

	cfg.HideWhenIdle = false
	if f := microphoneFaceOf(cfg, microphoneRead{mic: mic}); !f.visible || !f.micShown || f.micCapturing {
		t.Errorf("shown while idle: %+v, want the microphone unlit", f)
	}
}

func TestTheCaptureIndicatorLightsForEachCapture(t *testing.T) {
	cfg := config.DefaultsMicrophone()
	cfg.HideWhenIdle = true
	for _, tc := range []struct {
		name                string
		capture             captureState
		mic, camera, screen bool
		detail              string
	}{
		{"idle", captureState{}, false, false, false, ""},
		{"microphone", captureState{mics: []privacy.MicUser{{Name: "Firefox"}}}, true, false, false, "bar-microphone-capture-mic"},
		{"camera", captureState{cameras: []privacy.CameraUser{{PID: 7, Name: "zoom"}}}, false, true, false, "bar-microphone-capture-camera"},
		{"screen", captureState{shares: []screenshare.Share{chromeShare}}, false, false, true, "bar-microphone-capture-screen"},
	} {
		f := microphoneFaceOf(cfg, microphoneRead{mic: device(80, false), capture: tc.capture})
		if f.micCapturing != tc.mic || f.micShown != tc.mic || f.cameraShown != tc.camera || f.screenShown != tc.screen {
			t.Errorf("%s: %+v", tc.name, f)
		}
		hasDetail := tc.detail != "" && strings.Contains(f.description, shelllocale.T(tc.detail))
		if (tc.detail != "") != hasDetail || (tc.detail == "" && f.description != "80%") {
			t.Errorf("%s: description %q", tc.name, f.description)
		}
	}
	if f := microphoneFaceOf(cfg, microphoneRead{capture: captureState{cameras: []privacy.CameraUser{{PID: 7}}}}); !f.visible || !f.cameraShown || f.description != shelllocale.T("bar-microphone-capture-camera") {
		t.Errorf("a camera in use without a microphone: %+v, want the indicator shown", f)
	}
}

func lit(icon *widget.Icon) bool { return icon.Visible() && icon.HasClass("capturing") }

// newMicrophoneOnHeadlessLoop mounts the module with its chrome.
func newMicrophoneOnHeadlessLoop(t *testing.T, ctx ModuleContext) (*microphoneModule, *widget.Box) {
	t.Helper()
	mod, err := createOnHeadlessLoop(config.ModuleMicrophone, ctx)
	if err != nil {
		t.Fatal(err)
	}
	m := mod.(*microphoneModule)
	chrome := widget.NewBox(widget.Row, 0, 0)
	onHeadlessLoop(m.ctx.loop, func() bool { m.setChrome(chrome); return true })
	return m, chrome
}

func TestTheMicrophoneModuleFollowsTheServerAndWhatCaptures(t *testing.T) {
	ctx, srv, cams, shares := captureFixture(t)
	cfg := ctx.Config.Microphone
	m, chrome := newMicrophoneOnHeadlessLoop(t, ctx)
	waitHeadless(t, m.ctx.loop, "the microphone", func() bool {
		return chrome.Visible() && m.btn.Label().Text() == "100%" && m.mic.Visible() && m.mic.Name() == cfg.MicIcon(false).Name && m.face.micIcon == cfg.MicIcon(false)
	})
	if onHeadlessLoop(m.ctx.loop, func() bool { return lit(m.mic) || m.camera.Visible() || m.screen.Visible() }) {
		t.Fatal("the capture indicator lights with nothing capturing")
	}

	srv.PutSourceOutput(recording(41, 3, identity.Name, os.Getpid()))
	srv.PutSourceOutput(recording(40, 2, "OBS", 4242))
	srv.PutSourceOutput(recording(42, 3, "Firefox", 4343))
	waitHeadless(t, m.ctx.loop, "the microphone lit", func() bool { return lit(m.mic) && strings.Contains(m.mic.InlineStyle(), cfg.CaptureColor.ToCSS()) })
	srv.RemoveSourceOutput(42)
	waitHeadless(t, m.ctx.loop, "the microphone out again", func() bool { return !lit(m.mic) && m.mic.InlineStyle() == "" })
	if onHeadlessLoop(m.ctx.loop, func() bool { return lit(m.mic) }) {
		t.Error("a monitor recording or lys-shell's own recorder lights the microphone")
	}

	cams.set(privacy.CameraUser{PID: 777, Name: "zoom", Device: "/dev/video0"})
	waitHeadless(t, m.ctx.loop, "the camera lit", func() bool { return m.camera.Visible() && !m.screen.Visible() && !lit(m.mic) })
	cams.set()
	shares.set(chromeShare)
	waitHeadless(t, m.ctx.loop, "the screen lit", func() bool { return m.screen.Visible() && !m.camera.Visible() })
	shares.set()
	waitHeadless(t, m.ctx.loop, "the indicator off", func() bool { return !m.screen.Visible() && !m.camera.Visible() && !lit(m.mic) })

	if err := applyAudioBuiltin(context.Background(), ctx.Pulse, audioBuiltin{target: audioSpeaker}); err != nil {
		t.Fatal(err)
	}
	if err := applyAudioBuiltin(context.Background(), ctx.Pulse, audioBuiltin{target: audioMic}); err != nil {
		t.Fatal(err)
	}
	waitHeadless(t, m.ctx.loop, "the microphone muted", func() bool {
		return m.face.micIcon == cfg.MicIcon(true) && m.mic.Name() == cfg.MicIcon(true).Name && m.mic.Err() == nil &&
			m.face.description == shelllocale.T("bar-audio-muted", i18n.Str("level", "100%"))
	})

	srv.RemoveSink(1)
	waitHeadless(t, m.ctx.loop, "the microphone after the speaker left", func() bool { return chrome.Visible() && m.btn.Label().Text() == "100%" })
	srv.RemoveSource(3)
	waitHeadless(t, ctx.loop, "the module hidden without a microphone", func() bool { return !chrome.Visible() })
}

func TestTheMicrophoneModuleNeedsItsSourceAndHidesOnAFailedRead(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	if _, err := createOnHeadlessLoop(config.ModuleMicrophone, ctx); err == nil || !strings.Contains(err.Error(), "microphone: no audio source") {
		t.Fatalf("no audio source: %v, want an error", err)
	}
	buf := logtest.Capture(t)
	ctx.Pulse = &fakePulseSource{err: errors.New("broken pipe"), ticks: make(chan struct{})}
	_, chrome := newMicrophoneOnHeadlessLoop(t, ctx)
	if onHeadlessLoop(ctx.loop, chrome.Visible) {
		t.Error("shown after a failed read")
	}
	if got := onHeadlessLoop(ctx.loop, buf.String); !strings.Contains(got, "microphone: first read: ") || !strings.Contains(got, "broken pipe") {
		t.Errorf("log = %q, want the failure with its module", got)
	}
}
