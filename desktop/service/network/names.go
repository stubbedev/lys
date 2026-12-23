package network

// String is the status in a word.
func (s Status) String() string {
	switch s {
	case StatusConnected:
		return "connected"
	case StatusConnecting:
		return "connecting"
	}
	return "disconnected"
}

// String is how far the connection reaches, in a word.
func (c Connectivity) String() string {
	switch c {
	case ConnectivityNone:
		return "none"
	case ConnectivityPortal:
		return "portal"
	case ConnectivityLimited:
		return "limited"
	case ConnectivityFull:
		return "full"
	case ConnectivitySite:
		return "site"
	}
	return "unknown"
}

// String is the type in a word.
func (c ConnectionType) String() string {
	switch c {
	case ConnectionWifi:
		return "wifi"
	case ConnectionWired:
		return "wired"
	case ConnectionVPN:
		return "vpn"
	case ConnectionWireGuard:
		return "wireguard"
	case ConnectionBluetooth:
		return "bluetooth"
	case ConnectionOther:
		return "other"
	}
	return "none"
}

// String is the state in a word; a profile without an active connection
// has the zero one, which is disconnected.
func (s ActiveState) String() string {
	switch s {
	case ActiveActivated:
		return "connected"
	case ActiveActivating:
		return "connecting"
	case ActiveDeactivating:
		return "disconnecting"
	}
	return "disconnected"
}

// Kind is what the profile connects over.
func (p Profile) Kind() ConnectionType { return connectionTypeOf(p.Type) }

// IsVPN reports whether the profile is a VPN: a plugin's or WireGuard.
func (p Profile) IsVPN() bool {
	kind := p.Kind()
	return kind == ConnectionVPN || kind == ConnectionWireGuard
}

// NetworkName is the SSID of a wifi profile as text, "" for any other.
func (p Profile) NetworkName() string { return networkName(p.SSID) }

// String says why a connect did not come up.
func (f ConnectFailure) String() string {
	switch f {
	case FailureAuth:
		return "the password was refused"
	case FailureTimeout:
		return "it took too long"
	case FailureNotFound:
		return "the network is not in range"
	case FailureIPConfig:
		return "the network gave no address"
	case FailureSuperseded:
		return "another connection took its place"
	}
	return "it did not come up"
}
