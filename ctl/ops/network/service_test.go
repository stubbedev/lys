package network

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/service/network/networktest"
	"github.com/stubbedev/lys/desktop/service/rfkill"
	"github.com/stubbedev/lys/lib/dbustest"
)

// lysctl runs commands on what is on the system bus of the test and on the
// radios at the path.
func lysctl(t *testing.T, radios string) func(args ...string) clitest.Outcome {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return func(args ...string) clitest.Outcome {
		return clitest.Run(noun(onNetworkManager(connections, rfkill.New(radios))), append([]string{"network"}, args...)...)
	}
}

// TestTheServiceOverNetworkManager holds the adapter to a NetworkManager on
// a private bus.
func TestTheServiceOverNetworkManager(t *testing.T) {
	nm := networktest.Start(t)
	nm.Bus.UseAsSystemBus(t)
	nm.AddWired(1000)
	nm.AddWifi(networktest.AccessPoint{Name: "home", Strength: 70, Password: "correct horse"})
	nm.SaveWifi("u1", "home", "correct horse")
	nm.Save("u2", "loop", "loopback")
	run := lysctl(t, "")
	for _, tc := range []struct {
		args string
		out  string
	}{
		{"status --json", `{"connectivity":"full","primary":"wired","wired":{"state":"connected","speed_mbps":1000,"address":"192.0.2.10","gateway":"192.0.2.1","dns":["192.0.2.53"],"hardware_address":"AA:BB:CC:00:00:02"},"wifi":{"state":"disconnected"},"wifi_enabled":true}` + "\n"},
		{"list", "-\thome\tdisconnected\twifi\tyes\tu1\n-\tloop\tdisconnected\tloopback\tyes\tu2\n"},
		{"connect home", "home\tconnected\n"},
		{"show home --json", `{"name":"home","uuid":"u1","kind":"wifi","network":"home","state":"connected","autoconnect":true}` + "\n"},
		{"status", "Internet\tyes\nOver\twifi\nWired\tconnected, 1000 Mbit/s\nWi-Fi\tconnected, home, 70%\nAddress\t192.0.2.10\nGateway\t192.0.2.1\nDNS\t192.0.2.53\n"},
		{"autoconnect home off", "off\n"},
		{"autoconnect home", "off\n"},
		{"proxy home auto", "auto\n"},
		{"proxy home", "auto\n"},
		{"disconnect home", "home\tdisconnected\n"},
		{"show home", "Name\thome\nState\tdisconnected\nKind\twifi\nAutomatic\tno\nUUID\tu1\n"},
		{"forget home --yes", "forgot home\n"},
	} {
		if got := run(strings.Fields(tc.args)...); got.Status != 0 || got.Out != tc.out {
			t.Errorf("%s: got %+v, want %q", tc.args, got, tc.out)
		}
	}
	if got := nm.Saved(); !slices.Equal(got, []string{"loop"}) {
		t.Errorf("saved %q", got)
	}
}

func TestAConnectionThatDoesNotComeUpSaysWhy(t *testing.T) {
	nm := networktest.Start(t)
	nm.Bus.UseAsSystemBus(t)
	nm.AddWifi(networktest.AccessPoint{Name: "home", Strength: 70, Password: "correct horse"})
	nm.SaveWifi("u1", "home", "stale")
	want := clitest.Outcome{Status: 1, Err: "lysctl network connect: NetworkManager: it did not come up: credentials not provided\n"}
	if got := lysctl(t, "")("connect", "home"); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func radios(t *testing.T, events ...rfkill.Event) string {
	t.Helper()
	var kernel []byte
	for _, e := range events {
		wire := e.Encode()
		kernel = append(kernel, wire[:]...)
	}
	path := filepath.Join(t.TempDir(), "rfkill")
	if err := os.WriteFile(path, kernel, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAirplane(t *testing.T) {
	dbustest.Start(t).UseAsSystemBus(t)
	blocked := radios(t, rfkill.Event{Type: rfkill.TypeWLAN, Soft: true}, rfkill.Event{Index: 1, Type: rfkill.TypeBluetooth, Soft: true})
	if got := lysctl(t, blocked)("airplane"); got.Out != "on\n" {
		t.Errorf("every radio is off: got %+v", got)
	}
	one := radios(t, rfkill.Event{Type: rfkill.TypeWLAN}, rfkill.Event{Index: 1, Type: rfkill.TypeBluetooth, Soft: true})
	if got := lysctl(t, one)("airplane"); got.Out != "off\n" {
		t.Errorf("one radio is on: got %+v", got)
	}
	if got := lysctl(t, one)("airplane", "on"); got.Out != "on\n" {
		t.Errorf("turning it on: got %+v", got)
	}
	want := clitest.Outcome{Status: 1, Err: "lysctl network airplane: NetworkManager: this computer has no radio to turn off\n"}
	if got := lysctl(t, radios(t))("airplane", "on"); got != want {
		t.Errorf("without a radio: got %+v, want %+v", got, want)
	}
}

func TestNetworkManagerIsMissing(t *testing.T) {
	dbustest.Start(t).UseAsSystemBus(t)
	for _, verb := range []string{"status", "list", "watch"} {
		want := clitest.Outcome{Status: 3, Err: "lysctl network " + verb + ": NetworkManager is not running\n"}
		if got := lysctl(t, "")(verb); got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}
}
