package config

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
	VpnAnimatedIcon          = "ld-vpn-animated-symbolic"
	BatteryAnimatedIcon      = "ld-battery-animated-symbolic"
	BrightnessAnimatedIcon   = "ld-brightness-animated-symbolic"
	SpeakerAnimatedIcon      = "ld-volume-animated-symbolic"
	MicAnimatedIcon          = "ld-mic-animated-symbolic"
	BluetoothAnimatedIcon    = "ld-bluetooth-animated-symbolic"
	NotificationAnimatedIcon = "ld-bell-animated-symbolic"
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

// The VPN icon's states.
const (
	VpnConnected    IconState = "connected"
	VpnConnecting   IconState = "connecting"
	VpnDisconnected IconState = "disconnected"
)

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
