// Package nmbus holds the names of NetworkManager's objects on the system
// bus that the manager in lib/networkmanager leads to.
package nmbus

// The fixed objects, and the interfaces of them and of the others.
const (
	SettingsPath     = "/org/freedesktop/NetworkManager/Settings"
	Settings         = "org.freedesktop.NetworkManager.Settings"
	Connection       = "org.freedesktop.NetworkManager.Settings.Connection"
	Active           = "org.freedesktop.NetworkManager.Connection.Active"
	AgentManagerPath = "/org/freedesktop/NetworkManager/AgentManager"
	AgentManager     = "org.freedesktop.NetworkManager.AgentManager"
	Device           = "org.freedesktop.NetworkManager.Device"
	Wired            = "org.freedesktop.NetworkManager.Device.Wired"
	Wireless         = "org.freedesktop.NetworkManager.Device.Wireless"
	AccessPoint      = "org.freedesktop.NetworkManager.AccessPoint"
	IP4Config        = "org.freedesktop.NetworkManager.IP4Config"
	IP6Config        = "org.freedesktop.NetworkManager.IP6Config"
)

// The types of a device, of NM_DEVICE_TYPE_*.
const (
	DeviceEthernet = 1
	DeviceWifi     = 2
)

// What an access point says of its security, of NM80211ApFlags and
// NM80211ApSecurityFlags.
const (
	APPrivacy        = 0x1
	PairWEP40        = 0x1
	PairWEP104       = 0x2
	GroupWEP40       = 0x10
	GroupWEP104      = 0x20
	KeyMgmtPSK       = 0x100
	KeyMgmt8021X     = 0x200
	KeyMgmtSAE       = 0x400
	KeyMgmtOWE       = 0x800
	KeyMgmtOWETM     = 0x1000
	KeyMgmtEAPSuiteB = 0x2000
)
