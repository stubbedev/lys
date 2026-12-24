package search

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// Mixer is the sound server as the audio rows read and drive it
// (pulse.Source): its snapshots, which cost no request to read, and the
// changes it makes.
type Mixer interface {
	DefaultSink(ctx context.Context) (pulse.OutputDevice, error)
	DefaultSource(ctx context.Context) (pulse.InputDevice, error)
	InputDevices() []pulse.InputDevice
	PlaybackStreams() []pulse.AudioStream
	SetDefault(ctx context.Context, key pulse.DeviceKey) error
	SetVolume(ctx context.Context, percent float64) error
	SetMuted(ctx context.Context, muted bool) error
	SetSourceMuted(ctx context.Context, muted bool) error
	SetStreamVolume(ctx context.Context, key pulse.StreamKey, v pulse.Volume) error
	SetStreamMute(ctx context.Context, key pulse.StreamKey, muted bool) error
}

// The icons of the audio rows.
const (
	iconMicrophone    = symbolic.Mic
	iconMicrophoneOff = symbolic.MicOff
	iconVolume        = symbolic.Volume2
	iconVolumeOff     = symbolic.VolumeX
	iconLouder        = symbolic.Volume2
	iconQuieter       = symbolic.Volume1
)

// streamStep is how far Louder and Quieter move an app's volume, in
// percent.
const streamStep = 10

// Audio offers the microphones to switch to, the microphone's mute and
// each playing app's volume and mute, from the sound server's
// snapshots.
type Audio struct{ mixer Mixer }

// NewAudio reads mixer.
func NewAudio(mixer Mixer) *Audio { return &Audio{mixer: mixer} }

// Spec implements Provider.
func (*Audio) Spec() Spec { return Spec{Section: SectionAudio, MinQuery: 2} }

// Immediate implements Immediate: the snapshots are in memory.
func (*Audio) Immediate() {}

// The audio rows' data.
type (
	// inputRow is a microphone to switch to.
	inputRow struct {
		name string
		key  pulse.DeviceKey
	}
	// microphoneMute mutes or unmutes the microphone in use.
	microphoneMute struct{ muted bool }
	// appVolume is a playing app's stream.
	appVolume struct{ stream pulse.AudioStream }
)

// Load implements Loader.
func (a *Audio) Load(ctx context.Context, publish func([]Entry)) {
	current, err := a.mixer.DefaultSource(ctx)
	hasCurrent := err == nil
	inputs := a.mixer.InputDevices()
	streams := a.mixer.PlaybackStreams()
	entries := make([]Entry, 0, len(inputs)+len(streams)+1)
	if hasCurrent {
		entries = append(entries, microphoneMuteEntry(current))
	}
	for _, d := range inputs {
		if d.IsMonitor() || !d.Pickable(false) || hasCurrent && d.Key == current.Key {
			continue
		}
		key := "audio-input:" + d.Name
		entries = append(entries, Entry{
			ID: key, Learn: key, Title: shelllocale.T("launcher-audio-input", i18n.Str("device", deviceName(d.Device))),
			Subtitle: shelllocale.T("launcher-audio-input-subtitle"), Keywords: "microphone mic input record sound device",
			Icon: launcher.IconName(iconMicrophone), Data: inputRow{name: d.Name, key: d.Key},
		})
	}
	for _, s := range streams {
		if playing(s) {
			entries = append(entries, a.appEntry(s))
		}
	}
	publish(entries)
}

// playing reports whether s plays, at a volume that can be set.
func playing(s pulse.AudioStream) bool { return !s.Corked && s.HasVolume && s.VolumeWritable }

// deviceName is what a device is called: its description, else its name.
func deviceName(d pulse.Device) string { return cmp.Or(d.Description, d.Name) }

func microphoneMuteEntry(d pulse.InputDevice) Entry {
	const key = "audio-microphone-mute"
	title, icon := shelllocale.T("launcher-audio-microphone-mute"), iconMicrophoneOff
	if d.Muted {
		title, icon = shelllocale.T("launcher-audio-microphone-unmute"), iconMicrophone
	}
	return Entry{
		ID: key, Learn: key, Title: title, Subtitle: deviceName(d.Device), Keywords: "microphone mic mute unmute silence input",
		Icon: launcher.IconName(icon), Data: microphoneMute{muted: d.Muted},
	}
}

// percentOf is a volume in whole percent.
func percentOf(v pulse.Volume) int { return int(v.AveragePercentage() + 0.5) }

// appEntry is a playing app's row: its name over its volume, the volume
// a slider in the pane.
func (a *Audio) appEntry(s pulse.AudioStream) Entry {
	key := "audio-app:" + strconv.FormatUint(uint64(s.Key.Index), 10)
	name := cmp.Or(s.ApplicationName, s.Name, s.Binary)
	subtitle := shelllocale.T("launcher-audio-app-volume", i18n.Int("percent", int64(percentOf(s.Volume))))
	if s.Muted {
		subtitle = shelllocale.T("launcher-audio-app-muted")
	}
	stream := s.Key
	channels := s.Volume.Channels()
	return Entry{
		ID: key, Learn: "audio-app:" + name, Title: name, Subtitle: subtitle,
		Keywords: "volume app sound mute " + s.Binary + " " + s.Name, Icon: launcher.IconName(iconVolume),
		Preview: launcher.Preview{
			Facts: []launcher.PreviewFact{{Label: shelllocale.T("launcher-audio-app"), Value: name}},
			Level: &launcher.PreviewLevel{Percent: s.Volume.AveragePercentage(), Set: func(ctx context.Context, percent float64) error {
				return a.mixer.SetStreamVolume(ctx, stream, pulse.VolumeFromPercentage(percent, channels))
			}},
		},
		Data: appVolume{stream: s},
	}
}

// Actions implements Provider.
func (a *Audio) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case inputRow:
		title := shelllocale.T("launcher-action-use-microphone")
		return []Action{{Title: title, Icon: iconMicrophone, Run: func(ctx context.Context) Outcome { return a.useInput(ctx, title, d) }}}
	case microphoneMute:
		icon := iconMicrophoneOff
		if d.muted {
			icon = iconMicrophone
		}
		return []Action{{Title: e.Title, Icon: icon, Run: func(ctx context.Context) Outcome { return a.muteMicrophone(ctx, e.Title, !d.muted) }}}
	case appVolume:
		return a.appActions(d.stream)
	}
	return nil
}

// useInput switches to the microphone in, while it is still there.
func (a *Audio) useInput(ctx context.Context, title string, in inputRow) Outcome {
	if !slices.ContainsFunc(a.mixer.InputDevices(), func(d pulse.InputDevice) bool { return d.Key == in.key && d.Name == in.name }) {
		return Failed{Summary: shelllocale.T("launcher-audio-input-gone"), Err: errAudioGone}
	}
	if err := a.mixer.SetDefault(ctx, in.key); err != nil {
		return failed(title, err)
	}
	return Close{}
}

func (a *Audio) muteMicrophone(ctx context.Context, title string, muted bool) Outcome {
	if _, err := a.mixer.DefaultSource(ctx); err != nil {
		return Failed{Summary: shelllocale.T("launcher-audio-input-gone"), Err: errors.Join(errAudioGone, err)}
	}
	if err := a.mixer.SetSourceMuted(ctx, muted); err != nil {
		return failed(title, err)
	}
	return Close{}
}

// appActions mute or unmute an app and turn it up or down, each while
// it still plays; the list then shows its new volume.
func (a *Audio) appActions(s pulse.AudioStream) []Action {
	muteTitle, muteIcon := shelllocale.T("launcher-action-mute"), iconVolumeOff
	if s.Muted {
		muteTitle, muteIcon = shelllocale.T("launcher-action-unmute"), iconVolume
	}
	step := func(delta int) func(ctx context.Context, live pulse.AudioStream) error {
		return func(ctx context.Context, live pulse.AudioStream) error {
			percent := max(0, min(100, percentOf(live.Volume)+delta))
			return a.mixer.SetStreamVolume(ctx, live.Key, pulse.VolumeFromPercentage(float64(percent), live.Volume.Channels()))
		}
	}
	return []Action{
		a.appAction(s, muteTitle, muteIcon, func(ctx context.Context, live pulse.AudioStream) error {
			return a.mixer.SetStreamMute(ctx, live.Key, !live.Muted)
		}),
		a.appAction(s, shelllocale.T("launcher-action-louder"), iconLouder, step(streamStep)),
		a.appAction(s, shelllocale.T("launcher-action-quieter"), iconQuieter, step(-streamStep)),
	}
}

// appAction runs do on s as it plays now, and reloads the list; a
// stream that stopped since it was listed says so.
func (a *Audio) appAction(s pulse.AudioStream, title, icon string, do func(context.Context, pulse.AudioStream) error) Action {
	return Action{Title: title, Icon: icon, Run: func(ctx context.Context) Outcome {
		streams := a.mixer.PlaybackStreams()
		i := slices.IndexFunc(streams, func(live pulse.AudioStream) bool { return live.Key == s.Key })
		if i < 0 {
			return Failed{Summary: shelllocale.T("launcher-audio-app-gone", i18n.Str("app", cmp.Or(s.ApplicationName, s.Name))), Err: errAudioGone}
		}
		if err := do(ctx, streams[i]); err != nil {
			return failed(title, err)
		}
		return Reload{}
	}}
}

// errAudioGone is a device or stream gone since it was listed.
var errAudioGone = errors.New("the audio device or stream is no longer there")

// volumePrefix starts a query about the output's volume: `vol 40`.
const volumePrefix = "vol "

// VolumeAnswer answers `vol` with the output's volume, a slider in the
// pane, and `vol N` with setting it. Any other query costs a comparison
// and reads nothing.
type VolumeAnswer struct{ mixer Mixer }

// NewVolumeAnswer reads and sets mixer's default output.
func NewVolumeAnswer(mixer Mixer) *VolumeAnswer { return &VolumeAnswer{mixer: mixer} }

// Spec implements Provider.
func (*VolumeAnswer) Spec() Spec { return Spec{Section: SectionAnswer} }

func (*VolumeAnswer) prefixes() []string { return []string{"vol"} }

// The answers' data: the output's volume, and a volume to set it to.
type (
	outputVolume struct{ muted bool }
	setVolume    struct{ percent uint8 }
)

// Answer implements Answerer.
func (v *VolumeAnswer) Answer(query string) []Entry {
	arg, ok := typedArg(query, volumePrefix)
	if !ok {
		return nil
	}
	sink, err := v.mixer.DefaultSink(context.Background())
	if err != nil {
		return nil
	}
	if arg == "" {
		percent := sink.Volume.AveragePercentage()
		title := shelllocale.T("launcher-audio-volume", i18n.Int("percent", int64(percentOf(sink.Volume))))
		if sink.Muted {
			title = shelllocale.T("launcher-audio-volume-muted", i18n.Int("percent", int64(percentOf(sink.Volume))))
		}
		return []Entry{{
			ID: "audio-volume", Title: title, Subtitle: deviceName(sink.Device), Icon: launcher.IconName(iconVolume),
			Preview: launcher.Preview{Level: &launcher.PreviewLevel{Percent: percent, Set: v.mixer.SetVolume}},
			Data:    outputVolume{muted: sink.Muted},
		}}
	}
	percent, ok := typedPercent(arg)
	if !ok {
		return nil
	}
	return []Entry{{
		ID: "audio-volume-set", Title: shelllocale.T("launcher-audio-volume-set", i18n.Int("percent", int64(percent))),
		Subtitle: deviceName(sink.Device), Icon: launcher.IconName(iconVolume), Data: setVolume{percent: percent},
	}}
}

// Actions implements Provider.
func (v *VolumeAnswer) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case setVolume:
		return []Action{{Title: e.Title, Icon: iconVolume, Run: func(ctx context.Context) Outcome {
			return v.onOutput(ctx, e.Title, func(ctx context.Context) error { return v.mixer.SetVolume(ctx, float64(d.percent)) })
		}}}
	case outputVolume:
		title, icon := shelllocale.T("launcher-action-mute"), iconVolumeOff
		if d.muted {
			title, icon = shelllocale.T("launcher-action-unmute"), iconVolume
		}
		return []Action{{Title: title, Icon: icon, Run: func(ctx context.Context) Outcome {
			return v.onOutput(ctx, title, func(ctx context.Context) error { return v.mixer.SetMuted(ctx, !d.muted) })
		}}}
	}
	return nil
}

// onOutput runs do while there is an output to do it on.
func (v *VolumeAnswer) onOutput(ctx context.Context, title string, do func(context.Context) error) Outcome {
	if _, err := v.mixer.DefaultSink(ctx); err != nil {
		return Failed{Summary: shelllocale.T("launcher-audio-output-gone"), Err: errors.Join(errAudioGone, err)}
	}
	if err := do(ctx); err != nil {
		return failed(title, err)
	}
	return Close{}
}
