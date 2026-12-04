package config

// NetworkConfig configures the network module.
//
// Network connection status with a dropdown for switching connections.
//
// Each icon is also put in the state it stands for: a Wi-Fi icon in
// `disabled`, `offline`, `acquiring` or the signal's `zero`, `low`,
// `high` or `full`, a wired icon in `connected`, `acquiring` or
// `disconnected`, and a VPN icon in `connected` or `connecting`. The
// defaults are one animated icon for each that declares its states, so
// a change animates; an icon without states ignores them.
//
// A link NetworkManager reports as carrying nothing shows
// `no-internet-icon`, and one that asks for a sign-in, a captive
// portal, shows `sign-in-icon`.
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
	// Icon while a connected link carries nothing, NetworkManager's
	// `none` and `limited` connectivity.
	NoInternetIcon string `cfg:"no-internet-icon"`
	// Icon while a connected link asks for a sign-in, a captive portal.
	SignInIcon string `cfg:"sign-in-icon"`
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
	// When the label beside the icon shows the network name (SSID for Wi-Fi,
	// "Wired" for ethernet); `hover` grows it out while the pointer is on the
	// module.
	Label LabelMode `cfg:"label"`
	// Label text color token.
	LabelColor ColorValue `cfg:"label-color"`
	// Max label characters before truncation with ellipsis. Set to 0 to disable.
	LabelMaxLength uint32 `cfg:"label-max-length"`
	// Button background color token.
	ButtonBgColor ColorValue `cfg:"button-bg-color"`
	// VPN icon beside the connection icon while a VPN is connected.
	VpnConnectedIcon string `cfg:"vpn-connected-icon"`
	// VPN icon beside the connection icon while a VPN connection is in flight.
	VpnConnectingIcon string `cfg:"vpn-connecting-icon"`
	// Whether a VPN icon shows beside the Wi-Fi/wired icon.
	//
	// The connection icon always shows. `auto` adds the VPN icon while a
	// VPN connects or is connected and draws nothing while every VPN is
	// off, so a machine with no VPN looks as it would without the key.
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
		NoInternetIcon:        "ld-cloud-off-symbolic",
		SignInIcon:            "ld-globe-symbolic",
		BorderShow:            false,
		BorderColor:           mustColor("accent"),
		IconShow:              true,
		Tooltip:               true,
		IconColor:             mustColor("auto"),
		IconBgColor:           mustColor("accent"),
		Label:                 LabelHover,
		LabelColor:            mustColor("fg-default"),
		LabelMaxLength:        15,
		ButtonBgColor:         mustColor("bg-surface-elevated"),
		VpnConnectedIcon:      VpnAnimatedIcon,
		VpnConnectingIcon:     VpnAnimatedIcon,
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
	// Show the VPN icon while a VPN connects or is connected.
	VpnShowAuto VpnShow = "auto"
	// Never show it; the dropdown still lists VPNs.
	VpnShowNever VpnShow = "never"
)

var _ = registerEnum(VpnShowAuto, VpnShowNever)
