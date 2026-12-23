package audio

import (
	"errors"
	"reflect"
	"testing"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/pulse/native"
	"github.com/stubbedev/lys/lib/pulse/pulsetest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/waittest"
)

// TestTheServiceOverAudio1 holds the adapter to the audio service itself,
// on a private bus over a fake sound server.
func TestTheServiceOverAudio1(t *testing.T) {
	server := pulsetest.New(t)
	server.PutSink(pulsetest.Sink(1, "hdmi", "HDMI Audio", 2))
	server.PutSink(pulsetest.Sink(3, "speakers", "Built-in Speakers", 4))
	server.PutSource(pulsetest.Source(10, "mic", "Microphone", native.InvalidIndex, ""))
	server.PutSource(pulsetest.Source(11, "line", "Line In", native.InvalidIndex, ""))
	server.SetDefaults("speakers", "mic")
	backend, err := pulse.Connect(t.Context(), server.Addr())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = backend.Close() })
	bus := dbustest.Start(t)
	bus.UseAsSessionBus(t)
	shellbustest.Serve(t, bus.Conn(t), pulse.NewDaemon(backend).Export)
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	s, err := onAudio1(connections).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	for d, devices := range [...][]Device{
		output: {{Name: "hdmi", Description: "HDMI Audio"}, {Name: "speakers", Description: "Built-in Speakers", Default: true}},
		input:  {{Name: "mic", Description: "Microphone", Default: true}, {Name: "line", Description: "Line In"}},
	} {
		d := direction(d)
		t.Run(d.String(), func(t *testing.T) {
			if got, err := s.Devices(t.Context(), d); err != nil || !reflect.DeepEqual(got, devices) {
				t.Errorf("devices: got %+v, %v; want %+v", got, err, devices)
			}
			if got, err := s.SetVolume(t.Context(), d, 40); err != nil || got != 40 {
				t.Errorf("set the volume: got %v, %v", got, err)
			}
			current := func(want func(Status) bool) func() bool {
				return func() bool {
					got, err := s.Current(t.Context(), d)
					return err == nil && want(got)
				}
			}
			waittest.Until(t, current(func(s Status) bool { return s.Volume == Volume{Volume: 40} && s.Description != "" && s.State != "" }), "the volume to be 40%")
			if got, err := s.AdjustVolume(t.Context(), d, -15); err != nil || int(got+0.5) != 25 {
				t.Errorf("adjust the volume: got %v, %v", got, err)
			}
			if err := s.SetMuted(t.Context(), d, true); err != nil {
				t.Errorf("mute: %v", err)
			}
			waittest.Until(t, current(func(s Status) bool { return s.Volume == Volume{Volume: 25, Muted: true} }), "the volume to be 25%, muted")
			if muted, err := s.ToggleMuted(t.Context(), d); err != nil || muted {
				t.Errorf("toggle the mute: got %v, %v", muted, err)
			}
			for _, device := range devices {
				if device.Default {
					continue
				}
				if err := s.Use(t.Context(), d, device.Name); err != nil {
					t.Errorf("use %s: %v", device.Name, err)
				}
				waittest.Until(t, current(func(s Status) bool { return s.Name == device.Name }), device.Name+" to be in use")
			}
			if err := s.Use(t.Context(), d, "nothing"); !errors.Is(err, dbusx.ErrNotFound) {
				t.Errorf("a device that is not there: got %v, want ErrNotFound", err)
			}
		})
	}

	server.SetDefaults("", "")
	for _, d := range []direction{output, input} {
		waittest.Until(t, func() bool {
			_, err := s.Current(t.Context(), d)
			return err != nil && err.Error() == "there is no default "+d.String()
		}, "no "+d.String()+" to be in use")
	}
}
