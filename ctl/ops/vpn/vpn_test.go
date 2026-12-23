package vpn

import (
	"context"
	"errors"
	"iter"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/ops/internal/nm"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// fakeManager has three VPNs of which one is up, keeping what was asked of
// it.
type fakeManager struct {
	vpns    []nm.Connection
	did     []string
	failure error
}

func newFakeManager() *fakeManager {
	return &fakeManager{vpns: []nm.Connection{
		{Name: "work", UUID: "u3", Kind: "vpn", State: "disconnected"},
		{Name: "home", UUID: "u1", Kind: "wireguard", State: "connected", Autoconnect: true},
		{Name: "lab", UUID: "u2", Kind: "wireguard", State: "disconnected"},
	}}
}

func (f *fakeManager) do(words ...string) error {
	f.did = append(f.did, strings.Join(words, " "))
	return f.failure
}

func (f *fakeManager) Connections(context.Context) ([]nm.Connection, error) {
	return slices.Clone(f.vpns), f.failure
}

func (f *fakeManager) Connect(_ context.Context, uuid string) error { return f.do("connect", uuid) }

func (f *fakeManager) Disconnect(_ context.Context, uuid string) error {
	return f.do("disconnect", uuid)
}

func (f *fakeManager) Follow(context.Context) iter.Seq2[[]nm.Connection, error] {
	return func(yield func([]nm.Connection, error) bool) {
		home, work := f.vpns[1], f.vpns[0]
		work.State = "connecting"
		down := home
		down.State = "disconnected"
		for _, vpns := range [][]nm.Connection{{home}, {home}, {home, work}, {down}} {
			if !yield(vpns, nil) {
				return
			}
		}
		if f.failure != nil {
			yield(nil, f.failure)
		}
	}
}

// fakeSignIns keeps the addresses it was given.
type fakeSignIns struct {
	uris    []string
	failure error
}

func (f *fakeSignIns) CompleteSignIn(_ context.Context, uri string) error {
	f.uris = append(f.uris, uri)
	return f.failure
}

func run(f *fakeManager, args ...string) clitest.Outcome {
	return clitest.Run(noun(clitest.Service[manager](f), clitest.Service[signIns](&fakeSignIns{})), append([]string{"vpn"}, args...)...)
}

func TestCommands(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want clitest.Outcome
		did  []string
	}{
		{args: []string{"status"}, want: clitest.Outcome{Out: "State\tconnected\nVPN\thome\n"}},
		{args: []string{"status", "--json"}, want: clitest.Outcome{Out: `{"state":"connected","active":[{"name":"home","uuid":"u1","kind":"wireguard","state":"connected","autoconnect":true}]}` + "\n"}},
		{args: []string{"watch"}, want: clitest.Outcome{Out: "connected\thome\nconnected\thome, work\ndisconnected\n"}},
		{args: []string{"list"}, want: clitest.Outcome{Out: "*\thome\tconnected\twireguard\tyes\tu1\n-\tlab\tdisconnected\twireguard\tno\tu2\n-\twork\tdisconnected\tvpn\tno\tu3\n"}},
		{args: []string{"show", "u3"}, want: clitest.Outcome{Out: "Name\twork\nState\tdisconnected\nKind\tvpn\nAutomatic\tno\nUUID\tu3\n"}},
		{args: []string{"connect", "work"}, want: clitest.Outcome{Out: "work\tconnected\n"}, did: []string{"connect u3"}},
		{args: []string{"connect", "home"}, want: clitest.Outcome{Out: "home\tconnected\n"}},
		{args: []string{"connect", "nowhere"}, want: clitest.Outcome{Status: 1, Err: "lysctl vpn connect: the fake service: no VPN is called \"nowhere\"\n"}},
		{args: []string{"disconnect", "home", "--json"}, want: clitest.Outcome{Out: `{"name":"home","uuid":"u1","kind":"wireguard","state":"disconnected","autoconnect":true}` + "\n"}, did: []string{"disconnect u1"}},
	} {
		fake := newFakeManager()
		if got := run(fake, tc.args...); got != tc.want {
			t.Errorf("%q: got %+v, want %+v", tc.args, got, tc.want)
		}
		if !slices.Equal(fake.did, tc.did) {
			t.Errorf("%q did %q, want %q", tc.args, fake.did, tc.did)
		}
	}
}

func TestTheStatusIsThatOfTheVPNThatIsFurthest(t *testing.T) {
	for states, want := range map[string]string{
		"":                                  "State\tdisconnected\nVPN\t\n",
		"disconnected":                      "State\tdisconnected\nVPN\t\n",
		"connecting disconnecting":          "State\tconnecting\nVPN\tconnecting, disconnecting\n",
		"connected connecting disconnected": "State\tconnected\nVPN\tconnected, connecting\n",
		"disconnected disconnecting":        "State\tdisconnecting\nVPN\tdisconnecting\n",
	} {
		fake := &fakeManager{}
		for state := range strings.FieldsSeq(states) {
			fake.vpns = append(fake.vpns, nm.Connection{Name: state, UUID: state, State: state})
		}
		if got := run(fake, "status"); got.Out != want || got.Status != 0 {
			t.Errorf("%q: got %+v, want %q", states, got, want)
		}
	}
	if got, want := run(&fakeManager{}, "status", "--json").Out, `{"state":"disconnected","active":[]}`+"\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := run(&fakeManager{}, "list").Out, ""; got != want {
		t.Errorf("no VPN: got %q, want %q", got, want)
	}
}

func TestASignInIsHandedOver(t *testing.T) {
	const uri = "globalprotectcallback:abc"
	fake := &fakeSignIns{}
	complete := func() clitest.Outcome {
		return clitest.Run(noun(clitest.Service[manager](newFakeManager()), clitest.Service[signIns](fake)), "vpn", "complete-sign-in", uri)
	}
	if got := complete(); got != (clitest.Outcome{}) || !slices.Equal(fake.uris, []string{uri}) {
		t.Errorf("got %+v and handed over %q", got, fake.uris)
	}
	fake.failure = errors.New("nobody waits")
	if got, want := complete(), (clitest.Outcome{Status: 1, Err: "lysctl vpn complete-sign-in: the fake service: nobody waits\n"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range [][]string{{"status"}, {"list"}, {"show", "work"}, {"connect", "work"}, {"disconnect", "work"}, {"watch"}} {
		fake := newFakeManager()
		fake.failure = errors.New("it is asleep")
		got, want := run(fake, args...), "lysctl vpn "+args[0]+": the fake service: it is asleep\n"
		if got.Status != 1 || got.Err != want {
			t.Errorf("%q: got %+v, want %q", args, got, want)
		}
	}
}

func TestEachCommandCompletesWhatItFits(t *testing.T) {
	for verb, want := range map[string]string{
		"show":       "home\twireguard\nlab\twireguard\nwork\tvpn\n:4\n",
		"connect":    "lab\twireguard\nwork\tvpn\n:4\n",
		"disconnect": "home\twireguard\n:4\n",
	} {
		got := clitest.Run(noun(clitest.Service[manager](newFakeManager()), clitest.Service[signIns](&fakeSignIns{})), "__complete", "vpn", verb, "")
		if got.Out != want {
			t.Errorf("%s: got %q, want %q", verb, got.Out, want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	for _, args := range [][]string{{"status"}, {"list"}, {"show", "home"}, {"watch"}} {
		got := clitest.Terminal.Run(noun(clitest.Service[manager](newFakeManager()), clitest.Service[signIns](&fakeSignIns{})), append([]string{"vpn"}, args...)...)
		clitest.Golden(t, args[0]+".golden", got.Out)
	}
}
