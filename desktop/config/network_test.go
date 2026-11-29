package config

import (
	"io/fs"
	"path"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/resources"
)

// Every Wi-Fi icon the network module shows by default draws more than
// one shape, so none of them is Lucide's lone dot, which reads as a
// 2px speck at bar size.
func TestNetworkDefaultWifiIconsAreMoreThanADot(t *testing.T) {
	d := DefaultsNetwork()
	icons := append([]string{d.WifiDisabledIcon, d.WifiAcquiringIcon, d.WifiOfflineIcon, d.WifiConnectedIcon}, d.WifiSignalIcons...)
	for _, name := range icons {
		svg, err := fs.ReadFile(resources.Icons, path.Join(resources.IconsDir, name+".svg"))
		if err != nil {
			t.Errorf("default Wi-Fi icon %s is not bundled: %v", name, err)
			continue
		}
		if shapes := strings.Count(string(svg), "<path "); shapes < 2 {
			t.Errorf("default Wi-Fi icon %s draws %d shape, want at least 2", name, shapes)
		}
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
