package config

import "slices"

// IconState names one state of a module's icon: the state a stateful
// icon (a GTK symbolic icon with states) is moved to, so a change
// animates instead of swapping one static icon for another. Each
// module's states are its vocabulary; the animated icons lys bundles
// declare exactly these, and an icon without states ignores them.
type IconState string

// IconChoice is the icon a module shows for its current state: the
// configured icon's name, and the state that icon is put in.
type IconChoice struct {
	Name  string
	State IconState
}

// The animated icons lys bundles, one per module, each declaring that
// module's states.
const (
	WifiAnimatedIcon         = "ld-wifi-animated-symbolic"
	WiredAnimatedIcon        = "ld-ethernet-animated-symbolic"
	BatteryAnimatedIcon      = "ld-battery-animated-symbolic"
	BrightnessAnimatedIcon   = "ld-brightness-animated-symbolic"
	SpeakerAnimatedIcon      = "ld-volume-animated-symbolic"
	MicAnimatedIcon          = "ld-mic-animated-symbolic"
	BluetoothAnimatedIcon    = "ld-bluetooth-animated-symbolic"
	NotificationAnimatedIcon = "ld-bell-animated-symbolic"
)

// The animated icons lys draws from its own art, one per module.
const (
	IdleInhibitAnimatedIcon   = "lys-idle-inhibit-animated-symbolic"
	ControlCenterAnimatedIcon = "lys-control-center-animated-symbolic"
	TreemanAnimatedIcon       = "lys-treeman-animated-symbolic"
)

// The wifi icon's states.
const (
	WifiDisabled  IconState = "disabled"
	WifiOffline   IconState = "offline"
	WifiAcquiring IconState = "acquiring"
	WifiZero      IconState = "zero"
	WifiLow       IconState = "low"
	WifiHigh      IconState = "high"
	WifiFull      IconState = "full"
)

// WifiLevels are the wifi signal's states, weakest first.
var WifiLevels = []IconState{WifiZero, WifiLow, WifiHigh, WifiFull}

// The wired connection icon's states.
const (
	WiredConnected    IconState = "connected"
	WiredAcquiring    IconState = "acquiring"
	WiredDisconnected IconState = "disconnected"
)

// VpnMark is how a VPN marks the link's icon: a lock in the Wi-Fi or
// wired glyph while a VPN connects or is connected.
type VpnMark uint8

// VpnMark values.
const (
	VpnUnmarked VpnMark = iota
	VpnMarkConnecting
	VpnMarkConnected
)

var vpnMarkSuffixes = [...]IconState{VpnMarkConnecting: "-vpn-connecting", VpnMarkConnected: "-vpn"}

// VpnMarkable are the link states a VPN marks: the Wi-Fi signal's
// levels and the wired link connected.
var VpnMarkable = append(slices.Clone(WifiLevels), WiredConnected)

// MarkedBy is the state with the VPN's mark: s itself while unmarked
// or for a state no VPN marks, else its marked state, the Wi-Fi level
// or the wired link with the lock.
func (s IconState) MarkedBy(m VpnMark) IconState {
	if m == VpnUnmarked || !slices.Contains(VpnMarkable, s) {
		return s
	}
	return s + vpnMarkSuffixes[m]
}

// The battery icon's states.
const (
	BatteryEmpty    IconState = "empty"
	BatteryLow      IconState = "low"
	BatteryMedium   IconState = "medium"
	BatteryFull     IconState = "full"
	BatteryCharging IconState = "charging"
	BatteryAlert    IconState = "alert"
)

// BatteryLevels are the battery's charge states, emptiest first.
var BatteryLevels = []IconState{BatteryEmpty, BatteryLow, BatteryMedium, BatteryFull}

// The backlight icon's states, dimmest first.
const (
	BrightnessLow    IconState = "low"
	BrightnessMedium IconState = "medium"
	BrightnessHigh   IconState = "high"
)

// BrightnessLevels are the backlight's states, dimmest first.
var BrightnessLevels = []IconState{BrightnessLow, BrightnessMedium, BrightnessHigh}

// The speaker icon's states.
const (
	SpeakerMuted  IconState = "muted"
	SpeakerLow    IconState = "low"
	SpeakerMedium IconState = "medium"
	SpeakerHigh   IconState = "high"
)

// SpeakerLevels are the speaker's volume states, quietest first.
var SpeakerLevels = []IconState{SpeakerLow, SpeakerMedium, SpeakerHigh}

// The microphone icon's states.
const (
	MicOn  IconState = "on"
	MicOff IconState = "off"
)

// The bluetooth icon's states.
const (
	BluetoothDisabled     IconState = "disabled"
	BluetoothDisconnected IconState = "disconnected"
	BluetoothConnected    IconState = "connected"
	BluetoothSearching    IconState = "searching"
)

// The notifications bell's states.
const (
	NotificationIdle   IconState = "idle"
	NotificationUnread IconState = "unread"
	NotificationDnd    IconState = "dnd"
)

// The idle-inhibit icon's states: an open eye while something holds
// the session awake, a closed one while idle may come.
const (
	IdleInhibitActive   IconState = "active"
	IdleInhibitInactive IconState = "inactive"
)

// The control center icon's states: its two switches flip over while
// its dropdown is open.
const (
	ControlCenterClosed IconState = "closed"
	ControlCenterOpen   IconState = "open"
)

// The treeman icon's states, one per TreemanActivity: each leaf of its
// tree shows one thing the worktrees are doing, so all of them show while
// they happen together.
const (
	TreemanReady                      IconState = "ready"
	TreemanPreparing                  IconState = "preparing"
	TreemanTearingDown                IconState = "tearing-down"
	TreemanTearingDownPreparing       IconState = "tearing-down-preparing"
	TreemanFailed                     IconState = "failed"
	TreemanFailedPreparing            IconState = "failed-preparing"
	TreemanFailedTearingDown          IconState = "failed-tearing-down"
	TreemanFailedTearingDownPreparing IconState = "failed-tearing-down-preparing"
)

// TreemanActivity is what the worktrees are doing: whether any one's
// setup or prepare failed, whether any is being torn down, and whether
// any is being set up.
type TreemanActivity struct {
	Failed      bool
	TearingDown bool
	Preparing   bool
}

var treemanStates = map[TreemanActivity]IconState{
	{}:                                   TreemanReady,
	{Preparing: true}:                    TreemanPreparing,
	{TearingDown: true}:                  TreemanTearingDown,
	{TearingDown: true, Preparing: true}: TreemanTearingDownPreparing,
	{Failed: true}:                       TreemanFailed,
	{Failed: true, Preparing: true}:      TreemanFailedPreparing,
	{Failed: true, TearingDown: true}:    TreemanFailedTearingDown,
	{Failed: true, TearingDown: true, Preparing: true}: TreemanFailedTearingDownPreparing,
}

// State is the icon state showing a.
func (a TreemanActivity) State() IconState { return treemanStates[a] }

// With is what the worktrees are doing when they do both a and b.
func (a TreemanActivity) With(b TreemanActivity) TreemanActivity {
	return TreemanActivity{Failed: a.Failed || b.Failed, TearingDown: a.TearingDown || b.TearingDown, Preparing: a.Preparing || b.Preparing}
}

// TreemanActivities are every activity, at rest first.
func TreemanActivities() []TreemanActivity {
	out := make([]TreemanActivity, 0, len(treemanStates))
	for _, failed := range []bool{false, true} {
		for _, tearingDown := range []bool{false, true} {
			for _, preparing := range []bool{false, true} {
				out = append(out, TreemanActivity{Failed: failed, TearingDown: tearingDown, Preparing: preparing})
			}
		}
	}
	return out
}
