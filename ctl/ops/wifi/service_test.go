package wifi

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/service/network/networktest"
	"github.com/stubbedev/lys/lib/dbustest"
)

// lysctl runs commands on what is on the system bus of the test, with the
// passphrase on standard input.
func lysctl(t *testing.T, passphrase string) func(args ...string) clitest.Outcome {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return func(args ...string) clitest.Outcome {
		return clitest.Console{Input: passphrase + "\n"}.Run(Noun(connections), append([]string{"wifi"}, args...)...)
	}
}

func startNetworkManager(t *testing.T) *networktest.NetworkManager {
	t.Helper()
	nm := networktest.Start(t)
	nm.Bus.UseAsSystemBus(t)
	nm.AddWifi(
		networktest.AccessPoint{Name: "home", Strength: 70, Password: passphrase},
		networktest.AccessPoint{Name: "cafe", Strength: 40},
	)
	return nm
}

// TestTheServiceOverNetworkManager holds the adapter to a NetworkManager on
// a private bus.
func TestTheServiceOverNetworkManager(t *testing.T) {
	nm := startNetworkManager(t)
	run := lysctl(t, passphrase)
	for _, tc := range []struct {
		args string
		out  string
	}{
		{"status", "Wi-Fi\ton\nNetwork\t\nSignal\t\nSecurity\t\n"},
		{"list", "-\thome\tnew\t70%\twpa2\n-\tcafe\tnew\t40%\topen\n"},
		{"connect home --passphrase -", "home\tconnected\t70%\n"},
		{"status --json", `{"enabled":true,"network":{"name":"home","connected":true,"saved":true,"in_range":true,"security":"wpa2","signal":70,"frequency_mhz":2412}}` + "\n"},
		{"connect cafe", "cafe\tconnected\t40%\n"},
		{"scan", "*\tcafe\tconnected\t40%\topen\n-\thome\tsaved\t70%\twpa2\n"},
		{"connect home", "home\tconnected\t70%\n"},
		{"disconnect", "disconnected\n"},
		{"list", "-\thome\tsaved\t70%\twpa2\n-\tcafe\tsaved\t40%\topen\n"},
		{"forget home --yes", "forgot home\n"},
		{"power off", "off\n"},
		{"power", "off\n"},
	} {
		if got := run(strings.Fields(tc.args)...); got.Status != 0 || got.Out != tc.out {
			t.Errorf("%s: got %+v, want %q", tc.args, got, tc.out)
		}
	}
	if got := nm.Saved(); !slices.Equal(got, []string{"cafe"}) {
		t.Errorf("saved %q", got)
	}
}

func TestWhyANetworkIsNotJoined(t *testing.T) {
	nm := startNetworkManager(t)
	nm.SaveWifi("u1", "away", passphrase)
	run := lysctl(t, "wrong passphrase")
	const misused = "\nRun 'lysctl wifi connect --help' for how to use it.\n"
	for _, tc := range []struct {
		args   string
		status int
		err    string
	}{
		{"home", 2, "a secured network needs a password: \"home\"; give --passphrase -" + misused},
		{"home -p -", 1, "NetworkManager: wifi connection failed: the password was refused (reason 7)\n"},
		{"cafe -p -", 2, "--passphrase: an open network takes no password: \"cafe\"" + misused},
		{"nowhere", 1, "NetworkManager: the network is not in range: \"nowhere\"\n"},
		{"attic --hidden --security wpa2", 2, "a secured network needs a password: \"attic\"; give --passphrase -" + misused},
		{"attic --hidden", 1, "NetworkManager: wifi connection failed: the network is not in range (reason 53)\n"},
	} {
		want := clitest.Outcome{Status: tc.status, Err: "lysctl wifi connect: " + tc.err}
		got := run(append([]string{"connect"}, strings.Fields(tc.args)...)...)
		if got != want {
			t.Errorf("%s: got %+v, want %+v", tc.args, got, want)
		}
		if strings.Contains(got.Out+got.Err, "wrong passphrase") {
			t.Errorf("%s: the passphrase was printed", tc.args)
		}
	}
}

func TestWhatIsMissingIsSaid(t *testing.T) {
	t.Run("the service", func(t *testing.T) {
		dbustest.Start(t).UseAsSystemBus(t)
		for _, verb := range []string{"status", "watch"} {
			want := clitest.Outcome{Status: 3, Err: "lysctl wifi " + verb + ": NetworkManager is not running\n"}
			if got := lysctl(t, "")(verb); got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		}
	})
	t.Run("the device", func(t *testing.T) {
		networktest.Start(t).Bus.UseAsSystemBus(t)
		want := clitest.Outcome{Status: 1, Err: "lysctl wifi list: NetworkManager: this computer has no Wi-Fi\n"}
		if got := lysctl(t, "")("list"); got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})
	t.Run("the power", func(t *testing.T) {
		startNetworkManager(t)
		run := lysctl(t, "")
		run("power", "off")
		want := clitest.Outcome{Status: 1, Err: "lysctl wifi scan: NetworkManager: Wi-Fi is off; lysctl wifi power on turns it on\n"}
		if got := run("scan"); got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	})
}
