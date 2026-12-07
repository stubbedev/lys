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

// The treeman icon's states, one per TreemanActivity: its left branch
// shows the worktrees ending, its right branch those being set up, so
// both show while they happen together.
const (
	TreemanReady                IconState = "ready"
	TreemanPreparing            IconState = "preparing"
	TreemanTearingDown          IconState = "tearing-down"
	TreemanFailed               IconState = "failed"
	TreemanTearingDownPreparing IconState = "tearing-down-preparing"
	TreemanFailedPreparing      IconState = "failed-preparing"
)

// TreemanEnding is the worst of how the worktrees end: none, one being
// torn down, or one whose setup or prepare failed.
type TreemanEnding uint8

// TreemanEnding values, the worse last.
const (
	TreemanEndingNone TreemanEnding = iota
	TreemanEndingTearingDown
	TreemanEndingFailed
)

// TreemanActivity is what the worktrees are doing: the worst ending,
// on the icon's left branch, and whether any is being set up, on its
// right.
type TreemanActivity struct {
	Ending    TreemanEnding
	Preparing bool
}

// treemanStates are the icon states by ending, then by preparing.
var treemanStates = [...][2]IconState{
	TreemanEndingNone:        {TreemanReady, TreemanPreparing},
	TreemanEndingTearingDown: {TreemanTearingDown, TreemanTearingDownPreparing},
	TreemanEndingFailed:      {TreemanFailed, TreemanFailedPreparing},
}

// State is the icon state showing a.
func (a TreemanActivity) State() IconState {
	if a.Preparing {
		return treemanStates[a.Ending][1]
	}
	return treemanStates[a.Ending][0]
}

// TreemanActivities are every activity, at rest first.
func TreemanActivities() []TreemanActivity {
	out := make([]TreemanActivity, 0, 2*len(treemanStates))
	for ending := range TreemanEnding(len(treemanStates)) {
		out = append(out, TreemanActivity{Ending: ending}, TreemanActivity{Ending: ending, Preparing: true})
	}
	return out
}
