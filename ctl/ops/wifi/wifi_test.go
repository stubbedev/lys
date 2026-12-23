package wifi

import (
	"context"
	"errors"
	"iter"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// fakeRadio is a radio on the network home, keeping what was asked of it.
type fakeRadio struct {
	state State
	// late is what only a scan finds.
	late    []Network
	did     []string
	failure error
}

func newFakeRadio() *fakeRadio {
	return &fakeRadio{
		state: State{Enabled: true, Networks: []Network{
			{Name: "home", Connected: true, Saved: true, InRange: true, Security: "wpa2", Signal: 77, FrequencyMHz: 5180},
			{Name: "cafe", InRange: true, Security: "open", Signal: 40, FrequencyMHz: 2412},
			{Name: "away", Saved: true},
		}},
		late: []Network{{Name: "late", InRange: true, Security: "wpa3", Signal: 20, FrequencyMHz: 2412}},
	}
}

func (f *fakeRadio) do(words ...string) error {
	f.did = append(f.did, strings.Join(words, " "))
	return f.failure
}

func (f *fakeRadio) State(context.Context) (State, error) {
	state := f.state
	state.Networks = slices.Clone(state.Networks)
	return state, f.failure
}

func (f *fakeRadio) Follow(context.Context) iter.Seq2[State, error] {
	return func(yield func(State, error) bool) {
		more := f.state
		more.Networks = append(slices.Clone(more.Networks), f.late...)
		for _, state := range []State{f.state, more, {}} {
			if !yield(state, nil) {
				return
			}
		}
		if f.failure != nil {
			yield(State{}, f.failure)
		}
	}
}

func (f *fakeRadio) SetEnabled(_ context.Context, on bool) error {
	return f.do("power", map[bool]string{true: "on", false: "off"}[on])
}

func (f *fakeRadio) Scan(context.Context) error {
	f.state.Networks = append(f.state.Networks, f.late...)
	return f.do("scan")
}

func (f *fakeRadio) Join(_ context.Context, name, passphrase string) error {
	return f.do("join", name, "with", passphrase)
}

func (f *fakeRadio) JoinHidden(_ context.Context, name string, security network.SecurityType, passphrase string) error {
	return f.do("join hidden", name, wordFor(security), "with", passphrase)
}

func (f *fakeRadio) Disconnect(context.Context) error { return f.do("disconnect") }

func (f *fakeRadio) Forget(_ context.Context, name string) error { return f.do("forget", name) }

const passphrase = "correct horse"

func run(f *fakeRadio, args ...string) clitest.Outcome {
	return clitest.Console{Input: passphrase + "\n"}.Run(noun(clitest.Service[radio](f)), append([]string{"wifi"}, args...)...)
}

func TestCommands(t *testing.T) {
	const misused = "\nRun 'lysctl wifi connect --help' for how to use it.\n"
	for _, tc := range []struct {
		args []string
		want clitest.Outcome
		did  []string
	}{
		{args: []string{"status"}, want: clitest.Outcome{Out: "Wi-Fi\ton\nNetwork\thome\nSignal\t77%\nSecurity\twpa2\n"}},
		{args: []string{"status", "--json"}, want: clitest.Outcome{Out: `{"enabled":true,"network":{"name":"home","connected":true,"saved":true,"in_range":true,"security":"wpa2","signal":77,"frequency_mhz":5180}}` + "\n"}},
		{args: []string{"watch"}, want: clitest.Outcome{Out: "on\thome\t77%\noff\n"}},
		{args: []string{"power"}, want: clitest.Outcome{Out: "on\n"}},
		{args: []string{"power", "toggle", "--json"}, want: clitest.Outcome{Out: `{"enabled":false}` + "\n"}, did: []string{"power off"}},

		{args: []string{"list"}, want: clitest.Outcome{Out: "*\thome\tconnected\t77%\twpa2\n-\tcafe\tnew\t40%\topen\n-\taway\tsaved\t\t\n"}},
		{args: []string{"scan"}, want: clitest.Outcome{Out: "*\thome\tconnected\t77%\twpa2\n-\tcafe\tnew\t40%\topen\n-\tlate\tnew\t20%\twpa3\n"}, did: []string{"scan"}},

		{args: []string{"connect", "cafe", "--json"}, want: clitest.Outcome{Out: `{"name":"cafe","connected":true,"saved":true,"in_range":true,"security":"open","signal":40,"frequency_mhz":2412}` + "\n"}, did: []string{"join cafe with "}},
		{args: []string{"connect", "home"}, want: clitest.Outcome{Out: "home\tconnected\t77%\n"}},
		{args: []string{"connect", "home", "--passphrase", "-"}, want: clitest.Outcome{Out: "home\tconnected\t77%\n"}, did: []string{"join home with " + passphrase}},
		{args: []string{"connect", "late", "-p", "-"}, want: clitest.Outcome{Out: "late\tconnected\t20%\n"}, did: []string{"scan", "join late with " + passphrase}},
		{args: []string{"connect", "away"}, want: clitest.Outcome{Out: "away\tconnected\n"}, did: []string{"scan", "join away with "}},
		{args: []string{"connect", "nowhere"}, want: clitest.Outcome{Status: 1, Err: "lysctl wifi connect: the fake service: the network is not in range: \"nowhere\"\n"}, did: []string{"scan"}},
		{args: []string{"connect", "cafe", "--passphrase", passphrase}, want: clitest.Outcome{Status: 2, Err: "lysctl wifi connect: --passphrase: a command line is no place for a secret; give - to be asked for it, or to read it from standard input" + misused}},
		{args: []string{"connect", "attic", "--hidden"}, want: clitest.Outcome{Out: "attic\tconnected\n"}, did: []string{"join hidden attic open with "}},
		{args: []string{"connect", "attic", "--hidden", "-p", "-"}, want: clitest.Outcome{Out: "attic\tconnected\n"}, did: []string{"join hidden attic wpa2 with " + passphrase}},
		{args: []string{"connect", "attic", "--hidden", "--security", "wpa3", "-p", "-", "--json"}, want: clitest.Outcome{Out: `{"name":"attic","connected":true,"saved":true,"in_range":false,"security":"wpa3"}` + "\n"}, did: []string{"join hidden attic wpa3 with " + passphrase}},
		{args: []string{"connect", "cafe", "--security", "wpa3"}, want: clitest.Outcome{Status: 2, Err: "lysctl wifi connect: only a hidden network does not tell how it is secured; say that it is hidden, or leave the security out" + misused}},

		{args: []string{"disconnect"}, want: clitest.Outcome{Out: "disconnected\n"}, did: []string{"disconnect"}},
		{args: []string{"disconnect", "--json"}, want: clitest.Outcome{Out: `{"enabled":true}` + "\n"}, did: []string{"disconnect"}},
		{args: []string{"forget", "away", "--yes"}, want: clitest.Outcome{Out: "forgot away\n"}, did: []string{"forget away"}},
		{args: []string{"forget", "cafe", "--yes"}, want: clitest.Outcome{Status: 1, Err: "lysctl wifi forget: the fake service: no saved network is called \"cafe\"\n"}},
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
	if got := run(fake, "forget", "home"); got.Status != 2 || len(fake.did) != 0 {
		t.Errorf("a script without --yes: got %+v and did %q", got, fake.did)
	}
	console := clitest.Terminal
	console.Input = "n\n"
	got := console.Run(noun(clitest.Service[radio](fake)), "wifi", "forget", "home")
	if got.Status != 4 || len(fake.did) != 0 || !strings.Contains(got.Err, "Forget the network home and its passphrase?") {
		t.Errorf("a person who says no: got %+v and did %q", got, fake.did)
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range [][]string{
		{"status"},
		{"power"},
		{"power", "on"},
		{"list"},
		{"scan"},
		{"connect", "cafe"},
		{"connect", "attic", "--hidden"},
		{"disconnect"},
		{"forget", "home", "--yes"},
	} {
		fake := newFakeRadio()
		fake.failure = errors.New("the radio is dead")
		want := clitest.Outcome{Status: 1, Err: "lysctl wifi " + args[0] + ": the fake service: the radio is dead\n"}
		if got := run(fake, args...); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
	fake := newFakeRadio()
	fake.failure = errors.New("the radio is dead")
	if got := run(fake, "watch"); got.Status != 1 || got.Err != "lysctl wifi watch: the fake service: the radio is dead\n" {
		t.Errorf("watch: got %+v", got)
	}
}

func TestEachCommandCompletesTheNetworksItFits(t *testing.T) {
	for args, want := range map[string]string{
		"connect":                           "cafe\topen\n:4\n",
		"forget":                            "home\twpa2\naway\n:4\n",
		"connect attic --hidden --security": "open\nwep\nwpa\nwpa2\nwpa3\n:4\n",
	} {
		words := append(append([]string{"__complete", "wifi"}, strings.Fields(args)...), "")
		if got := clitest.Run(noun(clitest.Service[radio](newFakeRadio())), words...); got.Out != want {
			t.Errorf("%s: got %q, want %q", args, got.Out, want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	for _, args := range [][]string{{"status"}, {"list"}, {"watch"}} {
		got := clitest.Terminal.Run(noun(clitest.Service[radio](newFakeRadio())), append([]string{"wifi"}, args...)...)
		clitest.Golden(t, args[0]+".golden", got.Out)
	}
}
