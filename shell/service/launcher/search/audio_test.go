package search

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/pulse"
)

// fakeMixer is a sound server: its snapshots, what it was asked to do,
// and how often anything read it.
type fakeMixer struct {
	mu      sync.Mutex
	sink    *pulse.OutputDevice
	source  *pulse.InputDevice
	inputs  []pulse.InputDevice
	streams []pulse.AudioStream
	did     []string
	reads   int
}

func (f *fakeMixer) read() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
}

func (f *fakeMixer) do(what string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.did = append(f.did, what)
	return nil
}

func (f *fakeMixer) DefaultSink(context.Context) (pulse.OutputDevice, error) {
	f.read()
	if f.sink == nil {
		return pulse.OutputDevice{}, pulse.ErrNoDefaultDevice
	}
	return *f.sink, nil
}

func (f *fakeMixer) DefaultSource(context.Context) (pulse.InputDevice, error) {
	f.read()
	if f.source == nil {
		return pulse.InputDevice{}, pulse.ErrNoDefaultDevice
	}
	return *f.source, nil
}

func (f *fakeMixer) InputDevices() []pulse.InputDevice {
	f.read()
	return slices.Clone(f.inputs)
}

func (f *fakeMixer) PlaybackStreams() []pulse.AudioStream {
	f.read()
	return slices.Clone(f.streams)
}

func (f *fakeMixer) SetDefault(_ context.Context, key pulse.DeviceKey) error {
	return f.do("default " + string(key.Type))
}

func (f *fakeMixer) SetVolume(_ context.Context, percent float64) error {
	return f.do("volume " + strconv.Itoa(int(percent)))
}

func (f *fakeMixer) SetMuted(_ context.Context, muted bool) error {
	return f.do("output muted " + boolText(muted))
}

func (f *fakeMixer) SetSourceMuted(_ context.Context, muted bool) error {
	return f.do("microphone muted " + boolText(muted))
}

func (f *fakeMixer) SetStreamVolume(_ context.Context, key pulse.StreamKey, v pulse.Volume) error {
	return f.do("stream " + strconv.Itoa(int(key.Index)) + " volume " + strconv.Itoa(percentOf(v)))
}

func (f *fakeMixer) SetStreamMute(_ context.Context, key pulse.StreamKey, muted bool) error {
	return f.do("stream " + strconv.Itoa(int(key.Index)) + " muted " + boolText(muted))
}

func (f *fakeMixer) done() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.did)
}

func boolText(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func microphone(index uint32, name, description string) pulse.InputDevice {
	return pulse.InputDevice{Key: pulse.DeviceKey{Index: index, Type: pulse.DeviceInput}, Name: name, Description: description}
}

func appStream(index uint32, app string, percent float64) pulse.AudioStream {
	return pulse.AudioStream{
		Key: pulse.StreamKey{Index: index, Type: pulse.StreamPlayback}, ApplicationName: app,
		Volume: pulse.VolumeFromPercentage(percent, 2), HasVolume: true, VolumeWritable: true,
	}
}

func entryTitled(t *testing.T, entries []Entry, title string) Entry {
	t.Helper()
	i := slices.IndexFunc(entries, func(e Entry) bool { return e.Title == title })
	if i < 0 {
		t.Fatalf("no %q among %q", title, entryTitles(entries))
	}
	return entries[i]
}

func TestAudioOffersTheOtherMicrophonesTheMuteAndThePlayingApps(t *testing.T) {
	inUse := microphone(1, "usb", "USB Mic")
	monitor := microphone(9, "out.monitor", "Monitor of Speakers")
	monitor.MonitorOfSink = pulse.IndexOf(3)
	paused := appStream(8, "Paused", 50)
	paused.Corked = true
	m := &fakeMixer{
		source:  &inUse,
		inputs:  []pulse.InputDevice{inUse, microphone(2, "builtin", "Built-in Mic"), monitor},
		streams: []pulse.AudioStream{appStream(7, "Firefox", 40), paused},
	}
	got := entryTitles(loaded(t, NewAudio(m)))
	want := []string{
		shelllocale.T("launcher-audio-microphone-mute"),
		shelllocale.T("launcher-audio-input", i18n.Str("device", "Built-in Mic")),
		"Firefox",
	}
	if !slices.Equal(got, want) {
		t.Errorf("rows %q, want %q", got, want)
	}
}

func TestAudioWithoutDevicesOrStreamsOffersNothing(t *testing.T) {
	if got := loaded(t, NewAudio(&fakeMixer{})); len(got) != 0 {
		t.Errorf("rows %q", entryTitles(got))
	}
}

func TestAMicrophoneSwitchesWhileItIsThereAndSaysWhenItIsGone(t *testing.T) {
	builtin := microphone(2, "builtin", "Built-in Mic")
	m := &fakeMixer{inputs: []pulse.InputDevice{builtin}}
	a := NewAudio(m)
	row := entryTitled(t, loaded(t, a), shelllocale.T("launcher-audio-input", i18n.Str("device", "Built-in Mic")))
	use := actionTitled(t, a.Actions(row), shelllocale.T("launcher-action-use-microphone"))
	if o := use.Run(context.Background()); o != (Close{}) || !slices.Equal(m.done(), []string{"default input"}) {
		t.Errorf("outcome %#v, did %q", o, m.done())
	}
	m.inputs = nil
	o, ok := use.Run(context.Background()).(Failed)
	if !ok || !errors.Is(o.Err, errAudioGone) || o.Summary != shelllocale.T("launcher-audio-input-gone") || len(m.done()) != 1 {
		t.Errorf("a gone microphone: %#v, did %q", o, m.done())
	}
}

func TestTheMicrophoneMuteFlipsItsState(t *testing.T) {
	muted := microphone(1, "usb", "USB Mic")
	muted.Muted = true
	m := &fakeMixer{source: &muted}
	a := NewAudio(m)
	row := entryTitled(t, loaded(t, a), shelllocale.T("launcher-audio-microphone-unmute"))
	if o := a.Actions(row)[0].Run(context.Background()); o != (Close{}) || !slices.Equal(m.done(), []string{"microphone muted off"}) {
		t.Errorf("outcome %#v, did %q", o, m.done())
	}
	m.source = nil
	if o, ok := a.Actions(row)[0].Run(context.Background()).(Failed); !ok || !errors.Is(o.Err, errAudioGone) {
		t.Errorf("no microphone left: %#v", o)
	}
}

func TestAnAppsVolumeMovesWhileItPlays(t *testing.T) {
	m := &fakeMixer{streams: []pulse.AudioStream{appStream(7, "Firefox", 40)}}
	a := NewAudio(m)
	row := entryTitled(t, loaded(t, a), "Firefox")
	if row.Preview.Level == nil || row.Preview.Level.Percent < 39.5 || row.Preview.Level.Percent > 40.5 {
		t.Fatalf("the pane's level is %+v, want 40%%", row.Preview.Level)
	}
	for _, step := range []struct{ action, did string }{
		{shelllocale.T("launcher-action-louder"), "stream 7 volume 50"},
		{shelllocale.T("launcher-action-quieter"), "stream 7 volume 30"},
		{shelllocale.T("launcher-action-mute"), "stream 7 muted on"},
	} {
		if o := actionTitled(t, a.Actions(row), step.action).Run(context.Background()); o != (Reload{}) {
			t.Errorf("%s: outcome %#v, want the list reloaded", step.action, o)
		}
		if did := m.done(); did[len(did)-1] != step.did {
			t.Errorf("%s did %q, want %q", step.action, did[len(did)-1], step.did)
		}
	}
	if err := row.Preview.Level.Set(context.Background(), 75); err != nil || m.done()[3] != "stream 7 volume 75" {
		t.Errorf("the slider set %q, %v", m.done(), err)
	}
	m.streams = nil
	o, ok := actionTitled(t, a.Actions(row), shelllocale.T("launcher-action-louder")).Run(context.Background()).(Failed)
	if !ok || !errors.Is(o.Err, errAudioGone) || o.Summary != shelllocale.T("launcher-audio-app-gone", i18n.Str("app", "Firefox")) || len(m.done()) != 4 {
		t.Errorf("a stopped app: %#v, did %q", o, m.done())
	}
}

func TestVolumeAnswersVolAndSetsVolN(t *testing.T) {
	sink := pulse.OutputDevice{Name: "speakers", Description: "Speakers", Volume: pulse.VolumeFromPercentage(30, 2)}
	m := &fakeMixer{sink: &sink}
	v := NewVolumeAnswer(m)
	shown := v.Answer("vol")
	if len(shown) != 1 || shown[0].Title != shelllocale.T("launcher-audio-volume", i18n.Int("percent", 30)) || shown[0].Preview.Level == nil {
		t.Fatalf("vol answered %+v", shown)
	}
	if o := v.Actions(shown[0])[0].Run(context.Background()); o != (Close{}) || !slices.Equal(m.done(), []string{"output muted on"}) {
		t.Errorf("mute: %#v, did %q", o, m.done())
	}
	set := v.Answer("vol 45")
	if len(set) != 1 || set[0].Title != shelllocale.T("launcher-audio-volume-set", i18n.Int("percent", 45)) {
		t.Fatalf("vol 45 answered %q", entryTitles(set))
	}
	if o := v.Actions(set[0])[0].Run(context.Background()); o != (Close{}) || m.done()[1] != "volume 45" {
		t.Errorf("set: %#v, did %q", o, m.done())
	}
	m.sink = nil
	if o, ok := v.Actions(set[0])[0].Run(context.Background()).(Failed); !ok || !errors.Is(o.Err, errAudioGone) || len(m.done()) != 2 {
		t.Errorf("no output left: %#v, did %q", o, m.done())
	}
}

func TestVolumeAnswersNothingElseAndReadsNothingForIt(t *testing.T) {
	sink := pulse.OutputDevice{Name: "speakers"}
	m := &fakeMixer{sink: &sink}
	v := NewVolumeAnswer(m)
	for _, q := range []string{"v", "vo", "volcano", "firefox", "vol 101", "vol loud"} {
		if got := v.Answer(q); len(got) != 0 {
			t.Errorf("%q answered %q", q, entryTitles(got))
		}
	}
	if m.reads != 2 {
		t.Errorf("read the sound server %d times, want only for the two vol queries", m.reads)
	}
	m.sink = nil
	if got := v.Answer("vol 40"); len(got) != 0 {
		t.Errorf("without an output, answered %q", entryTitles(got))
	}
}
