package config

// NetworkConfig configures the network module.
//
// Network connection status with a dropdown for switching connections.
//
// Each icon is also put in the state it stands for: a Wi-Fi icon in
// `disabled`, `offline`, `acquiring` or the signal's `zero`, `low`,
// `high` or `full`, a wired icon in `connected`, `acquiring` or
// `disconnected`, and a VPN icon in `connected`, `connecting` or
// `disconnected`. The defaults are one animated icon for each that
// declares its states, so a change animates; an icon without states
// ignores them.
type NetworkConfig struct {
	// Wi-Fi icon when disabled.
	WifiDisabledIcon string `cfg:"wifi-disabled-icon"`
	// Wi-Fi icon when connecting.
	WifiAcquiringIcon string `cfg:"wifi-acquiring-icon"`
	// Wi-Fi icon when disconnected.
	WifiOfflineIcon string `cfg:"wifi-offline-icon"`
	// Wi-Fi icon when connected but signal strength unavailable.
	WifiConnectedIcon string `cfg:"wifi-connected-icon"`
	// Wi-Fi signal strength icons from weak to excellent.
	//
	// The signal percentage maps to the icons in equal steps: with three,
	// 0-32% uses icons\[0\], 33-65% uses icons\[1\] and the rest icons\[2\].
	WifiSignalIcons []string `cfg:"wifi-signal-icons"`
	// Wired icon when connected.
	WiredConnectedIcon string `cfg:"wired-connected-icon"`
	// Wired icon when connecting.
	WiredAcquiringIcon string `cfg:"wired-acquiring-icon"`
	// Wired icon when disconnected.
	WiredDisconnectedIcon string `cfg:"wired-disconnected-icon"`
	// Display border around button.
	BorderShow bool `cfg:"border-show"`
	// Border color token.
	BorderColor ColorValue `cfg:"border-color"`
	// Display module icon.
	IconShow bool `cfg:"icon-show"`
	// Show the module's state in a tooltip on hover.
	Tooltip bool `cfg:"tooltip"`
	// Icon foreground color. Auto selects based on variant for contrast.
	IconColor ColorValue `cfg:"icon-color"`
	// Icon container background color token.
	IconBgColor ColorValue `cfg:"icon-bg-color"`
	// Display connection label (SSID for Wi-Fi, "Wired" for ethernet).
	LabelShow bool `cfg:"label-show"`
	// Label text color token.
	LabelColor ColorValue `cfg:"label-color"`
	// Max label characters before truncation with ellipsis. Set to 0 to disable.
	LabelMaxLength uint32 `cfg:"label-max-length"`
	// Button background color token.
	ButtonBgColor ColorValue `cfg:"button-bg-color"`
	// Icon when a VPN is connected.
	VpnConnectedIcon string `cfg:"vpn-connected-icon"`
	// Icon while a VPN connection is in flight.
	VpnConnectingIcon string `cfg:"vpn-connecting-icon"`
	// Icon when a VPN is configured but disconnected.
	VpnDisconnectedIcon string `cfg:"vpn-disconnected-icon"`
	// When the VPN state replaces the Wi-Fi/wired icon.
	//
	// `auto` shows it only once NetworkManager holds a VPN profile, so adding
	// the key changes nothing on a machine with no VPN.
	VpnShow VpnShow `cfg:"vpn-show"`
	// Action on left click.
	LeftClick ClickAction `cfg:"left-click"`
	// Action on right click.
	RightClick ClickAction `cfg:"right-click"`
	// Action on middle click.
	MiddleClick ClickAction `cfg:"middle-click"`
	// Action on scroll up.
	ScrollUp ClickAction `cfg:"scroll-up"`
	// Action on scroll down.
	ScrollDown ClickAction `cfg:"scroll-down"`
}

// DefaultsNetwork returns the schema defaults.
func DefaultsNetwork() NetworkConfig {
	return NetworkConfig{
		WifiDisabledIcon:      WifiAnimatedIcon,
		WifiAcquiringIcon:     WifiAnimatedIcon,
		WifiOfflineIcon:       WifiAnimatedIcon,
		WifiConnectedIcon:     WifiAnimatedIcon,
		WifiSignalIcons:       []string{WifiAnimatedIcon},
		WiredConnectedIcon:    WiredAnimatedIcon,
		WiredAcquiringIcon:    WiredAnimatedIcon,
		WiredDisconnectedIcon: WiredAnimatedIcon,
		BorderShow:            false,
		BorderColor:           mustColor("accent"),
		IconShow:              true,
		Tooltip:               true,
		IconColor:             mustColor("auto"),
		IconBgColor:           mustColor("accent"),
		LabelShow:             true,
		LabelColor:            mustColor("fg-default"),
		LabelMaxLength:        15,
		ButtonBgColor:         mustColor("bg-surface-elevated"),
		VpnConnectedIcon:      VpnAnimatedIcon,
		VpnConnectingIcon:     VpnAnimatedIcon,
		VpnDisconnectedIcon:   VpnAnimatedIcon,
		VpnShow:               VpnShowAuto,
		LeftClick:             ParseClickAction("dropdown:network"),
		RightClick:            ClickAction{},
		MiddleClick:           ClickAction{},
		ScrollUp:              ClickAction{},
		ScrollDown:            ClickAction{},
	}
}

// Clicks returns the five input bindings.
func (c NetworkConfig) Clicks() ClickConfig {
	return ClickConfig{c.LeftClick, c.RightClick, c.MiddleClick, c.ScrollUp, c.ScrollDown}
}

// VpnShow is part of the network module's configuration.
//
// Whether the VPN indicator is part of the network module.
type VpnShow string

// VpnShow values.
const (
	// Show the VPN state only once NetworkManager holds a VPN profile.
	VpnShowAuto VpnShow = "auto"
	// Always overlay the VPN state on the network icon.
	VpnShowAlways VpnShow = "always"
	// Never show it; the dropdown still lists VPNs.
	VpnShowNever VpnShow = "never"
)

var _ = registerEnum(VpnShowAuto, VpnShowAlways, VpnShowNever)
