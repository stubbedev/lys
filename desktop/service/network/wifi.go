package network

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/service/network/internal/nmbus"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// This file is the wifi half of the service: the device's access
// points, scanning, and connecting.

// DeviceState is NMDeviceState.
type DeviceState uint32

// Device states.
const (
	DeviceUnknown      DeviceState = 0
	DeviceUnmanaged    DeviceState = 10
	DeviceUnavailable  DeviceState = 20
	DeviceDisconnected DeviceState = 30
	DevicePrepare      DeviceState = 40
	DeviceConfig       DeviceState = 50
	DeviceNeedAuth     DeviceState = 60
	DeviceIPConfig     DeviceState = 70
	DeviceIPCheck      DeviceState = 80
	DeviceSecondaries  DeviceState = 90
	DeviceActivated    DeviceState = 100
	DeviceDeactivating DeviceState = 110
	DeviceFailed       DeviceState = 120
)

// DeviceReason is NMDeviceStateReason (the values the connect watch
// reads).
type DeviceReason uint32

// Device state reasons.
const (
	DeviceReasonNone                   DeviceReason = 0
	DeviceReasonUnknown                DeviceReason = 1
	DeviceReasonIPConfigUnavailable    DeviceReason = 5
	DeviceReasonIPConfigExpired        DeviceReason = 6
	DeviceReasonNoSecrets              DeviceReason = 7
	DeviceReasonSupplicantDisconnect   DeviceReason = 8
	DeviceReasonSupplicantConfigFailed DeviceReason = 9
	DeviceReasonSupplicantFailed       DeviceReason = 10
	DeviceReasonSupplicantTimeout      DeviceReason = 11
	DeviceReasonUserRequested          DeviceReason = 39
	DeviceReasonSSIDNotFound           DeviceReason = 53
	DeviceReasonNewActivation          DeviceReason = 60
)

// SecurityType is an access point's security classification.
type SecurityType int

// Security types.
const (
	SecurityNone SecurityType = iota
	SecurityWEP
	SecurityWPA
	SecurityWPA2
	SecurityWPA3
	SecurityEnterprise
)

// String is the English name.
func (s SecurityType) String() string {
	switch s {
	case SecurityWEP:
		return "WEP"
	case SecurityWPA:
		return "WPA"
	case SecurityWPA2:
		return "WPA2"
	case SecurityWPA3:
		return "WPA3"
	case SecurityEnterprise:
		return "Enterprise"
	}
	return "Open"
}

// RequiresPassword reports whether connecting asks for a password
// first; an enterprise network needs a whole sign-in (EAPSettings)
// instead.
func (s SecurityType) RequiresPassword() bool {
	return s != SecurityNone && s != SecurityEnterprise
}

// keyMgmt is the 802-11-wireless-security key-mgmt for a security type.
func (s SecurityType) keyMgmt() string {
	switch s {
	case SecurityWPA, SecurityWPA2:
		return "wpa-psk"
	case SecurityWPA3:
		return "sae"
	case SecurityEnterprise:
		return "wpa-eap"
	}
	return "none"
}

// secretKey is where the password goes: wep-key0 for WEP, psk otherwise.
func (s SecurityType) secretKey() string {
	if s == SecurityWEP {
		return "wep-key0"
	}
	return "psk"
}

// securityFromFlags derives the strongest security an AP supports.
func securityFromFlags(flags, wpa, rsn uint32) SecurityType {
	const (
		enterprise = nmbus.KeyMgmt8021X | nmbus.KeyMgmtEAPSuiteB
		wpa3       = nmbus.KeyMgmtSAE | nmbus.KeyMgmtOWE | nmbus.KeyMgmtOWETM
		wep        = nmbus.PairWEP40 | nmbus.PairWEP104 | nmbus.GroupWEP40 | nmbus.GroupWEP104
	)
	switch {
	case rsn&enterprise != 0 || wpa&enterprise != 0:
		return SecurityEnterprise
	case rsn&wpa3 != 0:
		return SecurityWPA3
	case rsn&nmbus.KeyMgmtPSK != 0:
		return SecurityWPA2
	case wpa&nmbus.KeyMgmtPSK != 0:
		return SecurityWPA
	case wpa&wep != 0 || rsn&wep != 0:
		return SecurityWEP
	case flags&nmbus.APPrivacy != 0 && wpa == 0 && rsn == 0:
		return SecurityWEP
	}
	return SecurityNone
}

// manufacturerDefaultSSIDs are router default names locked to the BSSID
// on a new profile, so a neighbour's router of the same make is not
// joined by name (nm-applet's approach).
var manufacturerDefaultSSIDs = []string{
	"linksys", "linksys-a", "linksys-g", "default", "belkin54g",
	"NETGEAR", "o2DSL", "WLAN", "ALICE-WLAN",
}

// AccessPoint is one visible network.
type AccessPoint struct {
	// Path is the AccessPoint object, which a connect names.
	Path dbus.ObjectPath
	// SSID is the raw SSID; empty for a hidden network.
	SSID []byte
	// Strength is 0-100.
	Strength uint8
	// Security is the classification from the AP's flags.
	Security SecurityType
	// Frequency is in MHz.
	Frequency uint32
	// BSSID is the hardware address.
	BSSID string
}

// Name is the SSID as text, invalid UTF-8 replaced.
func (ap AccessPoint) Name() string { return networkName(ap.SSID) }

func networkName(ssid []byte) string { return strings.ToValidUTF8(string(ssid), "�") }

// Wifi is the wireless device and its controls.
type Wifi struct {
	nm       nm
	settings *Settings
	// Device is the wireless device's object path.
	Device dbus.ObjectPath
}

// findWifiDevice is the first wireless device NM manages, false when
// there is none; the reads are bounded by callTimeout.
func findWifiDevice(ctx context.Context, n nm) (dbus.ObjectPath, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	devices, err := n.managedDevices(ctx)
	if err != nil {
		return "", false, fmt.Errorf("find the wifi device: %w", err)
	}
	i := slices.IndexFunc(devices, func(d device) bool { return d.kind == nmbus.DeviceWifi })
	if i < 0 {
		return "", false, nil
	}
	return devices[i].path, true, nil
}

// Enabled is NM's WirelessEnabled.
func (w *Wifi) Enabled(ctx context.Context) (bool, error) {
	var on bool
	err := w.nm.prop(ctx, networkmanager.Path, networkmanager.Interface, "WirelessEnabled", &on)
	return on, err
}

// SetEnabled turns the radio on or off system-wide; off terminates
// every wifi connection.
func (w *Wifi) SetEnabled(ctx context.Context, on bool) error {
	err := w.nm.manager().CallWithContext(ctx, dbusx.MethodSet, 0, networkmanager.Interface, "WirelessEnabled", dbus.MakeVariant(on)).Err
	if err != nil {
		return fmt.Errorf("cannot set wireless enabled: %w", err)
	}
	return nil
}

// scan asks NM for a fresh scan. A refusal is no error: NM is scanning
// already, which ends with a LastScan bump too, or has just done so.
func (w *Wifi) scan(ctx context.Context) error {
	err := w.nm.object(w.Device).CallWithContext(ctx, nmbus.Wireless+".RequestScan", 0, map[string]dbus.Variant{}).Err
	if refusal, ok := errors.AsType[dbus.Error](err); ok && refusal.Name == errScanNotAllowed {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cannot request wifi scan: %w", err)
	}
	return nil
}

// errScanNotAllowed is what NM refuses a scan with that comes too soon.
const errScanNotAllowed = nmbus.Device + ".NotAllowed"

// ScanAndWait scans and returns once NM moves the device's LastScan, its
// one sign that a scan is done, or after timeout. A scan that cannot be
// asked for is logged.
func (w *Wifi) ScanAndWait(ctx context.Context, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	done, stop, err := dbusx.Ticks(ctx, w.nm.conn, dbusx.FromOwner(networkmanager.BusName), "network: wifi scan", w.scanRoutes)
	if err != nil {
		log.Printf("network: cannot follow a wifi scan: %v", err)
		return
	}
	defer func() {
		if err := stop(); err != nil && !errors.Is(err, dbusx.ErrDisconnected) {
			log.Printf("network: %v", err)
		}
	}()
	if err := w.scan(ctx); err != nil {
		log.Printf("network: %v", err)
		return
	}
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (w *Wifi) scanRoutes(done func()) []dbusx.Route {
	return []dbusx.Route{
		dbusx.On(dbusx.PropertiesChanged, w.Device, func(props dbusx.ChangedProperties, _ dbus.Sequence) error {
			if _, scanned := props.Changed[propLastScan]; scanned {
				done()
			}
			return nil
		}).WithArg0(nmbus.Wireless),
	}
}

// AccessPoints reads every visible access point, all at once. One that NM took away
// since it was listed is left out, and one that cannot be understood too,
// which is logged.
func (w *Wifi) AccessPoints(ctx context.Context) ([]AccessPoint, error) {
	var paths []dbus.ObjectPath
	if err := w.nm.object(w.Device).CallWithContext(ctx, nmbus.Wireless+".GetAllAccessPoints", 0).Store(&paths); err != nil {
		return nil, fmt.Errorf("cannot get all access points: %w", err)
	}
	objects := make([]dbus.BusObject, len(paths))
	for i, path := range paths {
		objects[i] = w.nm.object(path)
	}
	aps := make([]AccessPoint, 0, len(paths))
	for i, read := range dbusx.GetAllOf(ctx, objects, nmbus.AccessPoint) {
		ap, err := accessPointOf(paths[i], read)
		switch {
		case err == nil:
			aps = append(aps, ap)
		case gone(err):
		case errors.Is(err, errMistyped):
			log.Printf("network: leave out an access point: %v", err)
		default:
			return nil, fmt.Errorf("cannot get all access points: %w", err)
		}
	}
	return aps, nil
}

func (n nm) accessPoint(ctx context.Context, path dbus.ObjectPath) (AccessPoint, error) {
	props, err := dbusx.GetAll(ctx, n.object(path), nmbus.AccessPoint)
	return accessPointOf(path, dbusx.Properties{Values: props, Err: err})
}

// accessPointOf is the access point at path, whose properties were read.
func accessPointOf(path dbus.ObjectPath, read dbusx.Properties) (AccessPoint, error) {
	if read.Err != nil {
		return AccessPoint{}, read.Err
	}
	ap := AccessPoint{Path: path}
	var flags, wpa, rsn uint32
	err := keep(path, nmbus.AccessPoint, read.Values,
		into("Ssid", &ap.SSID),
		into("Strength", &ap.Strength),
		into("Frequency", &ap.Frequency),
		into("HwAddress", &ap.BSSID),
		into("Flags", &flags),
		into("WpaFlags", &wpa),
		into("RsnFlags", &rsn))
	if err != nil {
		return AccessPoint{}, err
	}
	ap.Security = securityFromFlags(flags, wpa, rsn)
	return ap, nil
}

// activeAccessPoint is the access point the wireless device at path is on,
// false when it is on none.
func (n nm) activeAccessPoint(ctx context.Context, path dbus.ObjectPath) (AccessPoint, bool, error) {
	var active dbus.ObjectPath
	err := n.read(ctx, path, nmbus.Wireless, into("ActiveAccessPoint", &active))
	if err != nil || !isObject(active) {
		return AccessPoint{}, false, unlessGone(err)
	}
	ap, err := n.accessPoint(ctx, active)
	if err != nil {
		return AccessPoint{}, false, unlessGone(err)
	}
	return ap, true, nil
}

// ActiveSSID is the SSID of the access point the device is on, "" when
// it is on none.
func (w *Wifi) ActiveSSID(ctx context.Context) (string, error) {
	ap, on, err := w.nm.activeAccessPoint(ctx, w.Device)
	if err != nil {
		return "", fmt.Errorf("read the network in use: %w", err)
	}
	if !on {
		return "", nil
	}
	return ap.Name(), nil
}

// KnownSSIDs are the SSIDs a saved profile exists for.
func (w *Wifi) KnownSSIDs() map[string]bool {
	known := map[string]bool{}
	for _, p := range w.settings.Profiles() {
		if p.SSID != nil {
			known[p.NetworkName()] = true
		}
	}
	return known
}

// Forget deletes every saved profile of a network.
func (w *Wifi) Forget(ctx context.Context, ssid string) error {
	return w.settings.DeleteForSSID(ctx, []byte(ssid))
}

// Connect joins an access point. A saved profile for its SSID is reused
// (its password updated when one is given); otherwise a new profile is
// made, locked to the BSSID for a manufacturer-default SSID. An
// enterprise network takes no password here: it connects by its saved
// profile, or through ConnectEnterprise.
func (w *Wifi) Connect(ctx context.Context, apPath dbus.ObjectPath, password string) error {
	ap, err := w.nm.accessPoint(ctx, apPath)
	if err != nil {
		return fmt.Errorf("cannot get ssid: %w", err)
	}
	if ap.Security == SecurityEnterprise && password != "" {
		return fmt.Errorf("%w: %q", ErrEnterprisePassword, ap.Name())
	}
	return w.join(ctx, wifiTarget{ssid: ap.SSID, specific: apPath, profile: newWifiProfile(ap)}, passwordSecurity(ap.Security, password))
}

// MaxSSIDBytes is the longest SSID 802.11 carries.
const MaxSSIDBytes = 32

// Hidden network refusals.
var (
	ErrHiddenNameEmpty   = errors.New("a hidden network needs a name")
	ErrHiddenNameTooLong = errors.New("a network name is at most 32 bytes")
)

// HiddenNetwork is a network that does not broadcast its name, as the
// user named it: 1 to MaxSSIDBytes bytes, secured by nothing, by a
// password, or by an enterprise sign-in.
type HiddenNetwork struct {
	ssid     []byte
	security SecurityType
}

// NewHiddenNetwork validates a hidden network the user named.
func NewHiddenNetwork(name string, security SecurityType) (HiddenNetwork, error) {
	switch {
	case name == "":
		return HiddenNetwork{}, ErrHiddenNameEmpty
	case len(name) > MaxSSIDBytes:
		return HiddenNetwork{}, fmt.Errorf("%w: %q is %d", ErrHiddenNameTooLong, name, len(name))
	}
	return HiddenNetwork{ssid: []byte(name), security: security}, nil
}

// Name is the network's name.
func (h HiddenNetwork) Name() string { return string(h.ssid) }

// Security is how the network is secured.
func (h HiddenNetwork) Security() SecurityType { return h.security }

// JoinHidden joins a network that does not broadcast its name: a saved
// profile for it is reused (its password updated when one is given);
// otherwise a new hidden profile is made, which a password-secured
// network needs a password for. An enterprise network takes no
// password here: it joins by its saved profile, or through
// JoinHiddenEnterprise.
func (w *Wifi) JoinHidden(ctx context.Context, net HiddenNetwork, password string) error {
	saved := len(w.settings.ForSSID(net.ssid)) > 0
	switch {
	case net.security == SecurityEnterprise && password != "":
		return fmt.Errorf("%w: %q", ErrEnterprisePassword, net.Name())
	case net.security == SecurityEnterprise && !saved:
		return fmt.Errorf("%w: %q", ErrEnterpriseSignIn, net.Name())
	case net.security.RequiresPassword() && password == "" && !saved:
		return fmt.Errorf("%w: %q", ErrPasswordNeeded, net.Name())
	}
	return w.join(ctx, wifiTarget{ssid: net.ssid, specific: rootPath, profile: hiddenWifiProfile(net)}, passwordSecurity(net.security, password))
}

// wifiTarget is a network to join: its SSID, the access point NM is to
// use (rootPath for a hidden network, which has none), and the profile
// added for it when none is saved.
type wifiTarget struct {
	ssid     []byte
	specific dbus.ObjectPath
	profile  ConnectionDict
}

// join activates the saved profile for t's SSID, secured anew by secure
// when that is not nil, or adds t's profile secured by secure and
// activates it.
func (w *Wifi) join(ctx context.Context, t wifiTarget, secure func(ConnectionDict)) error {
	if saved := w.settings.ForSSID(t.ssid); len(saved) > 0 {
		path := saved[0].Path
		if secure != nil {
			if err := w.resecure(ctx, path, secure); err != nil {
				return err
			}
		}
		if _, err := w.nm.activate(ctx, path, w.Device, t.specific); err != nil {
			return fmt.Errorf("cannot activate existing connection: %w", err)
		}
		return nil
	}
	if secure != nil {
		secure(t.profile)
	}
	if err := w.nm.manager().CallWithContext(ctx, networkmanager.Interface+".AddAndActivateConnection", 0, t.profile, w.Device, t.specific).Err; err != nil {
		return fmt.Errorf("cannot add and activate connection: %w", err)
	}
	return nil
}

// newWifiProfile is a new profile for an access point.
func newWifiProfile(ap AccessPoint) ConnectionDict {
	wireless := map[string]dbus.Variant{"ssid": dbus.MakeVariant(ap.SSID)}
	if slices.Contains(manufacturerDefaultSSIDs, ap.Name()) {
		if mac, ok := parseMAC(ap.BSSID); ok {
			wireless["bssid"] = dbus.MakeVariant(mac)
		}
	}
	return wifiProfile(ap.Name(), wireless)
}

func hiddenWifiProfile(net HiddenNetwork) ConnectionDict {
	wireless := map[string]dbus.Variant{"ssid": dbus.MakeVariant(net.ssid), "hidden": dbus.MakeVariant(true)}
	return wifiProfile(net.Name(), wireless)
}

func wifiProfile(name string, wireless map[string]dbus.Variant) ConnectionDict {
	return ConnectionDict{
		"connection": {
			"type": dbus.MakeVariant(TypeWifi),
			"id":   dbus.MakeVariant(name),
		},
		TypeWifi: wireless,
	}
}

// passwordSecurity secures a profile with a password, nil when there
// is none to set.
func passwordSecurity(security SecurityType, password string) func(ConnectionDict) {
	if password == "" {
		return nil
	}
	return func(dict ConnectionDict) {
		section := securitySection(dict)
		section["key-mgmt"] = dbus.MakeVariant(security.keyMgmt())
		section[security.secretKey()] = dbus.MakeVariant(password)
	}
}

// securitySection is the profile's 802-11-wireless-security setting,
// added when it has none.
func securitySection(dict ConnectionDict) map[string]dbus.Variant {
	section := dict[SettingWifiSecurity]
	if section == nil {
		section = map[string]dbus.Variant{}
		dict[SettingWifiSecurity] = section
	}
	return section
}

func parseMAC(s string) ([]byte, bool) {
	parts := strings.Split(s, ":")
	if len(parts) != 6 {
		return nil, false
	}
	mac := make([]byte, 0, 6)
	for _, part := range parts {
		b, err := strconv.ParseUint(part, 16, 8)
		if err != nil {
			return nil, false
		}
		mac = append(mac, byte(b))
	}
	return mac, true
}

func (w *Wifi) resecure(ctx context.Context, profile dbus.ObjectPath, secure func(ConnectionDict)) error {
	dict, err := w.settings.Get(ctx, profile)
	if err != nil {
		return err
	}
	secure(dict)
	return w.settings.Update(ctx, profile, dict)
}

// Disconnect deactivates the device's connection; none is a no-op.
func (w *Wifi) Disconnect(ctx context.Context) error {
	var active dbus.ObjectPath
	if err := w.nm.prop(ctx, w.Device, nmbus.Device, "ActiveConnection", &active); err != nil {
		return fmt.Errorf("cannot get active connection: %w", err)
	}
	if active == rootPath || active == "" {
		return nil
	}
	if err := w.nm.deactivate(ctx, active); err != nil {
		return fmt.Errorf("cannot deactivate connection: %w", err)
	}
	return nil
}

// ConnectFailure is why a wifi connect did not come up, in the
// dropdown's vocabulary.
type ConnectFailure int

// Connect failures.
const (
	// FailureGeneric is "Connection failed".
	FailureGeneric ConnectFailure = iota
	// FailureAuth is a refused password.
	FailureAuth
	// FailureTimeout is the attempt timing out.
	FailureTimeout
	// FailureNotFound is the network gone.
	FailureNotFound
	// FailureIPConfig is no IP address.
	FailureIPConfig
	// FailureSuperseded is the attempt replaced by another (a user
	// request or a new activation): not an error to show.
	FailureSuperseded
)

// ConnectError is a wifi connect that ended without the device coming
// up.
type ConnectError struct {
	Failure ConnectFailure
	Reason  DeviceReason
}

func (e *ConnectError) Error() string {
	return fmt.Sprintf("wifi connection failed: %v (reason %d)", e.Failure, e.Reason)
}

// ConnectTimeout is how long a connect is watched (CONNECTION_TIMEOUT).
const ConnectTimeout = 30 * time.Second

// deviceTransition is what a device's StateChanged carries.
type deviceTransition struct {
	New    uint32 `dbus:"new_state"`
	Old    uint32 `dbus:"old_state"`
	Reason uint32 `dbus:"reason"`
}

var deviceStateChanged = dbusx.NewSignal[deviceTransition](nmbus.Device, "StateChanged")

// ConnectAndWait connects to an access point and follows the device
// until it is up, fails, or ConnectTimeout passes (watchJoin).
func (w *Wifi) ConnectAndWait(ctx context.Context, apPath dbus.ObjectPath, password string, progress func(DeviceState)) error {
	return w.watchJoin(ctx, progress, func(ctx context.Context) error {
		return w.Connect(ctx, apPath, password)
	})
}

// JoinHiddenAndWait joins a hidden network and follows the device as
// ConnectAndWait does.
func (w *Wifi) JoinHiddenAndWait(ctx context.Context, net HiddenNetwork, password string, progress func(DeviceState)) error {
	return w.watchJoin(ctx, progress, func(ctx context.Context) error {
		return w.JoinHidden(ctx, net, password)
	})
}

// watchJoin runs join and follows the device until it is up, fails, or
// ConnectTimeout passes, reporting each intermediate state to progress
// (the connection watcher) from the caller's goroutine. Subscribed
// before joining, so a fast activation is not missed.
func (w *Wifi) watchJoin(ctx context.Context, progress func(DeviceState), join func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, ConnectTimeout)
	defer cancel()
	j := joinWatch{progress: progress}
	err := follow(ctx, w.nm.conn,
		func(deliver func(deviceTransition) error) dbusx.Route {
			return dbusx.On(deviceStateChanged, w.Device, func(change deviceTransition, _ dbus.Sequence) error { return deliver(change) })
		},
		join,
		func(change deviceTransition) (bool, error) {
			return j.step(DeviceState(change.New), DeviceReason(change.Reason))
		})
	if errors.Is(err, context.DeadlineExceeded) {
		return &ConnectError{Failure: FailureTimeout}
	}
	return err
}

// joinWatch follows the device through one join. Transitions before
// the join's activation starts belong to the connection it replaces
// (that connection's late Deactivating and Disconnected, reason
// user-requested), so they neither end the watch nor count as progress.
type joinWatch struct {
	progress func(DeviceState)
	started  bool
}

// step handles one device transition: whether the watch is over, and
// how it ended.
func (j *joinWatch) step(state DeviceState, reason DeviceReason) (bool, error) {
	if !j.started {
		if state < DevicePrepare || state > DeviceActivated {
			return false, nil
		}
		j.started = true
	}
	switch state {
	case DeviceActivated:
		return true, nil
	case DeviceFailed:
		return true, &ConnectError{Failure: classifyDeviceFailure(reason), Reason: reason}
	case DeviceDisconnected:
		if isTransientDisconnect(reason) {
			return false, nil
		}
		return true, &ConnectError{Failure: classifyDeviceFailure(reason), Reason: reason}
	}
	if j.progress != nil {
		j.progress(state)
	}
	return false, nil
}

func isTransientDisconnect(reason DeviceReason) bool {
	return reason == DeviceReasonNone || reason == DeviceReasonUnknown || reason == DeviceReasonNewActivation
}

func classifyDeviceFailure(reason DeviceReason) ConnectFailure {
	switch reason {
	case DeviceReasonNoSecrets, DeviceReasonSupplicantDisconnect, DeviceReasonSupplicantConfigFailed, DeviceReasonSupplicantFailed:
		return FailureAuth
	case DeviceReasonSupplicantTimeout:
		return FailureTimeout
	case DeviceReasonSSIDNotFound:
		return FailureNotFound
	case DeviceReasonIPConfigUnavailable, DeviceReasonIPConfigExpired:
		return FailureIPConfig
	case DeviceReasonUserRequested, DeviceReasonNewActivation:
		return FailureSuperseded
	}
	return FailureGeneric
}
