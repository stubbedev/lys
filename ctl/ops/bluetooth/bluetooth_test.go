package bluetooth

import (
	"context"
	"errors"
	"iter"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

const (
	headset = "AA:00"
	mouse   = "AA:01"
	speaker = "AA:02"
)

// fakeRadio is an adapter with a connected headset, a paired mouse and a
// new speaker, keeping what was asked of it.
type fakeRadio struct {
	state   State
	did     []string
	failure error
}

func newFakeRadio() *fakeRadio {
	battery, signal := 80, -52
	f := &fakeRadio{state: State{
		Status: Status{Powered: true, Name: "desk", Address: "00:11"},
		Devices: []Device{
			{Name: "Headset", Address: headset, Kind: "audio-headset", Connected: true, Paired: true, Trusted: true, Battery: &battery, Signal: &signal},
			{Name: "Mouse", Address: mouse, Paired: true},
			{Name: "Speaker", Address: speaker},
		},
	}}
	f.state.Connected = f.state.Devices[:1]
	return f
}

func (f *fakeRadio) do(words ...string) error {
	f.did = append(f.did, strings.Join(words, " "))
	return f.failure
}

func (f *fakeRadio) State(context.Context) (State, error) {
	state := f.state
	state.Devices = slices.Clone(state.Devices)
	return state, f.failure
}

func (f *fakeRadio) Follow(ctx context.Context) iter.Seq2[State, error] {
	return func(yield func(State, error) bool) {
		off := State{Name: "desk", Address: "00:11"}
		heard := off
		heard.Devices = []Device{{Name: "Passing Phone"}}
		for _, state := range []State{f.state, off, heard, f.state} {
			if !yield(state, nil) {
				return
			}
		}
		if f.failure != nil {
			yield(State{}, f.failure)
		}
	}
}

func onOff(on bool) string { return map[bool]string{true: "on", false: "off"}[on] }

func (f *fakeRadio) SetPowered(_ context.Context, on bool) error { return f.do("power", onOff(on)) }

func (f *fakeRadio) SetDiscoverable(_ context.Context, on bool) error {
	return f.do("discoverable", onOff(on))
}
func (f *fakeRadio) SetName(_ context.Context, name string) error { return f.do("name", name) }

func (f *fakeRadio) Scan(_ context.Context, d time.Duration) ([]Device, error) {
	return f.state.Devices[2:], f.do("scan", d.String())
}

func (f *fakeRadio) Connect(_ context.Context, address string) error {
	return f.do("connect", address)
}

func (f *fakeRadio) Disconnect(_ context.Context, address string) error {
	return f.do("disconnect", address)
}

func (f *fakeRadio) SetTrusted(_ context.Context, address string, trusted bool) error {
	return f.do("trust", address, onOff(trusted))
}

func (f *fakeRadio) Rename(_ context.Context, address, name string) error {
	return f.do("rename", address, name)
}

func (f *fakeRadio) Forget(_ context.Context, address string) error { return f.do("forget", address) }

func run(f *fakeRadio, args ...string) clitest.Outcome {
	return clitest.Run(noun(clitest.Service[radio](f)), append([]string{"bluetooth"}, args...)...)
}

func TestCommands(t *testing.T) {
	const misused = "\nRun 'lysctl bluetooth scan --help' for how to use it.\n"
	for _, tc := range []struct {
		args []string
		want clitest.Outcome
		did  []string
	}{
		{args: []string{"status"}, want: clitest.Outcome{Out: "Bluetooth\ton\nConnected\tHeadset\nName\tdesk\nDiscoverable\tno\nScanning\tno\nAddress\t00:11\n"}},
		{args: []string{"status", "--json"}, want: clitest.Outcome{Out: `{"powered":true,"name":"desk","address":"00:11","discoverable":false,"scanning":false,"connected":[{"name":"Headset","address":"AA:00","kind":"audio-headset","connected":true,"paired":true,"trusted":true,"battery":80,"signal_dbm":-52}]}` + "\n"}},

		{args: []string{"power"}, want: clitest.Outcome{Out: "on\n"}},
		{args: []string{"power", "on"}, want: clitest.Outcome{Out: "on\n"}, did: []string{"power on"}},
		{args: []string{"power", "toggle", "--json"}, want: clitest.Outcome{Out: `{"powered":false}` + "\n"}, did: []string{"power off"}},
		{args: []string{"discoverable"}, want: clitest.Outcome{Out: "off\n"}},
		{args: []string{"discoverable", "toggle", "--json"}, want: clitest.Outcome{Out: `{"discoverable":true}` + "\n"}, did: []string{"discoverable on"}},
		{args: []string{"name"}, want: clitest.Outcome{Out: "desk\n"}},
		{args: []string{"name", "sofa", "--json"}, want: clitest.Outcome{Out: `{"name":"sofa"}` + "\n"}, did: []string{"name sofa"}},

		{args: []string{"list"}, want: clitest.Outcome{Out: "*\tHeadset\tconnected\t80%\tAA:00\n-\tMouse\tpaired\t\tAA:01\n-\tSpeaker\tnew\t\tAA:02\n"}},
		{args: []string{"show", "headset"}, want: clitest.Outcome{Out: "Device\tHeadset\nState\tconnected\nBattery\t80%\nAddress\tAA:00\nTrusted\tyes\nKind\taudio-headset\nSignal\t-52 dBm\n"}},
		{args: []string{"show", "aa:02", "--json"}, want: clitest.Outcome{Out: `{"name":"Speaker","address":"AA:02","connected":false,"paired":false,"trusted":false}` + "\n"}},
		{args: []string{"show", "Phone"}, want: clitest.Outcome{Status: 1, Err: "lysctl bluetooth show: the fake service: no device is called \"Phone\"\n"}},

		{args: []string{"scan"}, want: clitest.Outcome{Out: "-\tSpeaker\tnew\t\tAA:02\n"}, did: []string{"scan 10s"}},
		{args: []string{"scan", "--for", "3s", "--json"}, want: clitest.Outcome{Out: `[{"name":"Speaker","address":"AA:02","connected":false,"paired":false,"trusted":false}]` + "\n"}, did: []string{"scan 3s"}},
		{args: []string{"scan", "--for", "1m"}, want: clitest.Outcome{Status: 2, Err: "lysctl bluetooth scan: 1m0s is not a time to listen for, which is at most 20s" + misused}},

		{args: []string{"connect", "speaker", "--json"}, want: clitest.Outcome{Out: `{"name":"Speaker","address":"AA:02","connected":true,"paired":true,"trusted":true}` + "\n"}, did: []string{"connect AA:02"}},
		{args: []string{"connect", "mouse", "--json"}, want: clitest.Outcome{Out: `{"name":"Mouse","address":"AA:01","connected":true,"paired":true,"trusted":false}` + "\n"}, did: []string{"connect AA:01"}},
		{args: []string{"connect", "Headset"}, want: clitest.Outcome{Out: "Headset\tconnected\t80%\n"}},
		{args: []string{"disconnect", "Headset"}, want: clitest.Outcome{Out: "Headset\tpaired\n"}, did: []string{"disconnect AA:00"}},
		{args: []string{"trust", "mouse"}, want: clitest.Outcome{Out: "off\n"}},
		{args: []string{"trust", "mouse", "toggle", "--json"}, want: clitest.Outcome{Out: `{"trusted":true}` + "\n"}, did: []string{"trust AA:01 on"}},
		{args: []string{"rename", "mouse", "Old Mouse"}, want: clitest.Outcome{Out: "Old Mouse\tpaired\n"}, did: []string{"rename AA:01 Old Mouse"}},

		{args: []string{"forget", "mouse", "--yes"}, want: clitest.Outcome{Out: "forgot Mouse\n"}, did: []string{"forget AA:01"}},
		{args: []string{"watch"}, want: clitest.Outcome{Out: "on\tHeadset\noff\non\tHeadset\n"}},
	} {
		t.Run(tc.args[0], func(t *testing.T) {
			fake := newFakeRadio()
			if got := run(fake, tc.args...); got != tc.want {
				t.Errorf("%q: got %+v, want %+v", tc.args, got, tc.want)
			}
			if !slices.Equal(fake.did, tc.did) {
				t.Errorf("%q did %q, want %q", tc.args, fake.did, tc.did)
			}
		})
	}
}

func TestForgettingIsAskedFirst(t *testing.T) {
	fake := newFakeRadio()
	if got := run(fake, "forget", "mouse"); got.Status != 2 || len(fake.did) != 0 {
		t.Errorf("a script without --yes: got %+v and did %q", got, fake.did)
	}
	console := clitest.Terminal
	console.Input = "n\n"
	got := console.Run(noun(clitest.Service[radio](fake)), "bluetooth", "forget", "mouse")
	if got.Status != 4 || len(fake.did) != 0 || !strings.Contains(got.Err, "Forget mouse and its pairing?") {
		t.Errorf("a person who says no: got %+v and did %q", got, fake.did)
	}
}

func TestAProgramThatConnectsADeviceAsksUnlessItIsTrusted(t *testing.T) {
	devices := []Device{
		{Name: "Headset", Address: headset, Connected: true, itself: "Headset"},
		{Name: "Mouse", Address: mouse, Paired: true, Trusted: true, itself: "Mouse"},
		{Name: "Pen", Address: "AA:03", Paired: true, itself: "Pen"},
		{Name: "K380", Address: "AA:04", Kind: "input-keyboard", itself: "K380"},
		{Name: "Ears", Address: "AA:05", Kind: "input-keyboard", itself: "K380"},
		{Name: "AA-06", Address: "AA:06"},
	}
	const pairs = "? From then on it connects without asking, and a keyboard or a mouse controls this computer."
	for i, want := range []string{
		"",
		"",
		`Connect "Pen" (AA:03)? It is paired, but not trusted.`,
		`Pair with "K380" (input-keyboard, AA:04)` + pairs,
		`Pair with "Ears", which calls itself "K380" (input-keyboard, AA:05)` + pairs,
		`Pair with "AA-06", which does not give its name (AA:06)` + pairs,
	} {
		fake := &fakeRadio{state: State{Devices: devices}}
		operations := noun(clitest.Service[radio](fake)).Operations()
		at := slices.IndexFunc(operations, func(o op.Operation) bool { return o.Verb == "connect" })
		call := operations[at].Call()
		if err := call.Decode([]byte(`{"device":"` + devices[i].Name + `"}`)); err != nil {
			t.Fatal(err)
		}
		if said, err := call.Consent(t.Context()); locale.In(said, locale.English()) != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", devices[i].Name, locale.In(said, locale.English()), err, want)
		}
		fake.state.Devices = slices.Clone(devices)
		fake.state.Devices[i].Name = "renamed"
		if _, err := call.Run(t.Context()); err != nil {
			t.Errorf("%s: another device than the one asked about: %v", devices[i].Name, err)
		}
		if devices[i].Connected != (len(fake.did) == 0) || len(fake.did) > 0 && fake.did[0] != "connect "+devices[i].Address {
			t.Errorf("%s: did %q", devices[i].Name, fake.did)
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range [][]string{
		{"status"},
		{"power"},
		{"power", "on"},
		{"discoverable", "off"},
		{"name"},
		{"name", "x"},
		{"list"},
		{"show", mouse},
		{"scan"},
		{"connect", mouse},
		{"disconnect", mouse},
		{"trust", mouse, "on"},
		{"rename", mouse, "x"},
		{"forget", mouse, "--yes"},
	} {
		fake := newFakeRadio()
		fake.failure = errors.New("the radio is dead")
		want := clitest.Outcome{Status: 1, Err: "lysctl bluetooth " + args[0] + ": the fake service: the radio is dead\n"}
		if got := run(fake, args...); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
	fake := newFakeRadio()
	fake.failure = errors.New("the radio is dead")
	if got := run(fake, "watch"); got.Status != 1 || got.Err != "lysctl bluetooth watch: the fake service: the radio is dead\n" {
		t.Errorf("watch: got %+v", got)
	}
}

func TestEachCommandCompletesTheDevicesItFits(t *testing.T) {
	for verb, want := range map[string]string{
		"show":       "AA:00\tHeadset\nAA:01\tMouse\nAA:02\tSpeaker\n:4\n",
		"connect":    "AA:01\tMouse\nAA:02\tSpeaker\n:4\n",
		"disconnect": "AA:00\tHeadset\n:4\n",
		"forget":     "AA:00\tHeadset\nAA:01\tMouse\n:4\n",
	} {
		got := clitest.Run(noun(clitest.Service[radio](newFakeRadio())), "__complete", "bluetooth", verb, "")
		if got.Out != want {
			t.Errorf("%s: got %q, want %q", verb, got.Out, want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	for _, args := range [][]string{{"status"}, {"list"}, {"show", "headset"}, {"watch"}} {
		got := clitest.Terminal.Run(noun(clitest.Service[radio](newFakeRadio())), append([]string{"bluetooth"}, args...)...)
		clitest.Golden(t, args[0]+".golden", got.Out)
	}
}
