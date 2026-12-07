package bar

import (
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/powersupply"

	"github.com/stubbedev/lys/shell/service/brightness"
)

// plainIcons gives every module whose icon follows a state its own plain
// icon per state, as a config written before the animated icons does.
func plainIcons() *config.Config {
	cfg := config.Defaults()
	n := &cfg.Network
	n.WifiDisabledIcon, n.WifiAcquiringIcon, n.WifiOfflineIcon, n.WifiConnectedIcon = "wifi-disabled", "wifi-acquiring", "wifi-offline", "wifi-connected"
	n.WifiSignalIcons = []string{"wifi-weak", "wifi-mid", "wifi-strong"}
	n.WiredConnectedIcon, n.WiredAcquiringIcon, n.WiredDisconnectedIcon = "wired-connected", "wired-acquiring", "wired-disconnected"
	cfg.Battery.LevelIcons = []string{"battery-empty", "battery-low", "battery-medium", "battery-full"}
	cfg.Battery.ChargingIcon, cfg.Battery.AlertIcon = "battery-charging", "battery-alert"
	cfg.Brightness.LevelIcons = []string{"sun-dim", "sun-medium", "sun"}
	cfg.Audio.SpeakerIcons = []string{"volume", "volume-1", "volume-2"}
	cfg.Audio.SpeakerIconMuted = "volume-x"
	b := &cfg.Bluetooth
	b.DisabledIcon, b.DisconnectedIcon, b.ConnectedIcon, b.SearchingIcon = "bt-off", "bt", "bt-connected", "bt-searching"
	cfg.Notification.IconName, cfg.Notification.IconUnread, cfg.Notification.IconDnd = "bell", "bell-dot", "bell-off"
	return cfg
}

// checkChoices runs every case on the defaults, where the module keeps
// its one animated icon and only the state follows, and on plainIcons,
// where the name follows as it always did, in the same state.
func checkChoices[S any](t *testing.T, animated string, cases []struct {
	name  string
	in    S
	plain string
	state config.IconState
}, pick func(*config.Config, S) config.IconChoice,
) {
	t.Helper()
	for _, tc := range cases {
		if got, want := pick(config.Defaults(), tc.in), (config.IconChoice{Name: animated, State: tc.state}); got != want {
			t.Errorf("%s on the defaults = %+v, want %+v", tc.name, got, want)
		}
		if got, want := pick(plainIcons(), tc.in), (config.IconChoice{Name: tc.plain, State: tc.state}); got != want {
			t.Errorf("%s on plain icons = %+v, want %+v", tc.name, got, want)
		}
	}
}

func TestBatteryIconChoices(t *testing.T) {
	discharging := func(pct float64) powersupply.Device {
		return powersupply.Device{Percentage: pct, State: powersupply.StateDischarging, IsPresent: true}
	}
	checkChoices(t, config.BatteryAnimatedIcon, []struct {
		name  string
		in    powersupply.Device
		plain string
		state config.IconState
	}{
		{"0%", discharging(0), "battery-empty", config.BatteryEmpty},
		{"24.9%", discharging(24.9), "battery-empty", config.BatteryEmpty},
		{"25%", discharging(25), "battery-low", config.BatteryLow},
		{"50%", discharging(50), "battery-medium", config.BatteryMedium},
		{"74.9%", discharging(74.9), "battery-medium", config.BatteryMedium},
		{"75%", discharging(75), "battery-full", config.BatteryFull},
		{"100%", discharging(100), "battery-full", config.BatteryFull},
		{"held at the charge limit", powersupply.Device{Percentage: 80, State: powersupply.StatePendingCharge, IsPresent: true}, "battery-full", config.BatteryFull},
		{"charging", powersupply.Device{Percentage: 10, State: powersupply.StateCharging, IsPresent: true}, "battery-charging", config.BatteryCharging},
		{"unknown", powersupply.Device{Percentage: 60, State: powersupply.StateUnknown, IsPresent: true}, "battery-alert", config.BatteryAlert},
		{"absent", powersupply.Device{State: powersupply.StateCharging}, "battery-alert", config.BatteryAlert},
	}, func(c *config.Config, d powersupply.Device) config.IconChoice { return batteryIcon(c.Battery, d) })
}

func TestBrightnessIconChoices(t *testing.T) {
	checkChoices(t, config.BrightnessAnimatedIcon, []struct {
		name  string
		in    float64
		plain string
		state config.IconState
	}{
		{"0%", 0, "sun-dim", config.BrightnessLow},
		{"33%", 33, "sun-dim", config.BrightnessLow},
		{"34%", 34, "sun-medium", config.BrightnessMedium},
		{"66%", 66, "sun-medium", config.BrightnessMedium},
		{"67%", 67, "sun", config.BrightnessHigh},
		{"100%", 100, "sun", config.BrightnessHigh},
	}, func(c *config.Config, pct float64) config.IconChoice {
		return brightnessIcon(c.Brightness, brightness.ControlManual, pct)
	})
	for _, cfg := range []*config.Config{config.Defaults(), plainIcons()} {
		if got := brightnessIcon(cfg.Brightness, brightness.ControlFollowing, 80); got != (config.IconChoice{Name: brightnessAutoIcon}) {
			t.Errorf("automatic brightness = %+v, want the automatic icon without a state", got)
		}
	}
}

func TestSpeakerIconChoices(t *testing.T) {
	type speaker struct {
		volume float64
		muted  bool
	}
	checkChoices(t, config.SpeakerAnimatedIcon, []struct {
		name  string
		in    speaker
		plain string
		state config.IconState
	}{
		{"0%", speaker{0, false}, "volume", config.SpeakerLow},
		{"33%", speaker{33, false}, "volume", config.SpeakerLow},
		{"34%", speaker{34, false}, "volume-1", config.SpeakerMedium},
		{"66%", speaker{66, false}, "volume-1", config.SpeakerMedium},
		{"67%", speaker{67, false}, "volume-2", config.SpeakerHigh},
		{"100%", speaker{100, false}, "volume-2", config.SpeakerHigh},
		{"muted", speaker{80, true}, "volume-x", config.SpeakerMuted},
	}, func(c *config.Config, s speaker) config.IconChoice {
		return speakerIcon(c.Audio, *device(s.volume, s.muted))
	})
}

func TestBluetoothIconChoices(t *testing.T) {
	searching := bluetooth.Snapshot{Available: true, Enabled: true, Discovering: true, Connected: []string{"a"}}
	checkChoices(t, config.BluetoothAnimatedIcon, []struct {
		name  string
		in    bluetooth.Snapshot
		plain string
		state config.IconState
	}{
		{"no adapter", bluetooth.Snapshot{}, "bt-off", config.BluetoothDisabled},
		{"powered off", bluetooth.Snapshot{Available: true, Discovering: true}, "bt-off", config.BluetoothDisabled},
		{"searching", searching, "bt-searching", config.BluetoothSearching},
		{"idle", bluetooth.Snapshot{Available: true, Enabled: true}, "bt", config.BluetoothDisconnected},
		{"connected", bluetooth.Snapshot{Available: true, Enabled: true, Connected: []string{"a"}}, "bt-connected", config.BluetoothConnected},
	}, func(c *config.Config, s bluetooth.Snapshot) config.IconChoice { return bluetoothIcon(c.Bluetooth, s) })
}

func TestNotificationIconChoices(t *testing.T) {
	type bell struct {
		count int
		dnd   bool
	}
	checkChoices(t, config.NotificationAnimatedIcon, []struct {
		name  string
		in    bell
		plain string
		state config.IconState
	}{
		{"dnd beats unread", bell{10, true}, "bell-off", config.NotificationDnd},
		{"dnd", bell{0, true}, "bell-off", config.NotificationDnd},
		{"unread", bell{3, false}, "bell-dot", config.NotificationUnread},
		{"idle", bell{0, false}, "bell", config.NotificationIdle},
	}, func(c *config.Config, b bell) config.IconChoice {
		return notificationIcon(c.Notification, b.count, b.dnd)
	})
}

func TestNetworkIconChoices(t *testing.T) {
	wifi := func(s network.Snapshot) network.Snapshot {
		s.Primary, s.HasWifi = network.ConnectionWifi, true
		return s
	}
	wired := func(s network.Status) network.Snapshot {
		return network.Snapshot{Primary: network.ConnectionWired, HasWired: true, Wired: s}
	}
	connected := func(strength uint8) network.Snapshot {
		return wifi(network.Snapshot{WifiEnabled: true, Wifi: network.StatusConnected, WifiStrength: strength})
	}
	checkChoices(t, config.WifiAnimatedIcon, []struct {
		name  string
		in    network.Snapshot
		plain string
		state config.IconState
	}{
		{"radio off", wifi(network.Snapshot{Wifi: network.StatusConnected}), "wifi-disabled", config.WifiDisabled},
		{"disconnected", wifi(network.Snapshot{WifiEnabled: true}), "wifi-offline", config.WifiOffline},
		{"connecting", wifi(network.Snapshot{WifiEnabled: true, Wifi: network.StatusConnecting}), "wifi-acquiring", config.WifiAcquiring},
		{"no primary", network.Snapshot{Primary: network.ConnectionNone}, "wifi-offline", config.WifiOffline},
		{"no card", network.Snapshot{Primary: network.ConnectionWifi}, "wifi-offline", config.WifiOffline},
		{"0%", connected(0), "wifi-weak", config.WifiZero},
		{"24%", connected(24), "wifi-weak", config.WifiZero},
		{"25%", connected(25), "wifi-weak", config.WifiLow},
		{"33%", connected(33), "wifi-mid", config.WifiLow},
		{"50%", connected(50), "wifi-mid", config.WifiHigh},
		{"66%", connected(66), "wifi-strong", config.WifiHigh},
		{"75%", connected(75), "wifi-strong", config.WifiFull},
		{"100%", connected(100), "wifi-strong", config.WifiFull},
	}, func(c *config.Config, s network.Snapshot) config.IconChoice {
		return networkDisplay(c.Network, s, network.VPNDisconnected).link
	})
	checkChoices(t, config.WiredAnimatedIcon, []struct {
		name  string
		in    network.Snapshot
		plain string
		state config.IconState
	}{
		{"connected", wired(network.StatusConnected), "wired-connected", config.WiredConnected},
		{"connecting", wired(network.StatusConnecting), "wired-acquiring", config.WiredAcquiring},
		{"disconnected", wired(network.StatusDisconnected), "wired-disconnected", config.WiredDisconnected},
		{"no port", network.Snapshot{Primary: network.ConnectionWired}, "wired-disconnected", config.WiredDisconnected},
	}, func(c *config.Config, s network.Snapshot) config.IconChoice {
		return networkDisplay(c.Network, s, network.VPNDisconnected).link
	})
	checkChoices(t, config.WifiAnimatedIcon, []struct {
		name  string
		in    network.VPNState
		plain string
		state config.IconState
	}{
		{"VPN connected", network.VPNConnected, "wifi-strong", "full-vpn"},
		{"VPN connecting", network.VPNConnecting, "wifi-strong", "full-vpn-connecting"},
		{"VPN failed", network.VPNFailed, "wifi-strong", config.WifiFull},
	}, func(c *config.Config, s network.VPNState) config.IconChoice {
		return networkDisplay(c.Network, connected(100), s).link
	})
	checkChoices(t, config.WiredAnimatedIcon, []struct {
		name  string
		in    network.VPNState
		plain string
		state config.IconState
	}{
		{"VPN connected", network.VPNConnected, "wired-connected", "connected-vpn"},
		{"VPN connecting", network.VPNConnecting, "wired-connected", "connected-vpn-connecting"},
		{"VPN off", network.VPNDisconnected, "wired-connected", config.WiredConnected},
	}, func(c *config.Config, s network.VPNState) config.IconChoice {
		return networkDisplay(c.Network, wired(network.StatusConnected), s).link
	})
}
