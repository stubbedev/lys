package audio

import (
	"context"
	"errors"
	"iter"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// fakeSound is speakers at 40% and a muted microphone at 70%, with apps
// that play and record, keeping what was changed.
type fakeSound struct {
	devices map[pulse.DeviceType][]pulse.DeviceState
	streams []pulse.StreamState
	cards   []pulse.CardEntry
	follows [][]pulse.DeviceState
	failure error
}

func newFakeSound() *fakeSound {
	return &fakeSound{
		devices: map[pulse.DeviceType][]pulse.DeviceState{
			pulse.DeviceOutput: {
				{Name: "alsa.speakers", Description: "Built-in Speakers", Port: "analog-output", State: pulse.StateRunning, Volume: 40, Default: true},
				{Name: "alsa.hdmi", Description: "HDMI Audio", State: pulse.StateSuspended, Volume: 100, Muted: true},
				{Name: "usb.1", Description: "Headset", State: pulse.StateIdle, Volume: 20},
				{Name: "usb.2", Description: "Headset", State: pulse.StateIdle, Volume: 30},
			},
			pulse.DeviceInput: {{Name: "alsa.mic", Description: "Microphone", State: pulse.StateIdle, Volume: 70, Muted: true, Default: true}},
		},
		streams: []pulse.StreamState{
			{ID: 8, Direction: pulse.DeviceOutput, App: "Firefox", Device: "alsa.speakers", Volume: 60},
			{ID: 10, Direction: pulse.DeviceOutput, App: "mpv", Device: "alsa.speakers", Volume: 97, Muted: true},
			{ID: 12, Direction: pulse.DeviceOutput, App: "mpv", Device: "alsa.hdmi", Volume: 50},
			{ID: 9, Direction: pulse.DeviceInput, App: "Firefox", Device: "alsa.mic", Volume: 80},
		},
		cards: []pulse.CardEntry{
			{Index: 7, Name: "bluez.headset", Description: "Headset", Active: "a2dp", Profiles: []string{"a2dp", "off"}},
			{Index: 0, Name: "pci.0", Description: "Built-in Audio", Active: "stereo", Profiles: []string{"stereo"}},
		},
	}
}

func (f *fakeSound) Devices(_ context.Context, kind pulse.DeviceType) ([]pulse.DeviceState, error) {
	return f.devices[kind], f.failure
}

func (f *fakeSound) Follow(context.Context, pulse.DeviceType) iter.Seq2[[]pulse.DeviceState, error] {
	return func(yield func([]pulse.DeviceState, error) bool) {
		for _, devices := range f.follows {
			if !yield(devices, nil) {
				return
			}
		}
		if f.failure != nil {
			yield(nil, f.failure)
		}
	}
}

func (f *fakeSound) device(kind pulse.DeviceType, name string) *pulse.DeviceState {
	return &f.devices[kind][slices.IndexFunc(f.devices[kind], func(d pulse.DeviceState) bool {
		return d.Name == name || name == "" && d.Default
	})]
}

func (f *fakeSound) SetVolume(_ context.Context, kind pulse.DeviceType, device string, percent float64) (float64, error) {
	f.device(kind, device).Volume = percent
	return percent, f.failure
}

func (f *fakeSound) AdjustVolume(ctx context.Context, kind pulse.DeviceType, device string, by float64) (float64, error) {
	return f.SetVolume(ctx, kind, device, min(max(f.device(kind, device).Volume+by, 0), 100))
}

func (f *fakeSound) SetMuted(_ context.Context, kind pulse.DeviceType, device string, muted bool) error {
	f.device(kind, device).Muted = muted
	return f.failure
}

func (f *fakeSound) ToggleMuted(ctx context.Context, kind pulse.DeviceType, device string) (bool, error) {
	muted := !f.device(kind, device).Muted
	return muted, f.SetMuted(ctx, kind, device, muted)
}

func (f *fakeSound) SetDefault(_ context.Context, kind pulse.DeviceType, device string) error {
	for i := range f.devices[kind] {
		f.devices[kind][i].Default = f.devices[kind][i].Name == device
	}
	return f.failure
}

func (f *fakeSound) Streams(context.Context) ([]pulse.StreamState, error) {
	return f.streams, f.failure
}

func (f *fakeSound) stream(id uint32) *pulse.StreamState {
	return &f.streams[slices.IndexFunc(f.streams, func(s pulse.StreamState) bool { return s.ID == id })]
}

func (f *fakeSound) SetStreamVolume(_ context.Context, id uint32, percent float64) (float64, error) {
	f.stream(id).Volume = percent
	return percent, f.failure
}

func (f *fakeSound) SetStreamMuted(_ context.Context, id uint32, muted bool) error {
	f.stream(id).Muted = muted
	return f.failure
}

func (f *fakeSound) MoveStream(_ context.Context, id uint32, device string) error {
	f.stream(id).Device = device
	return f.failure
}

func (f *fakeSound) Cards(context.Context) ([]pulse.CardEntry, error) { return f.cards, f.failure }

func (f *fakeSound) SetCardProfile(_ context.Context, card uint32, profile string) error {
	i := slices.IndexFunc(f.cards, func(c pulse.CardEntry) bool { return c.Index == card })
	f.cards[i].Active = profile
	return f.failure
}

func (f *fakeSound) run(args ...string) clitest.Outcome {
	return clitest.Run(noun(clitest.Service[sound](f)), append([]string{"audio"}, args...)...)
}

func TestCommands(t *testing.T) {
	output := func(name string, change func(*pulse.DeviceState)) func(*fakeSound) {
		return func(f *fakeSound) { change(f.device(pulse.DeviceOutput, name)) }
	}
	input := func(change func(*pulse.DeviceState)) func(*fakeSound) {
		return func(f *fakeSound) { change(f.device(pulse.DeviceInput, "")) }
	}
	app := func(id uint32, change func(*pulse.StreamState)) func(*fakeSound) {
		return func(f *fakeSound) { change(f.stream(id)) }
	}
	using := func(name string) func(*fakeSound) {
		return func(f *fakeSound) { _ = f.SetDefault(t.Context(), pulse.DeviceOutput, name) }
	}
	untouched := func(*fakeSound) {}
	refused := func(verb, why string) clitest.Outcome {
		return clitest.Outcome{Status: 1, Err: "lysctl audio " + verb + ": the fake service: " + why + "\n"}
	}
	for _, tc := range []struct {
		args []string
		want clitest.Outcome
		left func(*fakeSound)
	}{
		{[]string{"status"}, clitest.Outcome{Out: "Device\tBuilt-in Speakers\nVolume\t40%\nMuted\tno\nState\trunning\nPort\tanalog-output\nName\talsa.speakers\n"}, untouched},
		{[]string{"status", "--input", "--json"}, clitest.Outcome{Out: `{"volume":70,"muted":true,"name":"alsa.mic","description":"Microphone","state":"idle","default":true}` + "\n"}, untouched},
		{[]string{"status", "--device", "hdmi audio", "--json"}, clitest.Outcome{Out: `{"volume":100,"muted":true,"name":"alsa.hdmi","description":"HDMI Audio","state":"suspended","default":false}` + "\n"}, untouched},
		{[]string{"status", "--device", "Microphone"}, refused("status", `no output is called "Microphone"`), untouched},

		{[]string{"volume"}, clitest.Outcome{Out: "40%\n"}, untouched},
		{[]string{"volume", "-i"}, clitest.Outcome{Out: "70%\tmuted\n"}, untouched},
		{[]string{"volume", "55"}, clitest.Outcome{Out: "55%\n"}, output("", func(d *pulse.DeviceState) { d.Volume = 55 })},
		{[]string{"volume", "+5"}, clitest.Outcome{Out: "45%\n"}, output("", func(d *pulse.DeviceState) { d.Volume = 45 })},
		{[]string{"volume", "-50%"}, clitest.Outcome{Out: "0%\n"}, output("", func(d *pulse.DeviceState) { d.Volume = 0 })},
		{[]string{"volume", "-10", "--input", "--json"}, clitest.Outcome{Out: `{"volume":60,"muted":true}` + "\n"}, input(func(d *pulse.DeviceState) { d.Volume = 60 })},
		{[]string{"volume", "-d", "usb.2"}, clitest.Outcome{Out: "30%\n"}, untouched},
		{[]string{"volume", "-5", "--device", "HDMI Audio"}, clitest.Outcome{Out: "95%\tmuted\n"}, output("alsa.hdmi", func(d *pulse.DeviceState) { d.Volume = 95 })},
		{[]string{"volume", "5", "--device", "Headset"}, refused("volume", `2 outputs are called "Headset"; name one of them by its name`), untouched},
		{[]string{"volume", "--app", "firefox"}, clitest.Outcome{Out: "60%\n"}, untouched},
		{[]string{"volume", "--app", "Firefox", "--input"}, clitest.Outcome{Out: "80%\n"}, untouched},
		{[]string{"volume", "25", "--app", "12"}, clitest.Outcome{Out: "25%\n"}, app(12, func(s *pulse.StreamState) { s.Volume = 25 })},
		{[]string{"volume", "-20", "-a", "Firefox"}, clitest.Outcome{Out: "40%\n"}, app(8, func(s *pulse.StreamState) { s.Volume = 40 })},
		{[]string{"volume", "+5", "--app", "10"}, clitest.Outcome{Out: "100%\tmuted\n"}, app(10, func(s *pulse.StreamState) { s.Volume = 100 })},
		{[]string{"volume", "-70", "--app", "Firefox"}, clitest.Outcome{Out: "0%\n"}, app(8, func(s *pulse.StreamState) { s.Volume = 0 })},
		{[]string{"volume", "5", "--app", "mpv"}, refused("volume", `2 apps are called "mpv"; name one of them by its ID`), untouched},
		{[]string{"volume", "5", "--app", "9"}, refused("volume", `no app is called "9"`), untouched},

		{[]string{"mute"}, clitest.Outcome{Out: "unmuted\n"}, untouched},
		{[]string{"mute", "on"}, clitest.Outcome{Out: "muted\n"}, output("", func(d *pulse.DeviceState) { d.Muted = true })},
		{[]string{"mute", "off", "--input"}, clitest.Outcome{Out: "unmuted\n"}, input(func(d *pulse.DeviceState) { d.Muted = false })},
		{[]string{"mute", "toggle", "--json"}, clitest.Outcome{Out: `{"muted":true}` + "\n"}, output("", func(d *pulse.DeviceState) { d.Muted = true })},
		{[]string{"mute", "toggle", "--device", "alsa.hdmi"}, clitest.Outcome{Out: "unmuted\n"}, output("alsa.hdmi", func(d *pulse.DeviceState) { d.Muted = false })},
		{[]string{"mute", "--app", "10"}, clitest.Outcome{Out: "muted\n"}, untouched},
		{[]string{"mute", "on", "--app", "Firefox"}, clitest.Outcome{Out: "muted\n"}, app(8, func(s *pulse.StreamState) { s.Muted = true })},
		{[]string{"mute", "toggle", "--app", "10"}, clitest.Outcome{Out: "unmuted\n"}, app(10, func(s *pulse.StreamState) { s.Muted = false })},

		{[]string{"list"}, clitest.Outcome{Out: "*\tBuilt-in Speakers\t40%\tno\talsa.speakers\n-\tHDMI Audio\t100%\tyes\talsa.hdmi\n-\tHeadset\t20%\tno\tusb.1\n-\tHeadset\t30%\tno\tusb.2\n"}, untouched},
		{[]string{"list", "--input", "--json"}, clitest.Outcome{Out: `[{"volume":70,"muted":true,"name":"alsa.mic","description":"Microphone","state":"idle","default":true}]` + "\n"}, untouched},

		{[]string{"use", "hdmi audio"}, clitest.Outcome{Out: "HDMI Audio\n"}, using("alsa.hdmi")},
		{[]string{"use", "usb.2", "--json"}, clitest.Outcome{Out: `{"name":"usb.2","description":"Headset"}` + "\n"}, using("usb.2")},
		{[]string{"use", "Microphone"}, refused("use", `no output is called "Microphone"`), untouched},
		{[]string{"use", "Headset"}, refused("use", `2 outputs are called "Headset"; name one of them by its name`), untouched},

		{[]string{"apps"}, clitest.Outcome{Out: "8\tFirefox\t60%\tno\talsa.speakers\n10\tmpv\t97%\tyes\talsa.speakers\n12\tmpv\t50%\tno\talsa.hdmi\n"}, untouched},
		{[]string{"apps", "--input", "--json"}, clitest.Outcome{Out: `[{"volume":80,"muted":false,"id":9,"app":"Firefox","device":"alsa.mic"}]` + "\n"}, untouched},

		{[]string{"move", "firefox", "HDMI Audio"}, clitest.Outcome{Out: "HDMI Audio\n"}, app(8, func(s *pulse.StreamState) { s.Device = "alsa.hdmi" })},
		{[]string{"move", "12", "usb.1"}, clitest.Outcome{Out: "Headset\n"}, app(12, func(s *pulse.StreamState) { s.Device = "usb.1" })},
		{[]string{"move", "mpv", "usb.1"}, refused("move", `2 apps are called "mpv"; name one of them by its ID`), untouched},
		{[]string{"move", "Firefox", "Microphone"}, refused("move", `no output is called "Microphone"`), untouched},
		{[]string{"move", "mpv", "Microphone", "--input"}, refused("move", `no app is called "mpv"`), untouched},

		{[]string{"cards"}, clitest.Outcome{Out: "Headset\ta2dp\tbluez.headset\nBuilt-in Audio\tstereo\tpci.0\n"}, untouched},
		{[]string{"profile", "headset"}, clitest.Outcome{Out: "a2dp\n"}, untouched},
		{[]string{"profile", "bluez.headset", "off", "--json"}, clitest.Outcome{Out: `{"card":"bluez.headset","profile":"off"}` + "\n"}, func(f *fakeSound) { f.cards[0].Active = "off" }},
		{[]string{"profile", "usb"}, refused("profile", `no card is called "usb"`), untouched},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			fake, left := newFakeSound(), newFakeSound()
			tc.left(left)
			if got := fake.run(tc.args...); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if !reflect.DeepEqual(fake, left) {
				t.Errorf("left %+v, want %+v", fake, left)
			}
		})
	}
}

func TestADeviceAndAnAppAreNotBothGiven(t *testing.T) {
	for _, args := range [][]string{{"volume", "5"}, {"mute", "on"}} {
		fake := newFakeSound()
		got := fake.run(append(args, "--device", "usb.1", "--app", "Firefox")...)
		if got.Status != int(op.Misused) || got.Out != "" || !strings.Contains(got.Err, "not both") {
			t.Errorf("%q: %+v, want a misuse", args, got)
		}
		if !reflect.DeepEqual(fake, newFakeSound()) {
			t.Errorf("%q changed something", args)
		}
	}
}

func TestNothingIsInUse(t *testing.T) {
	for _, args := range [][]string{{"status"}, {"volume"}, {"mute"}} {
		fake := &fakeSound{}
		want := clitest.Outcome{Status: 1, Err: "lysctl audio " + args[0] + ": the fake service: there is no default output\n"}
		if got := fake.run(args...); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}

// everything is each command, with what it needs.
func everything() []string {
	return []string{
		"status", "status --device usb.1", "volume", "volume 5", "volume +5", "volume +5 --device usb.1", "volume 5 --app Firefox",
		"mute", "mute on", "mute toggle", "mute on --app Firefox", "list", "use usb.1", "watch", "apps", "move Firefox usb.1",
		"cards", "profile pci.0", "profile pci.0 stereo",
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range everything() {
		fake := newFakeSound()
		fake.failure = errors.New("no sound server")
		verb, _, _ := strings.Cut(args, " ")
		want := clitest.Outcome{Status: 1, Err: "lysctl audio " + verb + ": the fake service: no sound server\n"}
		if got := fake.run(strings.Fields(args)...); got != want {
			t.Errorf("%s: got %+v, want %+v", args, got, want)
		}
	}
}

func watched() [][]pulse.DeviceState {
	speakers := pulse.DeviceState{Name: "alsa.speakers", Description: "Built-in Speakers", State: pulse.StateIdle, Volume: 40, Default: true}
	playing, louder, muted := speakers, speakers, speakers
	playing.State = pulse.StateRunning
	louder.Volume = 45
	muted.Volume, muted.Muted = 45, true
	other := pulse.DeviceState{Name: "usb.1", Description: "Headset", Volume: 20}
	return [][]pulse.DeviceState{{speakers}, {playing}, {playing, other}, {louder, other}, {muted}, {}, {other}, {speakers}}
}

func TestAWatchTellsOnlyWhatItPrints(t *testing.T) {
	fake := &fakeSound{follows: watched()}
	const want = "Built-in Speakers\t40%\nBuilt-in Speakers\t45%\nBuilt-in Speakers\t45%\tmuted\nnone\nBuilt-in Speakers\t40%\n"
	if got := fake.run("watch"); got != (clitest.Outcome{Out: want}) {
		t.Errorf("got %+v, want %q", got, want)
	}
	const sounding = `{"volume":40,"muted":false,"name":"alsa.speakers","description":"Built-in Speakers"}`
	if got := fake.run("watch", "--json"); !strings.HasPrefix(got.Out, sounding+"\n") || !strings.Contains(got.Out, "\nnull\n") {
		t.Errorf("as JSON: %+v", got)
	}
}

func TestCompletion(t *testing.T) {
	const outputs = "alsa.speakers\tBuilt-in Speakers\nalsa.hdmi\tHDMI Audio\nusb.1\tHeadset\nusb.2\tHeadset\n:4\n"
	const playing = "Firefox\talsa.speakers\n10\tmpv\n12\tmpv\n:4\n"
	for args, want := range map[string]string{
		"use":                   outputs,
		"use --input":           "alsa.mic\tMicrophone\n:4\n",
		"status --device":       outputs,
		"volume 5 --device":     outputs,
		"mute --input --device": "alsa.mic\tMicrophone\n:4\n",
		"volume 5 --app":        playing,
		"mute on --input --app": "Firefox\talsa.mic\n:4\n",
		"move":                  playing,
		"move Firefox":          outputs,
		"profile":               "bluez.headset\tHeadset\npci.0\tBuilt-in Audio\n:4\n",
		"profile Headset":       "a2dp\noff\n:4\n",
	} {
		words := append([]string{"__complete", "audio"}, append(strings.Fields(args), "")...)
		if got := clitest.Run(noun(clitest.Service[sound](newFakeSound())), words...); got.Out != want {
			t.Errorf("%s: got %q, want %q", args, got.Out, want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	for _, args := range [][]string{{"status"}, {"volume", "-i"}, {"list"}, {"apps"}, {"cards"}, {"watch"}} {
		fake := newFakeSound()
		fake.follows = watched()
		got := clitest.Terminal.Run(noun(clitest.Service[sound](fake)), append([]string{"audio"}, args...)...)
		clitest.Golden(t, args[0]+".golden", got.Out)
	}
}
