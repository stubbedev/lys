//go:build vm

package network

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/network/openconnect"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

const (
	vmSSID             = "lys-vm"
	vmPassword         = "correct horse battery"
	vmDialWait         = 10 * time.Second
	vmScanWait         = 10 * time.Second
	vmSystemBusAddress = "unix:path=/run/dbus/system_bus_socket"
)

func vmSystemBus(t *testing.T) *dbus.Conn {
	t.Helper()
	conn, err := dbus.Connect(vmSystemBusAddress)
	if err != nil {
		t.Fatalf("the VM's system bus: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func vmService(t *testing.T) *Service {
	t.Helper()
	svc, err := StartConnections(t.Context(), vmSystemBus(t))
	if err != nil {
		t.Fatal(err)
	}
	if svc.Wifi == nil {
		t.Fatal("NetworkManager manages no Wi-Fi device in the VM")
	}
	if err := svc.Wifi.Forget(t.Context(), vmSSID); err != nil {
		t.Fatal(err)
	}
	return svc
}

func vmWifi(t *testing.T) *Wifi { return vmService(t).Wifi }

func vmAccessPoint(t *testing.T, w *Wifi) AccessPoint {
	t.Helper()
	var found AccessPoint
	waittest.UntilSlow(t, func() bool {
		w.ScanAndWait(t.Context(), vmScanWait)
		aps, err := w.AccessPoints(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(aps, func(ap AccessPoint) bool { return ap.Name() == vmSSID })
		if i >= 0 {
			found = aps[i]
		}
		return i >= 0
	}, "hostapd's network in a scan")
	return found
}

func TestVMConnectsWithThePasswordAndForgets(t *testing.T) {
	w := vmWifi(t)
	ap := vmAccessPoint(t, w)
	if ap.Security != SecurityWPA2 {
		t.Fatalf("hostapd's network reads as %v, want WPA2", ap.Security)
	}
	if err := w.ConnectAndWait(t.Context(), ap.Path, vmPassword, nil); err != nil {
		t.Fatalf("connecting with the password: %v", err)
	}
	if got, err := w.ActiveSSID(t.Context()); err != nil || got != vmSSID {
		t.Fatalf("connected to %q, %v", got, err)
	}
	if !w.KnownSSIDs()[vmSSID] {
		t.Fatal("the joined network was not saved")
	}
	if err := w.Forget(t.Context(), vmSSID); err != nil {
		t.Fatal(err)
	}
	waittest.UntilSlow(t, func() bool { return !w.KnownSSIDs()[vmSSID] }, "the forgotten network to leave the saved ones")
}

func TestVMSaysAWrongPasswordWasRefused(t *testing.T) {
	w := vmWifi(t)
	ap := vmAccessPoint(t, w)
	err := w.ConnectAndWait(t.Context(), ap.Path, "not the password", nil)
	ce, ok := errors.AsType[*ConnectError](err)
	if !ok || ce.Failure != FailureAuth {
		t.Fatalf("a wrong password ended with %v, want a refused password", err)
	}
	if err := w.Forget(t.Context(), vmSSID); err != nil {
		t.Fatal(err)
	}
}

func TestVMAProxySetOnASavedNetworkKeepsItsPassword(t *testing.T) {
	svc := vmService(t)
	w := svc.Wifi
	ap := vmAccessPoint(t, w)
	if err := w.ConnectAndWait(t.Context(), ap.Path, vmPassword, nil); err != nil {
		t.Fatalf("connecting with the password: %v", err)
	}
	t.Cleanup(func() { _ = w.Forget(context.Background(), vmSSID) })
	var saved []Profile
	waittest.UntilSlow(t, func() bool { saved = svc.Settings.ForSSID([]byte(vmSSID)); return len(saved) == 1 }, "the joined network's one saved profile")
	pac, err := AutoProxy("http://wpad.lys-vm/proxy.pac")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Settings.SetProxy(t.Context(), saved[0].Path, pac); err != nil {
		t.Fatalf("NetworkManager refused the proxy: %v", err)
	}
	if got, err := svc.Settings.Proxy(t.Context(), saved[0].Path); err != nil || got != pac {
		t.Fatalf("the proxy reads back as %+v, %v; want %+v", got, err, pac)
	}
	if err := w.Disconnect(t.Context()); err != nil {
		t.Fatal(err)
	}
	waittest.UntilSlow(t, func() bool {
		active, err := w.ActiveSSID(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return active == ""
	}, "the network to drop")
	if err := w.ConnectAndWait(t.Context(), ap.Path, "", nil); err != nil {
		t.Fatalf("reconnecting without the password after the proxy was set: %v", err)
	}
	if err := svc.Settings.SetProxy(t.Context(), saved[0].Path, NoProxy()); err != nil {
		t.Fatalf("NetworkManager refused no proxy: %v", err)
	}
	if got, err := svc.Settings.Proxy(t.Context(), saved[0].Path); err != nil || got != NoProxy() {
		t.Fatalf("the proxy reads back as %+v, %v; want none", got, err)
	}
}

func TestVMWithoutNetworkManager(t *testing.T) {
	if os.Getenv("LYS_NM_STOPPED") == "" {
		t.Skip("the VM script runs this once NetworkManager is stopped")
	}
	ctx, cancel := context.WithTimeout(t.Context(), vmDialWait)
	defer cancel()
	if svc, err := StartConnections(ctx, vmSystemBus(t)); err == nil {
		t.Fatalf("connections came up without NetworkManager: %+v", svc)
	}
}

func TestVMADeclaredVPNProfileIsOneTheAgentSignsInTo(t *testing.T) {
	uuid := os.Getenv("LYS_VM_VPN_UUID")
	if uuid == "" {
		t.Skip("the VM script names the profile it declares")
	}
	svc, err := StartConnections(t.Context(), vmSystemBus(t))
	if err != nil {
		t.Fatal(err)
	}
	saved, ok := svc.Settings.byUUID(uuid)
	if !ok {
		t.Fatalf("NetworkManager loaded no profile %s", uuid)
	}
	dict, err := svc.Settings.Get(t.Context(), saved.Path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := openconnect.ProfileFrom(dict, uuid, saved.ID)
	if !ok {
		t.Fatalf("the agent does not read %v as an openconnect profile", dict)
	}
	want := openconnect.Profile{
		UUID:     uuid,
		Name:     os.Getenv("LYS_VM_VPN_NAME"),
		Gateway:  os.Getenv("LYS_VM_VPN_GATEWAY"),
		Protocol: os.Getenv("LYS_VM_VPN_PROTOCOL"),
		Username: os.Getenv("LYS_VM_VPN_USERNAME"),
	}
	if got != want {
		t.Fatalf("the agent reads %+v, want %+v", got, want)
	}
	if !openconnect.IsSupported(got) {
		t.Fatalf("the agent does not sign in to %+v", got)
	}
	data := dataOf(t, dict)
	for _, key := range openconnectEphemeral {
		if data[key+"-flags"] != notSaved {
			t.Errorf("%s-flags = %q: NetworkManager would not ask the agent for it on every connect", key, data[key+"-flags"])
		}
	}
	if persistent, _ := dict["vpn"]["persistent"].Value().(bool); !persistent {
		t.Error("vpn.persistent is off: NetworkManager tears the tunnel down with the network under it")
	}
	if saved.Autoconnect {
		t.Error("the declared VPN dials itself")
	}
}
