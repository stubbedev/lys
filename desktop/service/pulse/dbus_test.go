package pulse

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/pulse/native"
	"github.com/stubbedev/lys/lib/pulse/pulsetest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

// daemonFixture exports a daemon for a fixture service on a private
// bus and returns a CLI-side client on another connection.
func daemonFixture(t *testing.T) (*Client, *Service, *dbustest.Bus) {
	t.Helper()
	svc := connect(t, fixture(t))
	c, bus := serveDaemon(t, svc)
	return c, svc, bus
}

func serveDaemon(t *testing.T, svc *Service) (*Client, *dbustest.Bus) {
	t.Helper()
	bus := dbustest.Start(t)
	shellbustest.Serve(t, bus.Conn(t), NewDaemon(svc).Export)
	return NewClient(bus.Conn(t)), bus
}

func dbusFailure(t *testing.T, err error, name string) string {
	t.Helper()
	var derr dbus.Error
	if !errors.As(err, &derr) {
		t.Fatalf("err = %v (%T), want a dbus.Error", err, err)
	}
	if derr.Name != name {
		t.Errorf("error name = %s, want %s", derr.Name, name)
	}
	return derr.Error()
}

func deviceNamed(t *testing.T, c *Client, kind DeviceType, name string) DeviceState {
	t.Helper()
	devices, err := c.Devices(t.Context(), kind)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(devices, func(d DeviceState) bool { return d.Name == name || name == "" && d.Default })
	if i < 0 {
		t.Fatalf("the %ss %+v have no %q", kind, devices, name)
	}
	return devices[i]
}

func TestTheDaemonTellsWhatThereIs(t *testing.T) {
	srv := fixture(t)
	srv.PutCard(headset())
	unplugged := pulsetest.Sink(5, "hdmi", "HDMI", 6)
	unplugged.State = native.InvalidIndex
	srv.PutSink(unplugged)
	c, _ := serveDaemon(t, connect(t, srv))
	speakers := DeviceState{Name: "speakers", Description: "Speakers", Port: "speaker", State: StateRunning, Volume: 50, Default: true}
	headphones, hdmi := speakers, speakers
	headphones.Name, headphones.Description, headphones.Default = "headphones", "Headphones", false
	hdmi.Name, hdmi.Description, hdmi.State, hdmi.Default = "hdmi", "HDMI", StateOffline, false
	if got, err := c.Devices(t.Context(), DeviceOutput); err != nil || !reflect.DeepEqual(got, []DeviceState{speakers, headphones, hdmi}) {
		t.Errorf("outputs: got %+v, %v", got, err)
	}
	inputs, err := c.Devices(t.Context(), DeviceInput)
	if err != nil || len(inputs) != 3 || inputs[2].Name != "mic" || !inputs[2].Default || inputs[2].State != StateSuspended || inputs[2].Port != "" || inputs[0].Default {
		t.Errorf("inputs: got %+v, %v", inputs, err)
	}
	streams, err := c.Streams(t.Context())
	want := []StreamState{
		{ID: 80, Direction: DeviceOutput, App: "Firefox", Device: "speakers", Volume: 100},
		{ID: 101, Direction: DeviceInput, App: "OBS", Device: "mic", Volume: 100},
	}
	if err != nil || !slices.Equal(streams, want) {
		t.Errorf("streams: got %+v, %v; want %+v", streams, err, want)
	}
	cards, err := c.Cards(t.Context())
	if err != nil || len(cards) != 1 || cards[0].Index != 7 || cards[0].Description != "Headset" || cards[0].Active != "a2dp-sink" || len(cards[0].Profiles) != 3 {
		t.Errorf("cards: got %+v, %v", cards, err)
	}
}

func TestADeviceIsSetByNameAndToldOnceTheCallReturns(t *testing.T) {
	c, _, _ := daemonFixture(t)
	ctx := t.Context()
	for _, tc := range []struct {
		kind         DeviceType
		used, second string
	}{{DeviceOutput, "speakers", "headphones"}, {DeviceInput, "mic", "speakers.monitor"}} {
		t.Run(string(tc.kind), func(t *testing.T) {
			volume := func(device string, want float64) {
				t.Helper()
				if got := deviceNamed(t, c, tc.kind, device); !near(got.Volume, want) {
					t.Errorf("%q is told at %v, want %v", device, got.Volume, want)
				}
			}
			if got, err := c.SetVolume(ctx, tc.kind, "", 130); err != nil || got != 100 {
				t.Errorf("set to 130: got %v, %v; want 100", got, err)
			}
			volume("", 100)
			if got, err := c.SetVolume(ctx, tc.kind, tc.second, 20); err != nil || got != 20 {
				t.Errorf("set another: got %v, %v", got, err)
			}
			volume(tc.used, 100)
			volume(tc.second, 20)
			for _, want := range []float64{75, 50, 25, 0, 0} {
				if got, err := c.AdjustVolume(ctx, tc.kind, "", -25); err != nil || !near(got, want) {
					t.Errorf("adjust: got %v, %v; want %v", got, err, want)
				}
			}
			volume(tc.used, 0)

			for _, want := range []bool{true, false} {
				if muted, err := c.ToggleMuted(ctx, tc.kind, ""); err != nil || muted != want {
					t.Errorf("toggle the mute: got %v, %v; want %v", muted, err, want)
				}
			}
			if err := c.SetMuted(ctx, tc.kind, tc.second, true); err != nil {
				t.Error(err)
			}
			if !deviceNamed(t, c, tc.kind, tc.second).Muted || deviceNamed(t, c, tc.kind, tc.used).Muted {
				t.Error("muting one device by name muted another")
			}

			if err := c.SetDefault(ctx, tc.kind, tc.second); err != nil {
				t.Error(err)
			}
			if got := deviceNamed(t, c, tc.kind, ""); got.Name != tc.second {
				t.Errorf("%s is the default, want %s", got.Name, tc.second)
			}
		})
	}
}

func TestAStreamIsSetByID(t *testing.T) {
	c, _, _ := daemonFixture(t)
	ctx := t.Context()
	streams, err := c.Streams(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for i, to := range []string{"headphones", "speakers.monitor"} {
		id := streams[i].ID
		if got, err := c.SetStreamVolume(ctx, id, 30); err != nil || got != 30 {
			t.Errorf("set the volume of %d: got %v, %v", id, got, err)
		}
		if err := c.SetStreamMuted(ctx, id, true); err != nil {
			t.Error(err)
		}
		if err := c.MoveStream(ctx, id, to); err != nil {
			t.Error(err)
		}
		now, err := c.Streams(ctx)
		if err != nil || !near(now[i].Volume, 30) || !now[i].Muted || now[i].Device != to {
			t.Errorf("stream %d is %+v, %v; want it at 30, muted, on %s", id, now, err, to)
		}
	}
	if now, _ := c.Streams(ctx); now[0].Device != "headphones" {
		t.Errorf("moving a recording moved the playback to %s", now[0].Device)
	}
}

func TestAStreamWithoutAVolumeOfItsOwnIsUnavailable(t *testing.T) {
	srv := fixture(t)
	fixed := playback(60, 1)
	fixed.VolumeWritable = false
	srv.PutSinkInput(fixed)
	c, _ := serveDaemon(t, connect(t, srv))
	if _, err := c.SetStreamVolume(t.Context(), 120, 10); !errors.Is(err, dbusx.ErrUnavailable) {
		t.Errorf("got %v, want ErrUnavailable", err)
	}
}

func TestACardProfileIsSet(t *testing.T) {
	srv := fixture(t)
	srv.PutCard(headset())
	c, _ := serveDaemon(t, connect(t, srv))
	if err := c.SetCardProfile(t.Context(), 7, "headset-head-unit"); err != nil {
		t.Fatal(err)
	}
	if card, _ := srv.Card(7); card.ActiveProfile != "headset-head-unit" {
		t.Errorf("the server's card is on %q", card.ActiveProfile)
	}
	if cards, err := c.Cards(t.Context()); err != nil || cards[0].Active != "headset-head-unit" {
		t.Errorf("the card is told as %+v, %v", cards, err)
	}
}

func TestWhatIsNotThereIsNotFound(t *testing.T) {
	srv := fixture(t)
	srv.PutCard(headset())
	srv.SetDefaults("", "gone")
	c, _ := serveDaemon(t, connect(t, srv))
	ctx := t.Context()
	volume := func(_ float64, err error) error { return err }
	toggle := func(_ bool, err error) error { return err }
	for want, errs := range map[string][]error{
		"there is no default output": {
			volume(c.SetVolume(ctx, DeviceOutput, "", 1)), volume(c.AdjustVolume(ctx, DeviceOutput, "", 1)),
			c.SetMuted(ctx, DeviceOutput, "", true), toggle(c.ToggleMuted(ctx, DeviceOutput, "")), c.SetDefault(ctx, DeviceOutput, ""),
			c.MoveStream(ctx, 80, ""),
		},
		"there is no default input": {
			volume(c.SetVolume(ctx, DeviceInput, "", 1)), volume(c.AdjustVolume(ctx, DeviceInput, "", 1)),
			c.SetMuted(ctx, DeviceInput, "", true), toggle(c.ToggleMuted(ctx, DeviceInput, "")), c.SetDefault(ctx, DeviceInput, ""),
		},
		`no output is called "mic"`: {
			volume(c.SetVolume(ctx, DeviceOutput, "mic", 1)), c.SetDefault(ctx, DeviceOutput, "mic"), c.MoveStream(ctx, 80, "mic"),
		},
		`no input is called "speakers"`: {
			c.SetDefault(ctx, DeviceInput, "speakers"), c.MoveStream(ctx, 101, "speakers"),
		},
		"no stream has the id 81": {
			volume(c.SetStreamVolume(ctx, 81, 1)), c.SetStreamMuted(ctx, 81, true), c.MoveStream(ctx, 81, "speakers"),
		},
		"no card has the index 9": {c.SetCardProfile(ctx, 9, "off")},
		`has no profile "nope"`:   {c.SetCardProfile(ctx, 7, "nope")},
	} {
		for i, err := range errs {
			if msg := dbusFailure(t, err, dbusx.NameNotFound); !errors.Is(err, dbusx.ErrNotFound) || !strings.Contains(msg, want) {
				t.Errorf("call %d failed with %q, want %q", i, msg, want)
			}
		}
	}
	for _, kind := range []DeviceType{DeviceOutput, DeviceInput} {
		devices, err := c.Devices(ctx, kind)
		if err != nil || slices.ContainsFunc(devices, DeviceState.IsDefault) {
			t.Errorf("the %ss are %+v, %v; want none marked as the default", kind, devices, err)
		}
	}
}

func TestAVolumeThatIsNoNumberIsMalformed(t *testing.T) {
	c, _, _ := daemonFixture(t)
	if _, err := c.SetVolume(t.Context(), DeviceOutput, "", math.NaN()); !errors.Is(err, dbusx.ErrInvalidArgs) {
		t.Errorf("a volume of NaN = %v, want ErrInvalidArgs", err)
	}
	if got := deviceNamed(t, c, DeviceOutput, ""); got.Volume != 50 {
		t.Errorf("it set the volume to %v", got.Volume)
	}
}

func TestAClientFollowsWhatChanges(t *testing.T) {
	srv := fixture(t)
	c, _ := serveDaemon(t, connect(t, srv))
	outputs := dbusxtest.Following(t, func(ctx context.Context, handle func([]DeviceState), failed func(error)) (*dbusx.Watch, error) {
		return c.FollowDevices(ctx, DeviceOutput, handle, failed)
	})
	streams := dbusxtest.Following(t, c.FollowStreams)
	cards := dbusxtest.Following(t, c.FollowCards)
	if got := waittest.For(t, outputs, "the outputs now"); len(got) != 2 {
		t.Errorf("the outputs now are %+v", got)
	}
	if got := waittest.For(t, streams, "the streams now"); len(got) != 2 {
		t.Errorf("the streams now are %+v", got)
	}
	if got := waittest.For(t, cards, "the cards now"); len(got) != 0 {
		t.Errorf("the cards now are %+v", got)
	}
	srv.PutSink(pulsetest.Sink(5, "hdmi", "HDMI", 6))
	if got := waittest.For(t, outputs, "the new output"); len(got) != 3 {
		t.Errorf("the outputs then are %+v", got)
	}
	srv.RemoveSinkInput(40)
	if got := waittest.For(t, streams, "the ended stream"); len(got) != 1 {
		t.Errorf("the streams then are %+v", got)
	}
	srv.PutCard(headset())
	if got := waittest.For(t, cards, "the new card"); len(got) != 1 {
		t.Errorf("the cards then are %+v", got)
	}
}

// TestADragIsNotASignalForEachFrame counts what a second of dragging a
// slider at 60 frames sends within one pace.
func TestADragIsNotASignalForEachFrame(t *testing.T) {
	svc := connect(t, fixture(t))
	bus := dbustest.Start(t)
	server := bus.Conn(t)
	shellbustest.Serve(t, server, newDaemon(svc, time.Hour).Export)
	client := bus.Conn(t)
	signals, _ := dbusxtest.Signals(t, client, 200, dbus.WithMatchObjectPath(Address.Path))
	c := NewClient(client)
	for i := range 60 {
		if _, err := c.SetVolume(t.Context(), DeviceOutput, "", float64(i)); err != nil {
			t.Fatal(err)
		}
	}
	waittest.For(t, signals, "the start of the drag announced")
	if got := deviceNamed(t, c, DeviceOutput, ""); !near(got.Volume, 59) {
		t.Errorf("read %v after the drag, want 59", got.Volume)
	}
	if len(signals) > 0 {
		t.Errorf("60 frames sent %d signals after the first within one pace, want none", len(signals))
	}
}

func TestWhatNobodyIsToldOfAnnouncesNothing(t *testing.T) {
	srv := fixture(t)
	svc := connect(t, srv)
	bus := dbustest.Start(t)
	shellbustest.Serve(t, bus.Conn(t), newDaemon(svc, 0).Export)
	client := bus.Conn(t)
	signals, _ := dbusxtest.Signals(t, client, 200, dbus.WithMatchObjectPath(Address.Path))
	for i := range 30 {
		playing := playback(40, 1)
		playing.Props = native.PropList{"application.name": "Firefox", "media.title": "Song " + strconv.Itoa(i)}
		srv.PutSinkInput(playing)
	}
	waittest.Until(t, func() bool { return svc.PlaybackStreams()[0].Media.Title == "Song 29" }, "the last title")
	if _, err := NewClient(client).SetVolume(t.Context(), DeviceOutput, "", 10); err != nil {
		t.Fatal(err)
	}
	announced := waittest.For(t, signals, "the volume announced")
	if changed := announced.Body[1].(map[string]dbus.Variant); len(changed) != 1 || changed[outputs.Name].Value() == nil {
		t.Errorf("30 changes of a title announced %v first, want only the volume set after them", changed)
	}
}

func TestTheInterfaceIsReadOnlyAndDescribesItself(t *testing.T) {
	_, _, bus := daemonFixture(t)
	obj := bus.Conn(t).Object(Address.Name, Address.Path)
	err := obj.Call(dbusx.PropertiesInterface+".Set", 0, Interface, "Outputs", dbus.MakeVariant([]DeviceState{})).Err
	if dbusxtest.ErrorName(err) != dbusx.NamePropertyReadOnly {
		t.Errorf("Set = %v, want PropertyReadOnly", err)
	}
	var xml string
	if err := obj.Call(dbusx.IntrospectableInterface+".Introspect", 0).Store(&xml); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`name="Outputs" type="a(ssssdbb)"`, `name="Inputs" type="a(ssssdbb)"`, `name="Streams" type="a(usssdb)"`, `name="Cards" type="a(usssas)"`,
		`name="SetOutputVolume"`, `name="MoveStream"`,
	} {
		if !strings.Contains(xml, want) {
			t.Errorf("introspection lacks %s:\n%s", want, xml)
		}
	}
	if strings.Contains(xml, `name="Export"`) {
		t.Error("a method of the daemon itself is on the bus")
	}
}

func TestDaemonSurfacesServerErrors(t *testing.T) {
	srv := fixture(t)
	c, _ := serveDaemon(t, connect(t, srv))
	srv.FailNext(native.CmdSetSinkMute, native.ErrAccess)
	msg := dbusFailure(t, c.SetMuted(t.Context(), DeviceOutput, "", true), dbusx.NameFailed)
	if !strings.Contains(msg, "Access denied") {
		t.Errorf("message = %q", msg)
	}
}

func TestWithoutASoundServerEveryCallIsUnavailable(t *testing.T) {
	srv := fixture(t)
	svc := connect(t, srv)
	c, _ := serveDaemon(t, svc)
	srv.Close()
	waittest.Until(t, func() bool { return len(svc.OutputDevices()) == 0 }, "the connection to be lost")
	for call, err := range map[string]error{
		"SetDefault":     c.SetDefault(t.Context(), DeviceOutput, "headphones"),
		"SetMuted":       c.SetMuted(t.Context(), DeviceInput, "", true),
		"SetStreamMuted": c.SetStreamMuted(t.Context(), 80, true),
		"SetCardProfile": c.SetCardProfile(t.Context(), 7, "off"),
	} {
		if !errors.Is(err, dbusx.ErrUnavailable) || errors.Is(err, dbusx.ErrNotRunning) || errors.Is(err, dbusx.ErrNotFound) {
			t.Errorf("%s with no sound server = %v, want ErrUnavailable", call, err)
		}
	}
	waittest.Until(t, func() bool {
		outputs, err := c.Devices(t.Context(), DeviceOutput)
		return err == nil && len(outputs) == 0
	}, "no output to be told")
}

func TestWithoutTheServiceItIsNotRunning(t *testing.T) {
	c := NewClient(dbustest.Start(t).Conn(t))
	if err := c.SetMuted(t.Context(), DeviceOutput, "", true); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("SetMuted = %v, want ErrNotRunning", err)
	}
	if _, err := c.Devices(t.Context(), DeviceOutput); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("Devices = %v, want ErrNotRunning", err)
	}
}
