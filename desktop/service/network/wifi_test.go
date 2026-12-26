package network

import (
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/network/internal/nmbus"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func wifiFixture(t *testing.T, setup func(f *fakeNM)) (*serviceFixture, *Wifi) {
	t.Helper()
	fx := startService(t, setup)
	if fx.svc.Wifi == nil {
		t.Fatal("no wifi device found")
	}
	if fx.svc.Wifi.Device != fakeWifiPath {
		t.Fatalf("device = %s", fx.svc.Wifi.Device)
	}
	return fx, fx.svc.Wifi
}

func TestSecurityIsTheStrongestTheAPOffers(t *testing.T) {
	for _, tc := range []struct {
		flags, wpa, rsn uint32
		want            SecurityType
	}{
		{0, 0, 0, SecurityNone},
		{nmbus.APPrivacy, 0, 0, SecurityWEP},
		{0, nmbus.PairWEP40, 0, SecurityWEP},
		{nmbus.APPrivacy, nmbus.KeyMgmtPSK, 0, SecurityWPA},
		{nmbus.APPrivacy, nmbus.KeyMgmtPSK, nmbus.KeyMgmtPSK, SecurityWPA2},
		{nmbus.APPrivacy, 0, nmbus.KeyMgmtSAE | nmbus.KeyMgmtPSK, SecurityWPA3},
		{nmbus.APPrivacy, 0, nmbus.KeyMgmt8021X, SecurityEnterprise},
		{nmbus.APPrivacy, nmbus.KeyMgmtEAPSuiteB, nmbus.KeyMgmtSAE, SecurityEnterprise},
	} {
		if got := securityFromFlags(tc.flags, tc.wpa, tc.rsn); got != tc.want {
			t.Errorf("flags %#x wpa %#x rsn %#x = %v, want %v", tc.flags, tc.wpa, tc.rsn, got, tc.want)
		}
	}
	if SecurityNone.RequiresPassword() || SecurityEnterprise.RequiresPassword() {
		t.Error("open and enterprise networks ask for no simple password")
	}
	for _, s := range []SecurityType{SecurityWEP, SecurityWPA, SecurityWPA2, SecurityWPA3} {
		if !s.RequiresPassword() {
			t.Errorf("%v needs a password", s)
		}
	}
}

func TestANewNetworkGetsAProfileWithItsKey(t *testing.T) {
	fx, w := wifiFixture(t, nil)
	ap := fx.nm.wifi.addAP(fakeAP{ssid: "cafe", strength: 70, flags: nmbus.APPrivacy, rsn: nmbus.KeyMgmtPSK, bssid: "AA:BB:CC:DD:EE:FF"})
	if err := w.Connect(t.Context(), ap, "correct horse"); err != nil {
		t.Fatal(err)
	}
	fx.nm.mu.Lock()
	dict := fx.nm.addAndActive[0]
	fx.nm.mu.Unlock()
	security := dict["802-11-wireless-security"]
	if variantString(security["key-mgmt"]) != "wpa-psk" || variantString(security["psk"]) != "correct horse" {
		t.Errorf("security = %v", security)
	}
	if _, locked := dict[TypeWifi]["bssid"]; locked {
		t.Error("an ordinary SSID was locked to its BSSID")
	}
	if dictReader(dict).str("connection", "id") != "cafe" {
		t.Errorf("connection = %v", dict["connection"])
	}
}

func TestAManufacturerDefaultSSIDIsLockedToItsRouter(t *testing.T) {
	fx, w := wifiFixture(t, nil)
	ap := fx.nm.wifi.addAP(fakeAP{ssid: "NETGEAR", strength: 70, bssid: "AA:BB:CC:DD:EE:FF"})
	if err := w.Connect(t.Context(), ap, ""); err != nil {
		t.Fatal(err)
	}
	fx.nm.mu.Lock()
	dict := fx.nm.addAndActive[0]
	fx.nm.mu.Unlock()
	if got, _ := dict[TypeWifi]["bssid"].Value().([]byte); !slices.Equal(got, []byte{0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF}) {
		t.Errorf("bssid = %v", dict[TypeWifi]["bssid"])
	}
	if _, ok := dict[SettingWifiSecurity]; ok {
		t.Error("an open network got a security section")
	}
}

func TestASavedNetworkReusesItsProfileAndTakesANewPassword(t *testing.T) {
	fx, w := wifiFixture(t, withProfiles(wifiConnection("home-uuid", "Home", []byte("home"))))
	ap := fx.nm.wifi.addAP(fakeAP{ssid: "home", strength: 70, flags: nmbus.APPrivacy, rsn: nmbus.KeyMgmtSAE})
	if err := w.Connect(t.Context(), ap, "new-pass"); err != nil {
		t.Fatal(err)
	}
	fx.nm.mu.Lock()
	created := len(fx.nm.addAndActive)
	activated := slices.Clone(fx.nm.activations)
	fx.nm.mu.Unlock()
	if created != 0 || !slices.Equal(activated, []dbus.ObjectPath{settingPath(1)}) {
		t.Errorf("created %d, activated %v; the saved profile must be reused", created, activated)
	}
	stored, _ := fx.nm.profile(settingPath(1))
	if sec := stored[SettingWifiSecurity]; variantString(sec["key-mgmt"]) != "sae" || variantString(sec["psk"]) != "new-pass" {
		t.Errorf("stored security = %v", sec)
	}
	// Without a password the saved one is left alone.
	before, _ := fx.nm.profile(settingPath(1))
	if err := w.Connect(t.Context(), ap, ""); err != nil {
		t.Fatal(err)
	}
	after, _ := fx.nm.profile(settingPath(1))
	if variantString(after[SettingWifiSecurity]["psk"]) != variantString(before[SettingWifiSecurity]["psk"]) {
		t.Error("connecting without a password rewrote the saved one")
	}
}

func TestForgetDeletesEveryProfileOfTheNetwork(t *testing.T) {
	fx, w := wifiFixture(t, withProfiles(
		wifiConnection("a", "Home", []byte("home")),
		wifiConnection("b", "Home 2", []byte("home")),
		wifiConnection("c", "Cafe", []byte("cafe")),
	))
	if known := w.KnownSSIDs(); !known["home"] || !known["cafe"] || known["other"] {
		t.Errorf("known = %v", known)
	}
	if err := w.Forget(t.Context(), "home"); err != nil {
		t.Fatalf("forget: %v", err)
	}
	waittest.Until(t, func() bool { return len(fx.svc.Settings.ForSSID([]byte("home"))) == 0 }, "the profiles to go")
	if len(fx.svc.Settings.ForSSID([]byte("cafe"))) != 1 {
		t.Error("forgetting home deleted another network's profile")
	}
}

func TestForgetReportsARefusedDeleteAndDeletesTheRest(t *testing.T) {
	fx, w := wifiFixture(t, withProfiles(
		wifiConnection("a", "Home", []byte("home")),
		wifiConnection("b", "Home 2", []byte("home")),
	))
	refused := fx.svc.Settings.ForSSID([]byte("home"))[0].Path
	fx.nm.mu.Lock()
	fx.nm.deleteErr = map[dbus.ObjectPath]*dbus.Error{refused: dbus.NewError("org.freedesktop.NetworkManager.Settings.PermissionDenied", []any{"not allowed"})}
	fx.nm.mu.Unlock()
	err := w.Forget(t.Context(), "home")
	if err == nil || !strings.Contains(err.Error(), "not allowed") || !strings.Contains(err.Error(), string(refused)) {
		t.Fatalf("forget = %v, want the refusal naming the profile", err)
	}
	waittest.Until(t, func() bool { return len(fx.svc.Settings.ForSSID([]byte("home"))) == 1 }, "the other profile to go")
	if left := fx.svc.Settings.ForSSID([]byte("home")); left[0].Path != refused {
		t.Errorf("left %s, want only the refused %s", left[0].Path, refused)
	}
}

func TestTheRadioAndTheScan(t *testing.T) {
	fx, w := wifiFixture(t, nil)
	must(t, w.SetEnabled(t.Context(), false))
	if on, err := w.Enabled(t.Context()); err != nil || on {
		t.Errorf("enabled = %v, %v", on, err)
	}
	must(t, w.SetEnabled(t.Context(), true))
	if on, _ := w.Enabled(t.Context()); !on {
		t.Error("the radio did not come back on")
	}
	fx.nm.wifi.addAP(fakeAP{ssid: "cafe", strength: 50})
	aps, err := w.AccessPoints(t.Context())
	if err != nil || len(aps) != 1 || aps[0].Name() != "cafe" || aps[0].Strength != 50 {
		t.Errorf("aps = %+v, %v", aps, err)
	}
	// No active connection: disconnecting is a no-op.
	must(t, w.Disconnect(t.Context()))
}

func TestAScanIsWaitedForByNMsSignalAndNotAskedFor(t *testing.T) {
	var calls atomic.Int32
	f := startFakeNM(t)
	n := nm{conn: f.client(dbus.WithOutgoingInterceptor(func(msg *dbus.Message) {
		if msg.Type == dbus.TypeMethodCall && msg.Headers[dbus.FieldDestination].Value() == networkmanager.BusName {
			calls.Add(1)
		}
	}))}
	w := &Wifi{nm: n, Device: fakeWifiPath}
	finish := f.wifi.holdScans()
	returned := make(chan struct{})
	go func() {
		w.ScanAndWait(t.Context(), time.Minute)
		close(returned)
	}()
	waittest.Until(t, func() bool { return f.wifi.scanCount() == 1 }, "the scan request")
	select {
	case <-returned:
		t.Fatal("returned before the scan was done")
	case <-time.After(2 * quietWindow):
	}
	finish()
	waittest.For(t, returned, "the wait to end with the scan")
	if got := calls.Load(); got != 1 {
		t.Errorf("%d calls to NM, want the scan request alone", got)
	}
	if rules := dbustest.MatchRules(t, n.conn); len(rules) != 0 {
		t.Errorf("the scan left the match rules %q", rules)
	}
}

func TestAScanThatNeverEndsIsLeftAfterTheTimeout(t *testing.T) {
	f := startFakeNM(t)
	f.wifi.holdScans()
	w := &Wifi{nm: nm{conn: f.client()}, Device: fakeWifiPath}
	returned := make(chan struct{})
	go func() {
		w.ScanAndWait(t.Context(), quietWindow)
		close(returned)
	}()
	waittest.For(t, returned, "the wait to time out")
}

func TestAScanNMRefusesIsWaitedForAndOneItFailsIsNot(t *testing.T) {
	for name, waits := range map[string]bool{errScanNotAllowed: true, dbusx.NameFailed: false} {
		t.Run(name, func(t *testing.T) {
			f := startFakeNM(t)
			f.wifi.refuseScans(dbus.NewError(name, []any{"no"}))
			w := &Wifi{nm: nm{conn: f.client()}, Device: fakeWifiPath}
			returned := make(chan struct{})
			go func() {
				w.ScanAndWait(t.Context(), time.Minute)
				close(returned)
			}()
			waittest.Until(t, func() bool { return f.wifi.scanCount() > 0 }, "the scan to be asked for")
			if waits {
				select {
				case <-returned:
					t.Fatal("a scan already running was not waited for")
				case <-time.After(quietWindow):
				}
				f.wifi.finishScan()
			}
			waittest.For(t, returned, "the wait to end")
		})
	}
}

func TestNewHiddenNetworkRefusesWhatANameAndPasswordCannotJoin(t *testing.T) {
	for _, tc := range []struct {
		name     string
		security SecurityType
		want     error
	}{
		{"", SecurityWPA2, ErrHiddenNameEmpty},
		{strings.Repeat("x", MaxSSIDBytes+1), SecurityWPA2, ErrHiddenNameTooLong},
		{strings.Repeat("é", MaxSSIDBytes/2+1), SecurityNone, ErrHiddenNameTooLong},
		{"", SecurityEnterprise, ErrHiddenNameEmpty},
	} {
		if _, err := NewHiddenNetwork(tc.name, tc.security); !errors.Is(err, tc.want) {
			t.Errorf("NewHiddenNetwork(%q, %v) = %v, want %v", tc.name, tc.security, err, tc.want)
		}
	}
	net, err := NewHiddenNetwork(strings.Repeat("x", MaxSSIDBytes), SecurityWPA3)
	if err != nil || net.Name() != strings.Repeat("x", MaxSSIDBytes) || net.Security() != SecurityWPA3 {
		t.Errorf("a 32-byte WPA3 name = %+v, %v; want it accepted", net, err)
	}
	if net, err := NewHiddenNetwork("corp", SecurityEnterprise); err != nil || net.Security() != SecurityEnterprise {
		t.Errorf("a hidden enterprise network = %+v, %v; want it accepted", net, err)
	}
}

func hiddenNetwork(t *testing.T, name string, security SecurityType) HiddenNetwork {
	t.Helper()
	net, err := NewHiddenNetwork(name, security)
	if err != nil {
		t.Fatal(err)
	}
	return net
}

func TestAHiddenNetworkGetsAProfileNMProbesForByName(t *testing.T) {
	fx, w := wifiFixture(t, nil)
	if err := w.JoinHidden(t.Context(), hiddenNetwork(t, "lab", SecurityWPA2), "correct horse"); err != nil {
		t.Fatal(err)
	}
	fx.nm.mu.Lock()
	added, specifics := slices.Clone(fx.nm.addAndActive), slices.Clone(fx.nm.specifics)
	fx.nm.mu.Unlock()
	if len(added) != 1 || !slices.Equal(specifics, []dbus.ObjectPath{rootPath}) {
		t.Fatalf("added %d profiles for %v, want one with no access point named", len(added), specifics)
	}
	dict := added[0]
	wireless := dict[TypeWifi]
	if ssid, _ := wireless["ssid"].Value().([]byte); string(ssid) != "lab" {
		t.Errorf("ssid = %q", ssid)
	}
	if hidden, _ := wireless["hidden"].Value().(bool); !hidden {
		t.Error("the profile is not marked hidden, so NM never probes for it")
	}
	security := dict[SettingWifiSecurity]
	if variantString(security["key-mgmt"]) != "wpa-psk" || variantString(security["psk"]) != "correct horse" {
		t.Errorf("security = %v", security)
	}
	if dictReader(dict).str("connection", "id") != "lab" {
		t.Errorf("connection = %v", dict["connection"])
	}
}

func TestAnOpenHiddenNetworkGetsNoSecurity(t *testing.T) {
	fx, w := wifiFixture(t, nil)
	if err := w.JoinHidden(t.Context(), hiddenNetwork(t, "guest", SecurityNone), ""); err != nil {
		t.Fatal(err)
	}
	fx.nm.mu.Lock()
	dict := fx.nm.addAndActive[0]
	fx.nm.mu.Unlock()
	if _, ok := dict[SettingWifiSecurity]; ok {
		t.Error("an open hidden network got a security section")
	}
}

func TestASecuredHiddenNetworkNeedsAPasswordUnlessSaved(t *testing.T) {
	fx, w := wifiFixture(t, withProfiles(wifiConnection("lab-uuid", "Lab", []byte("lab"))))
	if err := w.JoinHidden(t.Context(), hiddenNetwork(t, "other", SecurityWPA2), ""); !errors.Is(err, ErrPasswordNeeded) {
		t.Errorf("an unsaved secured network without a password = %v, want %v", err, ErrPasswordNeeded)
	}
	if err := w.JoinHidden(t.Context(), hiddenNetwork(t, "lab", SecurityWPA2), ""); err != nil {
		t.Fatalf("the saved network: %v", err)
	}
	fx.nm.mu.Lock()
	created, activated, specifics := len(fx.nm.addAndActive), slices.Clone(fx.nm.activations), slices.Clone(fx.nm.specifics)
	fx.nm.mu.Unlock()
	if created != 0 || !slices.Equal(activated, []dbus.ObjectPath{settingPath(1)}) || !slices.Equal(specifics, []dbus.ObjectPath{rootPath}) {
		t.Errorf("created %d, activated %v on %v; want the saved profile reused with no access point named", created, activated, specifics)
	}
}

func TestJoinHiddenAndWaitFollowsTheDeviceUp(t *testing.T) {
	fx, w := wifiFixture(t, nil)
	done := make(chan error, 1)
	go func() {
		done <- w.JoinHiddenAndWait(t.Context(), hiddenNetwork(t, "lab", SecurityNone), "", func(DeviceState) {})
	}()
	fx.nm.addedAndActivated(t)
	fx.nm.wifi.deviceState(DeviceFailed, DeviceReasonSSIDNotFound)
	err := waittest.For(t, done, "the join to finish")
	if ce, ok := errors.AsType[*ConnectError](err); !ok || ce.Failure != FailureNotFound {
		t.Fatalf("a hidden network that never answered = %v, want not found", err)
	}
}

func TestASavedEnterpriseNetworkConnectsByItsProfile(t *testing.T) {
	fx, w := wifiFixture(t, withProfiles(wifiConnection("edu-uuid", "eduroam", []byte("eduroam"))))
	ap := fx.nm.wifi.addAP(fakeAP{ssid: "eduroam", strength: 70, flags: nmbus.APPrivacy, rsn: nmbus.KeyMgmt8021X})
	if err := w.Connect(t.Context(), ap, ""); err != nil {
		t.Fatal(err)
	}
	fx.nm.mu.Lock()
	created, activated, specifics := len(fx.nm.addAndActive), slices.Clone(fx.nm.activations), slices.Clone(fx.nm.specifics)
	fx.nm.mu.Unlock()
	if created != 0 || !slices.Equal(activated, []dbus.ObjectPath{settingPath(1)}) || !slices.Equal(specifics, []dbus.ObjectPath{ap}) {
		t.Errorf("created %d, activated %v on %v; want the saved profile on its access point", created, activated, specifics)
	}
	stored, _ := fx.nm.profile(settingPath(1))
	if _, rewritten := stored[SettingWifiSecurity]; rewritten {
		t.Error("connecting a saved enterprise network rewrote its security")
	}
}

func TestConnectAndWaitReportsStepsUntilActivated(t *testing.T) {
	fx, w := wifiFixture(t, nil)
	ap := fx.nm.wifi.addAP(fakeAP{ssid: "cafe", strength: 50})
	var steps []DeviceState
	done := make(chan error, 1)
	go func() {
		done <- w.ConnectAndWait(t.Context(), ap, "", func(s DeviceState) { steps = append(steps, s) })
	}()
	fx.nm.addedAndActivated(t)
	fx.nm.wifi.deviceState(DeviceDisconnected, DeviceReasonNewActivation)
	fx.nm.wifi.deviceState(DeviceIPConfig, DeviceReasonNone)
	fx.nm.wifi.deviceState(DeviceActivated, DeviceReasonNone)
	err := waittest.For(t, done, "the connect to finish")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(steps, []DeviceState{DevicePrepare, DeviceIPConfig}) {
		t.Errorf("steps = %v; a transient disconnect is not a step", steps)
	}
}

func TestConnectAndWaitNamesAWrongPassword(t *testing.T) {
	fx, w := wifiFixture(t, nil)
	ap := fx.nm.wifi.addAP(fakeAP{ssid: "cafe", strength: 50, rsn: nmbus.KeyMgmtPSK})
	done := make(chan error, 1)
	go func() { done <- w.ConnectAndWait(t.Context(), ap, "wrong", nil) }()
	fx.nm.addedAndActivated(t)
	fx.nm.wifi.deviceState(DeviceNeedAuth, DeviceReasonNone)
	fx.nm.wifi.deviceState(DeviceFailed, DeviceReasonNoSecrets)
	err := <-done
	if ce, ok := errors.AsType[*ConnectError](err); !ok || ce.Failure != FailureAuth {
		t.Errorf("err = %v, want an auth failure", err)
	}
}

// Only NetworkManager moves the device: a peer that announces the
// device activated does not end a connect that NM then fails, and the
// connect's watch leaves the service's connection as it found it.
func TestConnectAndWaitFollowsNetworkManagerOnly(t *testing.T) {
	fx, w := wifiFixture(t, nil)
	ap := fx.nm.wifi.addAP(fakeAP{ssid: "cafe", strength: 50, rsn: nmbus.KeyMgmtPSK})
	before := dbustest.MatchRules(t, w.nm.conn)
	done := make(chan error, 1)
	go func() { done <- w.ConnectAndWait(t.Context(), ap, "wrong", nil) }()
	fx.nm.addedAndActivated(t)
	impostor := fx.nm.client()
	must(t, impostor.Emit(fakeWifiPath, nmbus.Device+".StateChanged", uint32(DeviceActivated), uint32(DeviceIPConfig), uint32(DeviceReasonNone)))
	must(t, dbustest.RoundTrip(impostor))
	fx.nm.wifi.deviceState(DeviceFailed, DeviceReasonNoSecrets)
	err := waittest.For(t, done, "the connect to finish")
	if ce, ok := errors.AsType[*ConnectError](err); !ok || ce.Failure != FailureAuth {
		t.Fatalf("err = %v, want NM's auth failure: the impostor's activation ended the connect", err)
	}
	after := dbustest.MatchRules(t, w.nm.conn)
	slices.Sort(before)
	slices.Sort(after)
	if !slices.Equal(after, before) {
		t.Fatalf("the connect left the match rules %q, want the %q before it", after, before)
	}
}

func TestDeviceFailureVocabulary(t *testing.T) {
	for reason, want := range map[DeviceReason]ConnectFailure{
		DeviceReasonNoSecrets:           FailureAuth,
		DeviceReasonSupplicantFailed:    FailureAuth,
		DeviceReasonSupplicantTimeout:   FailureTimeout,
		DeviceReasonSSIDNotFound:        FailureNotFound,
		DeviceReasonIPConfigUnavailable: FailureIPConfig,
		DeviceReasonUserRequested:       FailureSuperseded,
		DeviceReason(99):                FailureGeneric,
	} {
		if got := classifyDeviceFailure(reason); got != want {
			t.Errorf("reason %d = %v, want %v", reason, got, want)
		}
	}
	started := func() *joinWatch {
		j := &joinWatch{}
		if done, _ := j.step(DevicePrepare, DeviceReasonNone); done {
			t.Fatal("the activation's start ended the watch")
		}
		return j
	}
	if done, _ := started().step(DeviceDisconnected, DeviceReasonUnknown); done {
		t.Error("a transient disconnect ended the watch")
	}
	if done, err := started().step(DeviceDisconnected, DeviceReasonSSIDNotFound); !done || err == nil {
		t.Error("a real disconnect did not end the watch")
	}
}

func TestAJoinIgnoresTheReplacedConnectionsLateTransitions(t *testing.T) {
	var seen []DeviceState
	j := &joinWatch{progress: func(s DeviceState) { seen = append(seen, s) }}
	for _, late := range []struct {
		state  DeviceState
		reason DeviceReason
	}{
		{DeviceDeactivating, DeviceReasonUserRequested},
		{DeviceDisconnected, DeviceReasonUserRequested},
		{DeviceFailed, DeviceReasonSupplicantFailed},
	} {
		if done, err := j.step(late.state, late.reason); done || err != nil {
			t.Fatalf("the replaced connection's %d (reason %d) ended the join: %v", late.state, late.reason, err)
		}
	}
	if len(seen) != 0 {
		t.Fatalf("the replaced connection's transitions were reported as progress: %v", seen)
	}
	for _, s := range []DeviceState{DevicePrepare, DeviceConfig, DeviceIPConfig} {
		if done, _ := j.step(s, DeviceReasonNone); done {
			t.Fatalf("%d ended the join", s)
		}
	}
	if done, err := j.step(DeviceDisconnected, DeviceReasonUserRequested); !done || err == nil {
		t.Error("a disconnect after the join's own activation started did not end it")
	}
	if !slices.Equal(seen, []DeviceState{DevicePrepare, DeviceConfig, DeviceIPConfig}) {
		t.Errorf("progress %v, want the join's own states", seen)
	}
}
