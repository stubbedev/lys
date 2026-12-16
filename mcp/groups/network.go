package groups

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/mcp"
)

type NetworkWifi struct {
	SSID      string `json:"ssid"`
	Security  string `json:"security"`
	Strength  uint8  `json:"strength"`
	Frequency uint32 `json:"frequency,omitempty"`
	Connected bool   `json:"connected,omitempty"`
	Saved     bool   `json:"saved,omitempty"`
}

type NetworkProfile struct {
	UUID        string `json:"uuid"`
	ID          string `json:"id"`
	Type        string `json:"type"`
	SSID        string `json:"ssid,omitempty"`
	Autoconnect bool   `json:"autoconnect"`
	Active      bool   `json:"active"`
}

type NetworkVPN struct {
	UUID      string `json:"uuid"`
	Name      string `json:"name"`
	WireGuard bool   `json:"wireguard"`
	State     string `json:"state"`
}

type NetworkService interface {
	Status(context.Context) (network.Snapshot, error)
	LinkDetails(context.Context, network.Link) (network.LinkDetails, bool, error)
	WifiEnabled(context.Context) (bool, error)
	SetWifiEnabled(context.Context, bool) error
	ScanWifi(context.Context) error
	WifiNetworks(context.Context) ([]NetworkWifi, error)
	ConnectWifi(context.Context, string, string) error
	DisconnectWifi(context.Context) error
	ForgetWifi(context.Context, string) error
	Profiles(context.Context) ([]NetworkProfile, error)
	VPNs(context.Context) ([]NetworkVPN, error)
	ConnectVPN(context.Context, string) error
	DisconnectVPN(context.Context, string) error
}

type NetworkGroup struct {
	svc NetworkService
}

func NewNetworkGroup(svc NetworkService) *NetworkGroup { return &NetworkGroup{svc: svc} }

func (g *NetworkGroup) Name() string              { return "network" }
func (g *NetworkGroup) Resources() []mcp.Resource { return nil }

func networkStatusName(s network.Status) string {
	switch s {
	case network.StatusConnected:
		return "connected"
	case network.StatusConnecting:
		return "connecting"
	}
	return "disconnected"
}

func networkConnectivityName(c network.Connectivity) string {
	switch c {
	case network.ConnectivityNone:
		return "none"
	case network.ConnectivityPortal:
		return "portal"
	case network.ConnectivityLimited:
		return "limited"
	case network.ConnectivityFull:
		return "full"
	case network.ConnectivitySite:
		return "site"
	}
	return "unknown"
}

func networkPrimaryName(c network.ConnectionType) string {
	switch c {
	case network.ConnectionWifi:
		return "wifi"
	case network.ConnectionWired:
		return "wired"
	case network.ConnectionVPN:
		return "vpn"
	case network.ConnectionWireGuard:
		return "wireguard"
	case network.ConnectionBluetooth:
		return "bluetooth"
	case network.ConnectionOther:
		return "other"
	}
	return "none"
}

func networkLinkDetails(d network.LinkDetails) map[string]any {
	out := map[string]any{"hardware_address": d.HardwareAddress, "gateway": d.Gateway, "dns": d.DNS, "ip6": d.IP6}
	return out
}

func (g *NetworkGroup) Tools() []mcp.Tool {
	wifiList := func(name, desc string, scan bool) mcp.Tool {
		return mcp.Tool{
			Name: name, Description: desc, Effect: mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"limit": mcp.Int("Count"), "cursor": mcp.Str("Page cursor")}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Limit  uint32 `json:"limit"`
					Cursor string `json:"cursor"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if scan {
					if err := g.svc.ScanWifi(ctx); err != nil {
						return mcp.Result{}, err
					}
				}
				enabled, err := g.svc.WifiEnabled(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				networks, err := g.svc.WifiNetworks(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				limit := capped(a.Limit, 50, 200)
				page, err := pageSlice(networks, limit, a.Cursor)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"enabled": enabled, "networks": page}}, nil
			},
		}
	}
	return []mcp.Tool{
		{
			Name: "network.status", Description: "Read NetworkManager connectivity, active link and Wi-Fi state.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				st, err := g.svc.Status(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				out := map[string]any{
					"wifi_enabled":   st.WifiEnabled,
					"primary":        networkPrimaryName(st.Primary),
					"connectivity":   networkConnectivityName(st.Connectivity),
					"has_wifi":       st.HasWifi,
					"has_wired":      st.HasWired,
					"wifi":           networkStatusName(st.Wifi),
					"wired":          networkStatusName(st.Wired),
					"wifi_ssid":      st.WifiSSID,
					"wifi_strength":  st.WifiStrength,
					"wifi_frequency": st.WifiFrequency,
					"wifi_ip4":       st.WifiIP4,
					"wired_speed":    st.WiredSpeed,
					"wired_ip4":      st.WiredIP4,
				}
				if d, ok, err := g.svc.LinkDetails(ctx, network.LinkWifi); err != nil {
					return mcp.Result{}, err
				} else if ok {
					out["wifi_details"] = networkLinkDetails(d)
				}
				if d, ok, err := g.svc.LinkDetails(ctx, network.LinkWired); err != nil {
					return mcp.Result{}, err
				} else if ok {
					out["wired_details"] = networkLinkDetails(d)
				}
				return mcp.Result{Data: out}, nil
			},
		},
		wifiList("network.wifi_list", "List visible and saved Wi-Fi networks.", false),
		wifiList("network.wifi_scan", "Ask NetworkManager to scan and list Wi-Fi networks.", true),
		{
			Name: "network.wifi_enable", Description: "Turn Wi-Fi on or off.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"enabled": mcp.Bool("On or off")}, "enabled"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Enabled bool `json:"enabled"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.svc.SetWifiEnabled(ctx, a.Enabled); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"enabled": a.Enabled}}, nil
			},
		},
		{
			Name: "network.wifi_connect", Description: "Join a Wi-Fi network by SSID.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"ssid": mcp.Str("Network name"), "password": mcp.Str("Password")}, "ssid"),
			Summary: func(raw json.RawMessage) string {
				var a struct {
					SSID string `json:"ssid"`
				}
				_ = json.Unmarshal(raw, &a)
				return "connect Wi-Fi " + a.SSID
			},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					SSID     string `json:"ssid"`
					Password string `json:"password"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.SSID == "" {
					return mcp.Result{}, errors.New("ssid is required")
				}
				if err := g.svc.ConnectWifi(ctx, a.SSID, a.Password); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"connected": a.SSID}}, nil
			},
		},
		{
			Name: "network.wifi_disconnect", Description: "Disconnect the active Wi-Fi connection.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				if err := g.svc.DisconnectWifi(ctx); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"disconnected": true}}, nil
			},
		},
		{
			Name: "network.wifi_forget", Description: "Delete every saved profile for a Wi-Fi network.",
			Effect:      mcp.EffectDestructive,
			InputSchema: mcp.Schema(map[string]any{"ssid": mcp.Str("Network name")}, "ssid"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					SSID string `json:"ssid"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.SSID == "" {
					return mcp.Result{}, errors.New("ssid is required")
				}
				if err := g.svc.ForgetWifi(ctx, a.SSID); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"forgotten": a.SSID}}, nil
			},
		},
		{
			Name: "network.profiles", Description: "List saved NetworkManager connection profiles.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"limit": mcp.Int("Count"), "cursor": mcp.Str("Page cursor")}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Limit  uint32 `json:"limit"`
					Cursor string `json:"cursor"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				profiles, err := g.svc.Profiles(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				page, err := pageSlice(profiles, capped(a.Limit, 50, 200), a.Cursor)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: page}, nil
			},
		},
		{
			Name: "network.vpns", Description: "List saved VPN profiles and their states.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"limit": mcp.Int("Count"), "cursor": mcp.Str("Page cursor")}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Limit  uint32 `json:"limit"`
					Cursor string `json:"cursor"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				vpns, err := g.svc.VPNs(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				page, err := pageSlice(vpns, capped(a.Limit, 50, 200), a.Cursor)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: page}, nil
			},
		},
		{
			Name: "network.vpn_connect", Description: "Bring up a saved VPN profile by UUID.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"uuid": mcp.Str("VPN profile UUID")}, "uuid"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					UUID string `json:"uuid"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.UUID == "" {
					return mcp.Result{}, errors.New("uuid is required")
				}
				if err := g.svc.ConnectVPN(ctx, a.UUID); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"uuid": a.UUID, "connect_requested": true}}, nil
			},
		},
		{
			Name: "network.vpn_disconnect", Description: "Take down a saved VPN profile by UUID.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"uuid": mcp.Str("VPN profile UUID")}, "uuid"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					UUID string `json:"uuid"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.UUID == "" {
					return mcp.Result{}, errors.New("uuid is required")
				}
				if err := g.svc.DisconnectVPN(ctx, a.UUID); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"uuid": a.UUID, "disconnected": true}}, nil
			},
		},
	}
}
