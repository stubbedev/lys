package bar

import (
	"context"
	"log"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/service/rfkill"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/recorder"
)

// dndSwitch is the notifications' do-not-disturb.
type dndSwitch interface {
	DND() bool
	SetDND(on bool)
}

// wifiSwitch is the Wi-Fi radio.
type wifiSwitch interface {
	Enabled(ctx context.Context) (bool, error)
	SetEnabled(ctx context.Context, on bool) error
}

// airplaneSwitch is the kernel's kill switches.
type airplaneSwitch interface {
	Read(ctx context.Context) (rfkill.Snapshot, error)
	SetAirplane(ctx context.Context, on bool) error
}

// recorderSwitch is the screen recorder and its instant replay.
type recorderSwitch interface {
	Snapshot() recorder.Change
	Start()
	StartWith(extras recorder.Extras)
	Stop()
	SaveReplay() (string, error)
}

// controlSources are the services the search panel's controls drive; a
// nil one offers no rows.
type controlSources struct {
	dnd        dndSwitch
	wifi       wifiSwitch
	bluetooth  bluetooth.Source
	airplane   airplaneSwitch
	audio      pulse.Source
	media      mpris.Source
	screenshot func(mode config.ScreenshotMode, target string)
	readScreen func(kind config.ScreenReading)
	recorder   recorderSwitch
	// recording is the recorder's configuration: what a recording
	// records without being asked.
	recording config.RecorderConfig
	pickColor func()
	// wallpaper opens the wallpaper picker; nil without one.
	wallpaper func()
}

// controlSourcesOf picks the sources out of the running shell.
func controlSourcesOf(ctx ModuleContext) controlSources {
	s := controlSources{
		bluetooth: ctx.Bluetooth, audio: ctx.Pulse, media: ctx.Media,
		screenshot: ctx.Screenshot, pickColor: ctx.PickColor,
		readScreen: ctx.ReadScreen,
	}
	if ctx.Notifications != nil {
		s.dnd = ctx.Notifications
	}
	if ctx.Networking != nil && ctx.Networking.Wifi != nil {
		s.wifi = ctx.Networking.Wifi
	}
	if ctx.Recorder != nil {
		s.recorder = ctx.Recorder
	}
	if ctx.Config != nil {
		s.recording = ctx.Config.Recorder
	}
	return s
}

// noErr adapts a call that cannot fail.
func noErr(fn func()) search.RunNow {
	return func(context.Context) error {
		fn()
		return nil
	}
}

// toggleFace is how a quick toggle says what choosing it does: the
// message and icon of turning it on, and of turning it off.
type toggleFace struct {
	onKey, onIcon, offKey, offIcon string
}

// title is the toggle's title and icon while on is its state.
func (f toggleFace) title(on bool) (string, string) {
	if on {
		return i18n.T(f.offKey), f.offIcon
	}
	return i18n.T(f.onKey), f.onIcon
}

// toggles are the quick toggles, each saying what choosing it does now.
func (s controlSources) toggles(ctx context.Context) []search.Control {
	var out []search.Control
	if s.wallpaper != nil {
		out = append(out, search.Control{
			ID: "wallpaper", Title: i18n.T("launcher-control-wallpaper"), Keywords: "wallpaper background desktop picture theme", Icon: "ld-image-symbolic",
			Effect: search.RunOnceClosed(s.wallpaper),
		})
	}
	if s.dnd != nil {
		on := s.dnd.DND()
		title, icon := toggleFace{onKey: "launcher-control-dnd-on", onIcon: "ld-bell-off-symbolic", offKey: "launcher-control-dnd-off", offIcon: "ld-bell-symbolic"}.title(on)
		out = append(out, search.Control{
			ID: "dnd", Title: title, Keywords: "dnd notifications silence quiet focus mute", Icon: icon,
			Effect: noErr(func() { s.dnd.SetDND(!on) }),
		})
	}
	if s.wifi != nil {
		on, err := s.wifi.Enabled(ctx)
		if err != nil {
			log.Printf("launcher: reading the Wi-Fi state: %v", err)
		} else {
			title, icon := toggleFace{onKey: "launcher-control-wifi-on", onIcon: "ld-wifi-symbolic", offKey: "launcher-control-wifi-off", offIcon: "ld-wifi-off-symbolic"}.title(on)
			out = append(out, search.Control{
				ID: "wifi", Title: title, Keywords: "wifi wireless network internet", Icon: icon,
				Effect: search.RunNow(func(ctx context.Context) error { return s.wifi.SetEnabled(ctx, !on) }),
			})
		}
	}
	if s.bluetooth != nil {
		if st := s.bluetooth.State(); st.Available {
			title, icon := toggleFace{onKey: "launcher-control-bluetooth-on", onIcon: "ld-bluetooth-symbolic", offKey: "launcher-control-bluetooth-off", offIcon: "ld-bluetooth-off-symbolic"}.title(st.Enabled)
			change := s.bluetooth.Enable
			if st.Enabled {
				change = s.bluetooth.Disable
			}
			out = append(out, search.Control{
				ID: "bluetooth", Title: title, Keywords: "bluetooth wireless headset", Icon: icon, Effect: search.RunNow(change),
			})
		}
	}
	out = append(out, s.airplaneToggle(ctx)...)
	return append(out, s.audioOutputs(ctx)...)
}

// airplaneToggle is Airplane Mode, while there is a transmitter to block.
func (s controlSources) airplaneToggle(ctx context.Context) []search.Control {
	if s.airplane == nil {
		return nil
	}
	snap, err := s.airplane.Read(ctx)
	if err != nil {
		log.Printf("launcher: reading the kill switches: %v", err)
		return nil
	}
	if !snap.Available() {
		return nil
	}
	on := snap.Airplane()
	title, icon := toggleFace{onKey: "launcher-control-airplane-on", onIcon: "ld-plane-symbolic", offKey: "launcher-control-airplane-off", offIcon: "ld-plane-symbolic"}.title(on)
	return []search.Control{{
		ID: "airplane", Title: title, Keywords: "airplane flight mode radios offline rfkill", Icon: icon,
		Effect: search.RunNow(func(ctx context.Context) error { return s.airplane.SetAirplane(ctx, !on) }),
	}}
}

// audioOutputs offers every pickable output but the one in use.
func (s controlSources) audioOutputs(ctx context.Context) []search.Control {
	if s.audio == nil {
		return nil
	}
	current, err := s.audio.DefaultSink(ctx)
	currentKnown := err == nil
	var out []search.Control
	for _, d := range s.audio.OutputDevices() {
		if currentKnown && d.Key == current.Key || !d.Pickable(false) {
			continue
		}
		name := d.Description
		if name == "" {
			name = d.Name
		}
		key := d.Key
		out = append(out, search.Control{
			ID: "audio-output:" + d.Name, Title: i18n.T("launcher-control-audio", i18n.Str("device", name)),
			Subtitle: i18n.T("launcher-control-audio-subtitle"), Keywords: "sound speaker headphones output device",
			Icon: "ld-volume-2-symbolic", Effect: search.RunNow(func(ctx context.Context) error { return s.audio.SetDefault(ctx, key) }),
		})
	}
	return out
}

// recorderControls stop the recording running, or start one, with the
// microphone or the webcam the configuration leaves off; and save the
// instant replay while it is armed.
func (s controlSources) recorderControls() []search.Control {
	snap := s.recorder.Snapshot()
	var out []search.Control
	if snap.Active {
		out = append(out, search.Control{
			ID: "record", Title: i18n.T("launcher-control-record-stop"), Keywords: "screen capture video", Icon: "ld-square-symbolic",
			Effect: noErr(s.recorder.Stop),
		})
	} else {
		out = append(out, search.Control{
			ID: "record", Title: i18n.T("launcher-control-record-start"), Keywords: "screen capture video", Icon: "ld-video-symbolic",
			Effect: search.RunOnceClosed(s.recorder.Start),
		})
		with := func(id, titleKey, keywords, icon string, extras recorder.Extras) search.Control {
			return search.Control{
				ID: id, Title: i18n.T(titleKey), Keywords: "screen capture video " + keywords, Icon: icon,
				Effect: search.RunOnceClosed(func() { s.recorder.StartWith(extras) }),
			}
		}
		if !s.recording.Microphone {
			out = append(out, with("record-microphone", "launcher-control-record-microphone", "microphone mic voice audio narrate", "ld-mic-symbolic", recorder.Extras{Microphone: true}))
		}
		if !s.recording.WebcamEnabled {
			out = append(out, with("record-webcam", "launcher-control-record-webcam", "webcam camera face", "ld-webcam-symbolic", recorder.Extras{Webcam: true}))
		}
	}
	if snap.Replay == recorder.ReplayArmed {
		out = append(out, search.Control{
			ID: "replay-save", Title: i18n.T("launcher-control-replay-save"), Keywords: "instant replay clip save capture video", Icon: "ld-history-symbolic",
			Effect: search.RunNow(func(context.Context) error {
				_, err := s.recorder.SaveReplay()
				return err
			}),
		})
	}
	return out
}

// mediaControls drive the active player; with none, or one that
// refuses control, there is nothing to drive and no rows.
func (s controlSources) mediaControls(context.Context) []search.Control {
	if s.media == nil {
		return nil
	}
	player, ok := s.media.Active()
	if !ok {
		return nil
	}
	controls := mediaControlsOf(player)
	subtitle := player.Identity
	if player.Title != "" {
		subtitle = player.Title
		if player.Artist != "" {
			subtitle += " · " + player.Artist
		}
	}
	bus := player.BusName
	row := func(id, titleKey, keywords, icon string, do func(context.Context, string) error) search.Control {
		return search.Control{
			ID: "media-" + id, Title: i18n.T(titleKey), Subtitle: subtitle, Keywords: "media music song " + keywords, Icon: icon,
			Effect: search.RunNow(func(ctx context.Context) error { return do(ctx, bus) }),
		}
	}
	var out []search.Control
	if controls.playPause {
		titleKey, icon := "launcher-control-play", "ld-play-symbolic"
		if player.State == mpris.StatePlaying {
			titleKey, icon = "launcher-control-pause", "ld-pause-symbolic"
		}
		out = append(out, row("play-pause", titleKey, "play pause resume", icon, s.media.PlayPause))
	}
	if controls.next {
		out = append(out, row("next", "launcher-control-next", "skip forward", "ld-skip-forward-symbolic", s.media.Next))
	}
	if controls.previous {
		out = append(out, row("previous", "launcher-control-previous", "back", "ld-skip-back-symbolic", s.media.Previous))
	}
	return out
}

// captureControls start what looks at the screen once the panel has left
// it.
func (s controlSources) captureControls(context.Context) []search.Control {
	var out []search.Control
	if s.screenshot != nil {
		shot := func(id, titleKey, icon string, mode config.ScreenshotMode) search.Control {
			return search.Control{
				ID: "screenshot-" + id, Title: i18n.T(titleKey), Keywords: "capture screen grab print", Icon: icon,
				Effect: search.RunOnceClosed(func() { s.screenshot(mode, "") }),
			}
		}
		out = append(out,
			shot("region", "launcher-control-screenshot-region", "ld-camera-symbolic", config.ScreenshotRegion),
			shot("output", "launcher-control-screenshot-output", "ld-monitor-symbolic", config.ScreenshotOutput),
			shot("window", "launcher-control-screenshot-window", "ld-app-window-symbolic", config.ScreenshotWindow),
		)
	}
	if s.readScreen != nil {
		out = append(out, search.Control{
			ID: "screenshot-text", Title: i18n.T("launcher-control-screenshot-text"), Keywords: "ocr copy text recognize capture screen", Icon: "ld-scan-text-symbolic",
			Effect: search.RunOnceClosed(func() { s.readScreen(config.ScreenReadText) }),
		}, search.Control{
			ID: "screenshot-qr", Title: i18n.T("launcher-control-screenshot-qr"), Keywords: "qr code scan barcode capture screen", Icon: "ld-scan-qr-code-symbolic",
			Effect: search.RunOnceClosed(func() { s.readScreen(config.ScreenReadQR) }),
		})
	}
	if s.recorder != nil {
		out = append(out, s.recorderControls()...)
	}
	if s.pickColor != nil {
		out = append(out, search.Control{
			ID: "pick-color", Title: i18n.T("launcher-control-pick-color"), Keywords: "eyedropper hex rgb", Icon: "ld-palette-symbolic",
			Effect: search.RunOnceClosed(s.pickColor),
		})
	}
	return out
}
