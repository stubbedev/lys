package audio

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// fakeSound is speakers at 40% and a muted microphone at 70%, keeping
// what was changed.
type fakeSound struct {
	devices [2][]Device
	current [2]Status
	failure error
}

func newFakeSound() *fakeSound {
	return &fakeSound{
		devices: [2][]Device{
			output: {
				{Name: "alsa.speakers", Description: "Built-in Speakers", Default: true},
				{Name: "alsa.hdmi", Description: "HDMI Audio"},
				{Name: "usb.1", Description: "Headset"},
				{Name: "usb.2", Description: "Headset"},
			},
			input: {{Name: "alsa.mic", Description: "Microphone", Default: true}},
		},
		current: [2]Status{
			output: {Volume: Volume{Volume: 40}, Name: "alsa.speakers", Description: "Built-in Speakers", State: "running", Port: "analog-output"},
			input:  {Volume: Volume{Volume: 70, Muted: true}, Name: "alsa.mic", Description: "Microphone", State: "idle"},
		},
	}
}

func (f *fakeSound) Devices(_ context.Context, d direction) ([]Device, error) {
	return f.devices[d], f.failure
}

func (f *fakeSound) Current(_ context.Context, d direction) (Status, error) {
	return f.current[d], f.failure
}

func (f *fakeSound) SetVolume(_ context.Context, d direction, percent float64) (float64, error) {
	f.current[d].Volume.Volume = int(percent)
	return percent, f.failure
}

func (f *fakeSound) AdjustVolume(ctx context.Context, d direction, by float64) (float64, error) {
	return f.SetVolume(ctx, d, min(max(float64(f.current[d].Volume.Volume)+by, 0), 100))
}

func (f *fakeSound) SetMuted(_ context.Context, d direction, muted bool) error {
	f.current[d].Muted = muted
	return f.failure
}

func (f *fakeSound) ToggleMuted(ctx context.Context, d direction) (bool, error) {
	muted := !f.current[d].Muted
	return muted, f.SetMuted(ctx, d, muted)
}

func (f *fakeSound) Use(_ context.Context, d direction, name string) error {
	for i := range f.devices[d] {
		f.devices[d][i].Default = f.devices[d][i].Name == name
	}
	return f.failure
}

func (f *fakeSound) inUse(d direction) string {
	return f.devices[d][slices.IndexFunc(f.devices[d], Device.isDefault)].Name
}

func TestCommands(t *testing.T) {
	const (
		speakers = "alsa.speakers"
		mic      = "alsa.mic"
	)
	type state struct {
		output, input Volume
		speaker, mic  string
	}
	untouched := state{Volume{40, false}, Volume{70, true}, speakers, mic}
	with := func(change func(*state)) state {
		s := untouched
		change(&s)
		return s
	}
	for _, tc := range []struct {
		args []string
		want clitest.Outcome
		left state
	}{
		{[]string{"status"}, clitest.Outcome{Out: "Device\tBuilt-in Speakers\nVolume\t40%\nMuted\tno\nState\trunning\nPort\tanalog-output\nName\talsa.speakers\n"}, untouched},
		{[]string{"status", "--input", "--json"}, clitest.Outcome{Out: `{"volume":70,"muted":true,"name":"alsa.mic","description":"Microphone","state":"idle"}` + "\n"}, untouched},

		{[]string{"volume"}, clitest.Outcome{Out: "40%\n"}, untouched},
		{[]string{"volume", "-i"}, clitest.Outcome{Out: "70%\tmuted\n"}, untouched},
		{[]string{"volume", "55"}, clitest.Outcome{Out: "55%\n"}, with(func(s *state) { s.output.Volume = 55 })},
		{[]string{"volume", "+5"}, clitest.Outcome{Out: "45%\n"}, with(func(s *state) { s.output.Volume = 45 })},
		{[]string{"volume", "-50%"}, clitest.Outcome{Out: "0%\n"}, with(func(s *state) { s.output.Volume = 0 })},
		{[]string{"volume", "-10", "--input", "--json"}, clitest.Outcome{Out: `{"volume":60,"muted":true}` + "\n"}, with(func(s *state) { s.input.Volume = 60 })},

		{[]string{"mute"}, clitest.Outcome{Out: "unmuted\n"}, untouched},
		{[]string{"mute", "on"}, clitest.Outcome{Out: "muted\n"}, with(func(s *state) { s.output.Muted = true })},
		{[]string{"mute", "off", "--input"}, clitest.Outcome{Out: "unmuted\n"}, with(func(s *state) { s.input.Muted = false })},
		{[]string{"mute", "toggle", "--json"}, clitest.Outcome{Out: `{"muted":true}` + "\n"}, with(func(s *state) { s.output.Muted = true })},

		{[]string{"list"}, clitest.Outcome{Out: "*\tBuilt-in Speakers\talsa.speakers\n-\tHDMI Audio\talsa.hdmi\n-\tHeadset\tusb.1\n-\tHeadset\tusb.2\n"}, untouched},
		{[]string{"list", "--input", "--json"}, clitest.Outcome{Out: `[{"name":"alsa.mic","description":"Microphone","default":true}]` + "\n"}, untouched},

		{[]string{"use", "hdmi audio"}, clitest.Outcome{Out: "HDMI Audio\n"}, with(func(s *state) { s.speaker = "alsa.hdmi" })},
		{[]string{"use", "usb.2"}, clitest.Outcome{Out: "Headset\n"}, with(func(s *state) { s.speaker = "usb.2" })},
		{[]string{"use", "Microphone"}, clitest.Outcome{Status: 1, Err: "lysctl audio use: the fake service: no output is called \"Microphone\"\n"}, untouched},
		{[]string{"use", "Headset"}, clitest.Outcome{Status: 1, Err: "lysctl audio use: the fake service: 2 outputs are called \"Headset\"; name one of them by its name\n"}, untouched},
	} {
		t.Run(tc.args[0], func(t *testing.T) {
			fake := newFakeSound()
			got := clitest.Run(noun(clitest.Service[sound](fake)), append([]string{"audio"}, tc.args...)...)
			if got != tc.want {
				t.Errorf("%q: got %+v, want %+v", tc.args, got, tc.want)
			}
			if left := (state{fake.current[output].Volume, fake.current[input].Volume, fake.inUse(output), fake.inUse(input)}); left != tc.left {
				t.Errorf("%q left %+v, want %+v", tc.args, left, tc.left)
			}
		})
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range [][]string{{"status"}, {"volume"}, {"volume", "5"}, {"volume", "+5"}, {"mute"}, {"mute", "on"}, {"mute", "toggle"}, {"list"}, {"use", "usb.1"}} {
		fake := newFakeSound()
		fake.failure = errors.New("no sound server")
		got := clitest.Run(noun(clitest.Service[sound](fake)), append([]string{"audio"}, args...)...)
		want := clitest.Outcome{Status: 1, Err: "lysctl audio " + args[0] + ": the fake service: no sound server\n"}
		if got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}

func TestUseCompletesTheDevicesOfItsSide(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{""}, "alsa.speakers\tBuilt-in Speakers\nalsa.hdmi\tHDMI Audio\nusb.1\tHeadset\nusb.2\tHeadset\n:4\n"},
		{[]string{"--input", ""}, "alsa.mic\tMicrophone\n:4\n"},
	} {
		got := clitest.Run(noun(clitest.Service[sound](newFakeSound())), append([]string{"__complete", "audio", "use"}, tc.args...)...)
		if got.Out != tc.want {
			t.Errorf("%q: got %q, want %q", tc.args, got.Out, tc.want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	for _, args := range [][]string{{"status"}, {"volume", "-i"}, {"list"}} {
		got := clitest.Terminal.Run(noun(clitest.Service[sound](newFakeSound())), append([]string{"audio"}, args...)...)
		clitest.Golden(t, args[0]+".golden", got.Out)
	}
}
