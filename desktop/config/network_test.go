package config

import (
	"io/fs"
	"path"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/resources"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

// Every icon the network module shows by default draws more than one
// shape, so none of them is Lucide's lone dot, which reads as a 2px
// speck at bar size.
func TestNetworkDefaultIconsAreMoreThanADot(t *testing.T) {
	d := DefaultsNetwork()
	requireMoreThanADot(t, append([]string{d.WifiDisabledIcon, d.WifiAcquiringIcon, d.WifiOfflineIcon, d.WifiConnectedIcon, d.NoInternetIcon, d.SignInIcon}, d.WifiSignalIcons...)...)
}

// requireMoreThanADot holds each name to a bundled icon drawing at
// least two shapes.
func requireMoreThanADot(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		svg, err := fs.ReadFile(resources.Icons, path.Join(resources.IconsDir, name+".svg"))
		if err != nil {
			t.Errorf("default icon %s is not bundled: %v", name, err)
			continue
		}
		if shapes := strings.Count(string(svg), "<path "); shapes < 2 {
			t.Errorf("default icon %s draws %d shape, want at least 2", name, shapes)
		}
	}
}

// A link that carries nothing or asks for a sign-in shows the icon its
// own key names, with no state, so a plain icon shows as it is.
func TestNetworkConnectivityIconChoices(t *testing.T) {
	for _, tc := range []struct {
		name string
		got  IconChoice
	}{
		{"no internet", DefaultsNetwork().NoInternetChoice()},
		{"sign-in", DefaultsNetwork().SignInChoice()},
		{"no internet configured", NetworkConfig{NoInternetIcon: "cloud-off"}.NoInternetChoice()},
		{"sign-in configured", NetworkConfig{SignInIcon: "web"}.SignInChoice()},
	} {
		if tc.got.Name == "" || tc.got.State != "" {
			t.Errorf("%s = %+v, want an icon name and no state", tc.name, tc.got)
		}
	}
	if got, want := DefaultsNetwork().NoInternetChoice(), (IconChoice{Name: symbolic.CloudOff}); got != want {
		t.Errorf("the default carrying-nothing icon = %+v, want %+v", got, want)
	}
	if got, want := DefaultsNetwork().SignInChoice(), (IconChoice{Name: symbolic.Globe}); got != want {
		t.Errorf("the default sign-in icon = %+v, want %+v", got, want)
	}
}

// A connected Wi-Fi's default icon climbs one arc per state, weakest
// first, on the one animated icon.
func TestNetworkDefaultSignalLadder(t *testing.T) {
	d := DefaultsNetwork()
	for s, want := range map[uint8]IconState{
		0: WifiZero, 24: WifiZero, 25: WifiLow, 49: WifiLow,
		50: WifiHigh, 74: WifiHigh, 75: WifiFull, 100: WifiFull, 255: WifiFull,
	} {
		if got := d.WifiSignalIcon(s); got != (IconChoice{Name: WifiAnimatedIcon, State: want}) {
			t.Errorf("WifiSignalIcon(%d) = %+v, want %s in %q", s, got, WifiAnimatedIcon, want)
		}
	}
}
