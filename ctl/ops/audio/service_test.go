package audio

import (
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/pulse/native"
	"github.com/stubbedev/lys/lib/pulse/pulsetest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func playback(app string, index native.SinkInputIndex, on native.SinkIndex) native.SinkInputInfo {
	return native.SinkInputInfo{
		Index: index, Device: on, Client: native.InvalidIndex, OwnerModule: native.InvalidIndex,
		SampleSpec: pulsetest.StereoSpec(), ChannelMap: pulsetest.StereoMap(),
		Volume:    native.CVolume{native.VolumeNorm, native.VolumeNorm},
		Props:     native.PropList{"application.name": app},
		HasVolume: true, VolumeWritable: true,
	}
}

// serve has the audio service itself on the session bus, over a fake sound
// server, and returns the shell's connection too.
func serve(t *testing.T) (*pulsetest.Server, *dbus.Conn) {
	t.Helper()
	server := pulsetest.New(t)
	server.PutSink(pulsetest.Sink(1, "hdmi", "HDMI Audio", 2))
	server.PutSink(pulsetest.Sink(3, "speakers", "Built-in Speakers", 4))
	server.PutSource(pulsetest.Source(10, "mic", "Microphone", native.InvalidIndex, ""))
	server.PutSource(pulsetest.Source(11, "line", "Line In", native.InvalidIndex, ""))
	server.SetDefaults("speakers", "mic")
	server.PutSinkInput(playback("Firefox", 4, 3))
	server.PutSinkInput(playback("mpv", 5, 3))
	server.PutSinkInput(playback("mpv", 6, 3))
	server.PutCard(native.CardInfo{
		Index: 7, Name: "headset", Props: native.PropList{"device.description": "Headset"}, ActiveProfile: "a2dp",
		Profiles: []native.CardProfile{{Name: "a2dp", Available: true}, {Name: "off", Available: true}},
	})
	backend, err := pulse.Connect(t.Context(), server.Addr())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = backend.Close() })
	dbustest.Session(t)
	conn := dbustest.SessionConn(t)
	shellbustest.Serve(t, conn, pulse.NewDaemon(backend).Export)
	return server, conn
}

func connect(t *testing.T) *dial.Connections {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return connections
}

func run(connections *dial.Connections, args string) clitest.Outcome {
	return clitest.Run(Noun(connections), append([]string{"audio"}, strings.Fields(args)...)...)
}

func TestTheCommandsOverAudio1(t *testing.T) {
	server, _ := serve(t)
	connections := connect(t)
	for _, step := range []struct {
		args, want string
		// shows is a command that prints then what args left.
		shows, then string
	}{
		{"volume 40", "40%\n", "volume", "40%\n"},
		{"volume -15", "25%\n", "volume", "25%\n"},
		{"mute on", "muted\n", "volume", "25%\tmuted\n"},
		{"mute toggle", "unmuted\n", "mute", "unmuted\n"},
		{"volume 30 --device hdmi", "30%\n", "volume --device hdmi", "30%\n"},
		{"mute on --device hdmi", "muted\n", "list", "-\tHDMI Audio\t30%\tyes\thdmi\n*\tBuilt-in Speakers\t25%\tno\tspeakers\n"},
		{"use hdmi", "HDMI Audio\n", "volume", "30%\tmuted\n"},
		{"volume 60 --input", "60%\n", "volume -i", "60%\n"},
		{"use line --input", "Line In\n", "list --input", "-\tMicrophone\t60%\tno\tmic\n*\tLine In\t100%\tno\tline\n"},
		{"volume 50 --app Firefox", "50%\n", "volume --app firefox", "50%\n"},
		{"volume +20 --app 8", "70%\n", "volume --app 8", "70%\n"},
		{"mute toggle --app 10", "muted\n", "mute --app 10", "muted\n"},
		{"move Firefox hdmi", "HDMI Audio\n", "apps", "8\tFirefox\t70%\tno\thdmi\n10\tmpv\t100%\tyes\tspeakers\n12\tmpv\t100%\tno\tspeakers\n"},
		{"profile Headset off", "off\n", "cards", "Headset\toff\theadset\n"},
	} {
		if got := run(connections, step.args); got != (clitest.Outcome{Out: step.want}) {
			t.Fatalf("%s: got %+v, want %q", step.args, got, step.want)
		}
		waittest.Until(t, func() bool { return run(connections, step.shows) == clitest.Outcome{Out: step.then} }, step.args+" to show as "+step.then)
	}
	for args, why := range map[string]string{
		"use nothing":            `no output is called "nothing"`,
		"profile headset stereo": `no profile "stereo"`,
		"volume 5 --app mpv":     "2 apps are called",
	} {
		if got := run(connections, args); got.Status != 1 || got.Out != "" || !strings.Contains(got.Err, why) {
			t.Errorf("%s: %+v, want a refusal with %q", args, got, why)
		}
	}
	server.SetDefaults("", "")
	for _, args := range []string{"status", "status --input"} {
		waittest.Until(t, func() bool {
			got := run(connections, args)
			return got.Status == 1 && strings.Contains(got.Err, "there is no default ")
		}, args+" to find nothing in use")
	}
}

func TestAWatchFollowsTheVolumeUntilTheShellLeaves(t *testing.T) {
	_, conn := serve(t)
	s, err := onAudio1(connect(t)).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetVolume(t.Context(), pulse.DeviceOutput, "", 40); err != nil {
		t.Fatal(err)
	}
	ended := false
	for devices, err := range s.Follow(t.Context(), pulse.DeviceOutput) {
		if err != nil {
			if !errors.Is(err, dbusx.ErrNotRunning) {
				t.Errorf("ended with %v, want ErrNotRunning", err)
			}
			ended = true
			break
		}
		switch now := inUse(devices); now.Volume.Volume {
		case 40:
			if _, err := s.SetVolume(t.Context(), pulse.DeviceOutput, "", 55); err != nil {
				t.Fatal(err)
			}
		case 55:
			_ = conn.Close()
		}
	}
	if !ended {
		t.Error("the watch ended without an error")
	}
}

func TestWithoutAShell(t *testing.T) {
	dbustest.Session(t)
	connections := connect(t)
	for _, args := range everything() {
		if got := run(connections, args); got.Status != 3 || got.Out != "" || !strings.Contains(got.Err, "is not running") {
			t.Errorf("%s: %+v, want status 3", args, got)
		}
	}
}
