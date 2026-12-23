package vpn

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/network/networktest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/shell/service/vpnipc"
)

// lysctl runs commands on what is on the buses of the test.
func lysctl(t *testing.T, args ...string) clitest.Outcome {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return clitest.Run(Noun(connections), append([]string{"vpn"}, args...)...)
}

// TestTheServiceOverNetworkManager holds the adapter to a NetworkManager on
// a private bus.
func TestTheServiceOverNetworkManager(t *testing.T) {
	manager := networktest.Start(t)
	manager.Bus.UseAsSystemBus(t)
	manager.Save("u1", "work", "vpn")
	manager.Save("u2", "home", network.WireGuard)
	manager.Save("u3", "loop", "loopback")
	for _, tc := range []struct{ args, out string }{
		{"list", "-\thome\tdisconnected\twireguard\tyes\tu2\n-\twork\tdisconnected\tvpn\tyes\tu1\n"},
		{"status", "State\tdisconnected\nVPN\t\n"},
		{"connect work", "work\tconnected\n"},
		{"status", "State\tconnected\nVPN\twork\n"},
		{"disconnect work", "work\tdisconnected\n"},
		{"status --json", `{"state":"disconnected","active":[]}` + "\n"},
	} {
		if got := lysctl(t, strings.Fields(tc.args)...); got != (clitest.Outcome{Out: tc.out}) {
			t.Errorf("%s: got %+v, want %q", tc.args, got, tc.out)
		}
	}
	want := clitest.Outcome{Status: 1, Err: "lysctl vpn connect: NetworkManager: no VPN is called \"loop\"\n"}
	if got := lysctl(t, "connect", "loop"); got != want {
		t.Errorf("a connection that is no VPN: got %+v, want %+v", got, want)
	}
}

func TestNetworkManagerIsMissing(t *testing.T) {
	dbustest.Start(t).UseAsSystemBus(t)
	for _, verb := range []string{"status", "list", "watch"} {
		want := clitest.Outcome{Status: 3, Err: "lysctl vpn " + verb + ": NetworkManager is not running\n"}
		if got := lysctl(t, verb); got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}
}

// The sign-in goes to the shell on the session bus, with no NetworkManager
// needed for it.
func TestASignInReachesTheShell(t *testing.T) {
	const uri = "globalprotectcallback:abc"
	bus := dbustest.Start(t)
	bus.UseAsSessionBus(t)
	want := clitest.Outcome{Status: 3, Err: "lysctl vpn complete-sign-in: the VPN service is not running (lys-shell provides it)\n"}
	if got := lysctl(t, "complete-sign-in", uri); got != want {
		t.Errorf("without a shell: got %+v, want %+v", got, want)
	}
	var delivered dbustest.Var[[]string]
	shellbustest.Serve(t, bus.Conn(t), vpnipc.NewDaemon(func(uri string) bool {
		first := len(delivered.Load()) == 0
		delivered.Update(func(uris []string) []string { return append(uris, uri) })
		return first
	}).Export)
	if got := lysctl(t, "complete-sign-in", uri); got != (clitest.Outcome{}) {
		t.Errorf("a sign-in waits: got %+v", got)
	}
	if got := delivered.Load(); !slices.Equal(got, []string{uri}) {
		t.Errorf("the shell got %q", got)
	}
	want = clitest.Outcome{Status: 1, Err: "lysctl vpn complete-sign-in: the VPN service: no VPN sign-in waits for the browser\n"}
	if got := lysctl(t, "complete-sign-in", uri); got != want {
		t.Errorf("none waits: got %+v, want %+v", got, want)
	}
}
