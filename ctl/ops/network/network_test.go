package network

import (
	"context"
	"errors"
	"iter"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/ops/internal/nm"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// fakeManager is a computer on Wi-Fi with a cable that is not plugged in,
// keeping what was asked of it.
type fakeManager struct {
	status      Status
	connections []nm.Connection
	airplane    bool
	proxy       network.Proxy
	did         []string
	failure     error
}

func newFakeManager() *fakeManager {
	return &fakeManager{
		status: Status{
			Connectivity: "full", Primary: "wifi", WifiEnabled: true,
			Wired: &Link{State: "disconnected"},
			Wifi: &Link{
				State: "connected", Network: "home", Signal: 77, FrequencyMHz: 5180, Address: "192.0.2.10",
				IPv6: "2001:db8::10", Gateway: "192.0.2.1", DNS: []string{"192.0.2.53", "192.0.2.54"}, HardwareAddress: "AA:01",
			},
		},
		connections: []nm.Connection{
			{Name: "work", UUID: "u3", Kind: "wireguard", State: "disconnected"},
			{Name: "home", UUID: "u1", Kind: "wifi", Network: "home", State: "connected", Autoconnect: true},
			{Name: "cable", UUID: "u4", Kind: "wired", State: "disconnected", Autoconnect: true},
			{Name: "cable", UUID: "u2", Kind: "wired", State: "disconnected", Autoconnect: true},
		},
	}
}

func (f *fakeManager) do(words ...string) error {
	f.did = append(f.did, strings.Join(words, " "))
	return f.failure
}

func (f *fakeManager) Status(context.Context) (Status, error) { return f.status, f.failure }

func (f *fakeManager) Follow(context.Context) iter.Seq2[Status, error] {
	return func(yield func(Status, error) bool) {
		for _, status := range []Status{f.status, f.status, {Connectivity: "none", Primary: "none"}} {
			if !yield(status, nil) {
				return
			}
		}
		if f.failure != nil {
			yield(Status{}, f.failure)
		}
	}
}

func onOff(on bool) string { return map[bool]string{true: "on", false: "off"}[on] }

func (f *fakeManager) Airplane(context.Context) (bool, error) { return f.airplane, f.failure }

func (f *fakeManager) SetAirplane(_ context.Context, on bool) error {
	return f.do("airplane", onOff(on))
}

func (f *fakeManager) Connections(context.Context) ([]nm.Connection, error) {
	return slices.Clone(f.connections), f.failure
}

func (f *fakeManager) Connect(_ context.Context, uuid string) error { return f.do("connect", uuid) }

func (f *fakeManager) Disconnect(_ context.Context, uuid string) error {
	return f.do("disconnect", uuid)
}

func (f *fakeManager) SetAutoconnect(_ context.Context, uuid string, on bool) error {
	return f.do("autoconnect", uuid, onOff(on))
}

func (f *fakeManager) Proxy(context.Context, string) (network.Proxy, error) {
	return f.proxy, f.failure
}

func (f *fakeManager) SetProxy(_ context.Context, uuid string, to network.Proxy) error {
	return f.do("proxy", uuid, proxyText(to))
}

func (f *fakeManager) Forget(_ context.Context, uuid string) error { return f.do("forget", uuid) }

func run(f *fakeManager, args ...string) clitest.Outcome {
	return clitest.Run(noun(clitest.Service[manager](f)), append([]string{"network"}, args...)...)
}

func TestCommands(t *testing.T) {
	const misused = "\nRun 'lysctl network proxy --help' for how to use it.\n"
	for _, tc := range []struct {
		args []string
		want clitest.Outcome
		did  []string
	}{
		{args: []string{"status"}, want: clitest.Outcome{Out: "Internet\tyes\nOver\twifi\nWired\tdisconnected\nWi-Fi\tconnected, home, 77%\nAddress\t192.0.2.10\nGateway\t192.0.2.1\nDNS\t192.0.2.53, 192.0.2.54\n"}},
		{args: []string{"status", "--json"}, want: clitest.Outcome{Out: `{"connectivity":"full","primary":"wifi","wired":{"state":"disconnected"},"wifi":{"state":"connected","network":"home","signal":77,"frequency_mhz":5180,"address":"192.0.2.10","ipv6":"2001:db8::10","gateway":"192.0.2.1","dns":["192.0.2.53","192.0.2.54"],"hardware_address":"AA:01"},"wifi_enabled":true}` + "\n"}},
		{args: []string{"watch"}, want: clitest.Outcome{Out: "connected\twifi\thome\t192.0.2.10\tfull\ndisconnected\tnone\tnone\n"}},

		{args: []string{"airplane"}, want: clitest.Outcome{Out: "off\n"}},
		{args: []string{"airplane", "toggle", "--json"}, want: clitest.Outcome{Out: `{"airplane":true}` + "\n"}, did: []string{"airplane on"}},

		{args: []string{"list"}, want: clitest.Outcome{Out: "-\tcable\tdisconnected\twired\tyes\tu2\n-\tcable\tdisconnected\twired\tyes\tu4\n*\thome\tconnected\twifi\tyes\tu1\n-\twork\tdisconnected\twireguard\tno\tu3\n"}},
		{args: []string{"show", "home", "--json"}, want: clitest.Outcome{Out: `{"name":"home","uuid":"u1","kind":"wifi","network":"home","state":"connected","autoconnect":true}` + "\n"}},
		{args: []string{"show", "u2"}, want: clitest.Outcome{Out: "Name\tcable\nState\tdisconnected\nKind\twired\nAutomatic\tyes\nUUID\tu2\n"}},
		{args: []string{"show", "cable"}, want: clitest.Outcome{Status: 1, Err: "lysctl network show: the fake service: 2 connections are called \"cable\"; name one of them by its UUID\n"}},
		{args: []string{"show", "nowhere"}, want: clitest.Outcome{Status: 1, Err: "lysctl network show: the fake service: no connection is called \"nowhere\"\n"}},

		{args: []string{"connect", "work"}, want: clitest.Outcome{Out: "work\tconnected\n"}, did: []string{"connect u3"}},
		{args: []string{"connect", "home"}, want: clitest.Outcome{Out: "home\tconnected\n"}},
		{args: []string{"disconnect", "home"}, want: clitest.Outcome{Out: "home\tdisconnected\n"}, did: []string{"disconnect u1"}},
		{args: []string{"autoconnect", "work"}, want: clitest.Outcome{Out: "off\n"}},
		{args: []string{"autoconnect", "work", "on", "--json"}, want: clitest.Outcome{Out: `{"autoconnect":true}` + "\n"}, did: []string{"autoconnect u3 on"}},

		{args: []string{"proxy", "home"}, want: clitest.Outcome{Out: "none\n"}},
		{args: []string{"proxy", "home", "none"}, want: clitest.Outcome{Out: "none\n"}, did: []string{"proxy u1 none"}},
		{args: []string{"proxy", "home", "auto"}, want: clitest.Outcome{Out: "auto\n"}, did: []string{"proxy u1 auto"}},
		{args: []string{"proxy", "home", "http://proxy.example/a.pac", "--json"}, want: clitest.Outcome{Out: `{"proxy":"http://proxy.example/a.pac"}` + "\n"}, did: []string{"proxy u1 http://proxy.example/a.pac"}},
		{args: []string{"proxy", "home", "proxy:8080"}, want: clitest.Outcome{Status: 2, Err: "lysctl network proxy: the PAC URL \"proxy:8080\": a PAC URL is an http://, https:// or file:// address" + misused}},

		{args: []string{"forget", "work", "--yes"}, want: clitest.Outcome{Out: "forgot work\n"}, did: []string{"forget u3"}},
	} {
		t.Run(tc.args[0], func(t *testing.T) {
			fake := newFakeManager()
			if got := run(fake, tc.args...); got != tc.want {
				t.Errorf("%q: got %+v, want %+v", tc.args, got, tc.want)
			}
			if !slices.Equal(fake.did, tc.did) {
				t.Errorf("%q did %q, want %q", tc.args, fake.did, tc.did)
			}
		})
	}
}

func TestTheStatusOfALink(t *testing.T) {
	for want, status := range map[string]Status{
		"Internet\tno\nOver\tnone\nWired\t\nWi-Fi\toff\nAddress\t\nGateway\t\nDNS\t\n":                                             {Connectivity: "none", Primary: "none", Wifi: &Link{State: "disconnected"}},
		"Internet\tafter a sign-in\nOver\twifi\nWired\t\nWi-Fi\tconnecting\nAddress\t\nGateway\t\nDNS\t\n":                         {Connectivity: "portal", Primary: "wifi", WifiEnabled: true, Wifi: &Link{State: "connecting"}},
		"Internet\tunknown\nOver\twired\nWired\tconnected, 1000 Mbit/s\nWi-Fi\t\nAddress\t192.0.2.10\nGateway\t192.0.2.1\nDNS\t\n": {Connectivity: "unknown", Primary: "wired", Wired: &Link{State: "connected", SpeedMbps: 1000, Address: "192.0.2.10", Gateway: "192.0.2.1"}},
	} {
		fake := newFakeManager()
		fake.status = status
		if got := run(fake, "status"); got.Out != want {
			t.Errorf("%+v: got %q, want %q", status, got.Out, want)
		}
	}
}

func TestForgettingIsAskedFirst(t *testing.T) {
	fake := newFakeManager()
	if got := run(fake, "forget", "work"); got.Status != 2 || len(fake.did) != 0 {
		t.Errorf("a script without --yes: got %+v and did %q", got, fake.did)
	}
	console := clitest.Terminal
	console.Input = "n\n"
	got := console.Run(noun(clitest.Service[manager](fake)), "network", "forget", "work")
	if got.Status != 4 || len(fake.did) != 0 || !strings.Contains(got.Err, "Forget the connection work and its password?") {
		t.Errorf("a person who says no: got %+v and did %q", got, fake.did)
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range [][]string{
		{"status"},
		{"airplane"},
		{"airplane", "on"},
		{"list"},
		{"show", "work"},
		{"connect", "work"},
		{"disconnect", "work"},
		{"autoconnect", "work", "on"},
		{"proxy", "work"},
		{"forget", "work", "--yes"},
	} {
		fake := newFakeManager()
		fake.failure = errors.New("it is asleep")
		want := clitest.Outcome{Status: 1, Err: "lysctl network " + args[0] + ": the fake service: it is asleep\n"}
		if got := run(fake, args...); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
	fake := newFakeManager()
	fake.failure = errors.New("it is asleep")
	if got := run(fake, "watch"); got.Status != 1 || got.Err != "lysctl network watch: the fake service: it is asleep\n" {
		t.Errorf("watch: got %+v", got)
	}
}

func TestEachCommandCompletesWhatItFits(t *testing.T) {
	for args, want := range map[string]string{
		"show":       "cable\twired\ncable\twired\nhome\twifi\nwork\twireguard\n:4\n",
		"connect":    "cable\twired\ncable\twired\nwork\twireguard\n:4\n",
		"disconnect": "home\twifi\n:4\n",
		"proxy home": "none\tConnect directly\nauto\tAsk the network\n:4\n",
	} {
		words := append(append([]string{"__complete", "network"}, strings.Fields(args)...), "")
		if got := clitest.Run(noun(clitest.Service[manager](newFakeManager())), words...); got.Out != want {
			t.Errorf("%s: got %q, want %q", args, got.Out, want)
		}
	}
}

func TestOnATerminal(t *testing.T) {
	for _, args := range [][]string{{"status"}, {"list"}, {"show", "home"}, {"watch"}} {
		got := clitest.Terminal.Run(noun(clitest.Service[manager](newFakeManager())), append([]string{"network"}, args...)...)
		clitest.Golden(t, args[0]+".golden", got.Out)
	}
}
