package groups

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/mcp"
)

type fakeNetwork struct {
	snapshot      network.Snapshot
	statusErr     error
	details       map[network.Link]network.LinkDetails
	detailsErr    error
	wifiEnabled   bool
	networks      []NetworkWifi
	profiles      []NetworkProfile
	vpns          []NetworkVPN
	err           error
	scanCalls     int
	connectSSID   string
	connectPass   string
	disconnect    int
	forgetSSID    string
	vpnConnect    string
	vpnDisconnect string
	setWifi       *bool
}

func (f *fakeNetwork) Status(context.Context) (network.Snapshot, error) {
	return f.snapshot, f.statusErr
}

func (f *fakeNetwork) LinkDetails(_ context.Context, k network.Link) (network.LinkDetails, bool, error) {
	if f.detailsErr != nil {
		return network.LinkDetails{}, false, f.detailsErr
	}
	d, ok := f.details[k]
	return d, ok, nil
}
func (f *fakeNetwork) WifiEnabled(context.Context) (bool, error) { return f.wifiEnabled, f.err }
func (f *fakeNetwork) SetWifiEnabled(_ context.Context, on bool) error {
	if f.err != nil {
		return f.err
	}
	f.setWifi = &on
	return nil
}

func (f *fakeNetwork) ScanWifi(context.Context) error {
	f.scanCalls++
	return f.err
}

func (f *fakeNetwork) WifiNetworks(context.Context) ([]NetworkWifi, error) {
	return f.networks, f.err
}

func (f *fakeNetwork) ConnectWifi(_ context.Context, ssid, password string) error {
	if f.err != nil {
		return f.err
	}
	f.connectSSID, f.connectPass = ssid, password
	return nil
}

func (f *fakeNetwork) DisconnectWifi(context.Context) error {
	f.disconnect++
	return f.err
}

func (f *fakeNetwork) ForgetWifi(_ context.Context, ssid string) error {
	f.forgetSSID = ssid
	return f.err
}

func (f *fakeNetwork) Profiles(context.Context) ([]NetworkProfile, error) {
	return f.profiles, f.err
}
func (f *fakeNetwork) VPNs(context.Context) ([]NetworkVPN, error) { return f.vpns, f.err }
func (f *fakeNetwork) ConnectVPN(_ context.Context, uuid string) error {
	if f.err != nil {
		return f.err
	}
	f.vpnConnect = uuid
	return nil
}

func (f *fakeNetwork) DisconnectVPN(_ context.Context, uuid string) error {
	if f.err != nil {
		return f.err
	}
	f.vpnDisconnect = uuid
	return nil
}

func networkFixture() *fakeNetwork {
	profiles := make([]NetworkProfile, 250)
	for i := range profiles {
		profiles[i] = NetworkProfile{UUID: fmt.Sprintf("u-%d", i), ID: fmt.Sprintf("Profile %d", i), Type: "802-11-wireless"}
	}
	return &fakeNetwork{
		snapshot: network.Snapshot{
			WifiEnabled: true, Primary: network.ConnectionWifi, Connectivity: network.ConnectivityFull,
			HasWifi: true, Wifi: network.StatusConnected, WifiSSID: "home", WifiStrength: 77, WifiIP4: "192.168.1.5",
		},
		details: map[network.Link]network.LinkDetails{
			network.LinkWifi: {HardwareAddress: "aa:bb", Gateway: "192.168.1.1", DNS: []string{"1.1.1.1"}},
		},
		wifiEnabled: true,
		networks: []NetworkWifi{
			{SSID: "home", Security: "WPA2", Strength: 77, Connected: true, Saved: true},
			{SSID: "cafe", Security: "Open", Strength: 40},
			{SSID: "work", Security: "WPA3", Strength: 60},
		},
		profiles: profiles,
		vpns:     []NetworkVPN{{UUID: "v1", Name: "Work VPN", State: "connected"}},
	}
}

func TestNetworkStatusWifiProfilesAndVPNs(t *testing.T) {
	fn := networkFixture()
	g := NewNetworkGroup(fn)
	res, err := callTool(t, g, mcp.DefaultSettings(), nil, "network.status", "")
	if err != nil {
		t.Fatal(err)
	}
	status := res.Data.(map[string]any)
	if status["primary"] != "wifi" || status["connectivity"] != "full" || status["wifi"] != "connected" || status["wifi_ssid"] != "home" {
		t.Fatalf("status = %#v", status)
	}
	if _, ok := status["wifi_details"]; !ok {
		t.Fatalf("wifi details missing: %#v", status)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "network.wifi_list", `{"limit":2}`)
	if err != nil {
		t.Fatal(err)
	}
	list := res.Data.(map[string]any)
	networks := list["networks"].(mcp.Page[NetworkWifi])
	if len(networks.Items) != 2 || networks.NextCursor != "2" || list["enabled"] != true {
		t.Fatalf("wifi page = %#v", list)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "network.wifi_scan", `{"limit":1}`); err != nil {
		t.Fatal(err)
	}
	if fn.scanCalls != 1 {
		t.Fatalf("scan calls = %d", fn.scanCalls)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "network.wifi_enable", `{"enabled":false}`); err != nil {
		t.Fatal(err)
	}
	if fn.setWifi == nil || *fn.setWifi {
		t.Fatal("wifi_enable did not disable")
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "network.wifi_connect", `{"ssid":"home","password":"secret"}`); err != nil {
		t.Fatal(err)
	}
	if fn.connectSSID != "home" || fn.connectPass != "secret" {
		t.Fatalf("connect = %q %q", fn.connectSSID, fn.connectPass)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "network.wifi_disconnect", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), &recordingConfirmer{allow: true}, "network.wifi_forget", `{"ssid":"cafe"}`); err != nil {
		t.Fatal(err)
	}
	if fn.disconnect != 1 || fn.forgetSSID != "cafe" {
		t.Fatalf("disconnect=%d forget=%q", fn.disconnect, fn.forgetSSID)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "network.profiles", `{"limit":1000}`)
	if err != nil {
		t.Fatal(err)
	}
	profiles := res.Data.(mcp.Page[NetworkProfile])
	if len(profiles.Items) != 200 || profiles.NextCursor != "200" {
		t.Fatalf("over-cap profiles = %d cursor=%q", len(profiles.Items), profiles.NextCursor)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "network.vpns", "")
	if err != nil {
		t.Fatal(err)
	}
	if vpns := res.Data.(mcp.Page[NetworkVPN]); len(vpns.Items) != 1 || vpns.Items[0].Name != "Work VPN" {
		t.Fatalf("vpns = %+v", vpns)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "network.vpn_connect", `{"uuid":"v1"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "network.vpn_disconnect", `{"uuid":"v1"}`); err != nil {
		t.Fatal(err)
	}
	if fn.vpnConnect != "v1" || fn.vpnDisconnect != "v1" {
		t.Fatalf("vpn calls = %q %q", fn.vpnConnect, fn.vpnDisconnect)
	}
}

func TestNetworkRefusesBadValuesAndServiceErrors(t *testing.T) {
	g := NewNetworkGroup(networkFixture())
	for _, tc := range []struct{ tool, args string }{
		{"network.wifi_connect", `{}`},
		{"network.wifi_forget", `{}`},
		{"network.vpn_connect", `{}`},
		{"network.vpn_disconnect", `{}`},
		{"network.profiles", `{"cursor":"bad"}`},
	} {
		if _, err := callTool(t, g, mcp.DefaultSettings(), nil, tc.tool, tc.args); err == nil {
			t.Errorf("%s %s: no error", tc.tool, tc.args)
		}
	}
	sentinel := errors.New("networkmanager is not running")
	g = NewNetworkGroup(&fakeNetwork{statusErr: sentinel, err: sentinel})
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "network.status", ""); !errors.Is(err, sentinel) {
		t.Fatalf("status error = %v, want %v", err, sentinel)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "network.wifi_list", ""); !errors.Is(err, sentinel) {
		t.Fatalf("wifi error = %v, want %v", err, sentinel)
	}
	g = NewNetworkGroup(&fakeNetwork{detailsErr: sentinel})
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "network.status", ""); !errors.Is(err, sentinel) {
		t.Fatalf("details error = %v, want %v", err, sentinel)
	}
}
