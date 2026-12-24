package search

import (
	"context"
	"errors"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/pango"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// NetworkDeps are the services the Wi-Fi, VPN and IP address sources
// read, each nil where the shell has none.
type NetworkDeps struct {
	Wifi      WifiNetworks
	VPNs      VPNs
	Addresses LocalAddresses
	Public    PublicAddresses
}

// WifiJoin is how joining a Wi-Fi network goes.
type WifiJoin uint8

// The ways of joining.
const (
	// WifiJoinDirect joins at once: an open network, or one with a
	// saved profile.
	WifiJoinDirect WifiJoin = iota
	// WifiJoinPassword asks for the network's password first.
	WifiJoinPassword
	// WifiJoinSignIn signs in with an enterprise login, which only the
	// network menu asks for.
	WifiJoinSignIn
)

// WifiNetwork is a Wi-Fi network as its row shows it, in the network
// menu's words.
type WifiNetwork struct {
	SSID string
	// Security names how it is secured; Icon shows its signal.
	Security, Icon string
	Strength       uint8
	// InRange is a network visible now; a saved one out of range is not.
	InRange   bool
	Saved     bool
	Connected bool
	Join      WifiJoin
}

// WifiNetworks is the Wi-Fi device as the launcher drives it. A network
// no longer there for what was asked is ErrWifiGone; a join the network
// refused for its password is ErrWifiRefused.
type WifiNetworks interface {
	// Networks are the networks in range, strongest first, then the
	// saved ones out of range.
	Networks(ctx context.Context) ([]WifiNetwork, error)
	// Connect joins the network named ssid in range and waits until it
	// is up or failed; password is "" for one that needs none.
	Connect(ctx context.Context, ssid, password string) error
	// Disconnect leaves the network named ssid while it is connected.
	Disconnect(ctx context.Context, ssid string) error
	// Forget deletes the saved profiles of the network named ssid.
	Forget(ctx context.Context, ssid string) error
}

// The failures of a Wi-Fi network's actions the launcher words itself.
var (
	ErrWifiGone    = errors.New("the Wi-Fi network is no longer there")
	ErrWifiRefused = errors.New("the Wi-Fi network refused the password")
)

// wifiKeywords find every Wi-Fi row.
const wifiKeywords = "wifi wi-fi wireless wlan network join "

// Wifi offers the Wi-Fi networks from two typed letters: Enter joins,
// asking a new network's password in the panel; Disconnect and Forget.
// It reads the device once as the panel opens.
type Wifi struct{ wifi WifiNetworks }

// NewWifi offers wifi's networks.
func NewWifi(wifi WifiNetworks) *Wifi { return &Wifi{wifi: wifi} }

// Spec implements Provider.
func (*Wifi) Spec() Spec { return Spec{Section: SectionNetwork, MinQuery: 2} }

// Load implements Loader: no rows while the device cannot be read.
func (w *Wifi) Load(ctx context.Context, publish func([]Entry)) {
	nets, err := w.wifi.Networks(ctx)
	if err != nil {
		logRead(ctx, "the Wi-Fi networks", err)
		return
	}
	entries := make([]Entry, len(nets))
	for i, n := range nets {
		key := "wifi:" + n.SSID
		e := Entry{ID: key, Learn: key, Title: n.SSID, Keywords: wifiKeywords, Icon: launcher.IconName(n.Icon), Data: n}
		switch {
		case n.InRange:
			e.Subtitle = shelllocale.T("launcher-wifi-subtitle", i18n.Str("security", n.Security), i18n.Int("strength", int64(n.Strength)))
		default:
			e.Subtitle = shelllocale.T("launcher-wifi-out-of-range")
		}
		switch {
		case n.Connected:
			e.Hint = shelllocale.T("launcher-wifi-connected")
		case n.Saved:
			e.Hint = shelllocale.T("launcher-wifi-saved")
		}
		entries[i] = e
	}
	publish(entries)
}

// Actions implements Provider: Disconnect a connected network, join any
// other, and Forget a saved one.
func (w *Wifi) Actions(e Entry) []Action {
	n, ok := e.Data.(WifiNetwork)
	if !ok {
		return nil
	}
	var out []Action
	if n.Connected {
		out = append(out, Action{Title: shelllocale.T("launcher-action-disconnect"), Icon: symbolic.WifiOff, Run: func(ctx context.Context) Outcome {
			return w.done(n, "launcher-wifi-not-connected", w.wifi.Disconnect(ctx, n.SSID), Close{})
		}})
	} else {
		out = append(out, Action{Title: shelllocale.T("launcher-action-connect"), Icon: symbolic.Wifi, Run: func(ctx context.Context) Outcome {
			return w.join(ctx, n)
		}})
	}
	if n.Saved {
		out = append(out, confirmed(Action{Title: shelllocale.T("launcher-action-forget"), Icon: symbolic.Delete, Run: func(ctx context.Context) Outcome {
			return w.done(n, "launcher-wifi-not-saved", w.wifi.Forget(ctx, n.SSID), Close{})
		}}))
	}
	return out
}

// join joins n the way it is joined: its password asked first for a
// new secured network, its sign-in left to the network menu.
func (w *Wifi) join(ctx context.Context, n WifiNetwork) Outcome {
	switch n.Join {
	case WifiJoinSignIn:
		return Stay{Message: shelllocale.T("launcher-wifi-sign-in", i18n.Str("name", n.SSID))}
	case WifiJoinPassword:
		return Push{Level: w.passwordLevel(n, "")}
	}
	return w.connect(ctx, n, "", func(l *Level) Outcome { return Push{Level: l} })
}

// connect joins n with password; a refused password asks for it again
// through ask.
func (w *Wifi) connect(ctx context.Context, n WifiNetwork, password string, ask func(*Level) Outcome) Outcome {
	err := w.wifi.Connect(ctx, n.SSID, password)
	if errors.Is(err, ErrWifiRefused) {
		return ask(w.passwordLevel(n, shelllocale.T("launcher-wifi-refused")))
	}
	return w.done(n, "launcher-wifi-gone", err, Close{})
}

// passwordLevel asks for n's password, masked, saying why when it asks
// again; Enter joins with it. What is typed goes to NetworkManager and
// nowhere else.
func (w *Wifi) passwordLevel(n WifiNetwork, why string) *Level {
	l := &Level{
		Title: n.SSID, Placeholder: shelllocale.T("launcher-wifi-password"), Mask: true, SubmitTitle: shelllocale.T("launcher-action-connect"),
	}
	if why != "" {
		l.Message = pango.Escape(why)
	}
	l.Submit = func(ctx context.Context, password string) Outcome {
		if password == "" {
			return Stay{Message: shelllocale.T("launcher-wifi-password-empty")}
		}
		return w.connect(ctx, n, password, func(again *Level) Outcome { return Replace{Level: again} })
	}
	return l
}

// done is ok after err was nil, the network gone said in goneKey's
// words, and any other failure said as one.
func (w *Wifi) done(n WifiNetwork, goneKey string, err error, ok Outcome) Outcome {
	switch {
	case err == nil:
		return ok
	case errors.Is(err, ErrWifiGone):
		return Failed{Summary: shelllocale.T(goneKey, i18n.Str("name", n.SSID)), Err: err}
	}
	return failed(n.SSID, err)
}

// VPNProfile is a VPN profile as its row shows it, in the network
// menu's words.
type VPNProfile struct {
	UUID, Name string
	// Caption says its state, or why it last failed; Icon shows it.
	Caption, Icon string
	// Up is connected or connecting: choosing it disconnects.
	Up bool
}

// VPNs is NetworkManager's VPN profiles. A profile no longer there is
// ErrVPNGone.
type VPNs interface {
	Profiles() []VPNProfile
	Connect(ctx context.Context, uuid string) error
	Disconnect(ctx context.Context, uuid string) error
}

// ErrVPNGone is a VPN profile deleted since it was listed.
var ErrVPNGone = errors.New("the VPN profile is no longer there")

// VPN offers each VPN profile from two typed letters, connected or
// disconnected by name.
type VPN struct{ vpns VPNs }

// NewVPN offers vpns' profiles.
func NewVPN(vpns VPNs) *VPN { return &VPN{vpns: vpns} }

// Spec implements Provider.
func (*VPN) Spec() Spec { return Spec{Section: SectionNetwork, MinQuery: 2} }

// Load implements Loader.
func (v *VPN) Load(_ context.Context, publish func([]Entry)) {
	profiles := v.vpns.Profiles()
	entries := make([]Entry, len(profiles))
	for i, p := range profiles {
		key := "vpn:" + p.UUID
		entries[i] = Entry{
			ID: key, Learn: key, Title: p.Name, Subtitle: p.Caption, Keywords: "vpn tunnel network wireguard " + strings.ToLower(p.Name),
			Icon: launcher.IconName(p.Icon), Data: p,
		}
	}
	publish(entries)
}

// Actions implements Provider: Disconnect a profile that is up, Connect
// any other.
func (v *VPN) Actions(e Entry) []Action {
	p, ok := e.Data.(VPNProfile)
	if !ok {
		return nil
	}
	title, icon, do := shelllocale.T("launcher-action-connect"), symbolic.Lock, v.vpns.Connect
	if p.Up {
		title, icon, do = shelllocale.T("launcher-action-disconnect"), symbolic.Unplug, v.vpns.Disconnect
	}
	return []Action{{Title: title, Icon: icon, Run: func(ctx context.Context) Outcome {
		err := do(ctx, p.UUID)
		switch {
		case err == nil:
			return Close{}
		case errors.Is(err, ErrVPNGone):
			return Failed{Summary: shelllocale.T("launcher-vpn-gone", i18n.Str("name", p.Name)), Err: err}
		}
		return failed(p.Name, err)
	}}}
}

// LocalAddresses are the addresses this machine has on its networks.
type LocalAddresses interface {
	// Local are the connected links' addresses, none while offline.
	Local(ctx context.Context) ([]string, error)
}

// PublicAddresses looks up the address the internet sees this machine
// at, one request each time.
type PublicAddresses interface {
	Public(ctx context.Context) (string, error)
}

// IPAddress offers Copy IP Address from two typed letters: Enter copies
// the local address, and the public one is looked up only when its
// action is chosen.
type IPAddress struct {
	local  LocalAddresses
	public PublicAddresses
}

// NewIPAddress offers local's addresses and public's, nil for none.
func NewIPAddress(local LocalAddresses, public PublicAddresses) *IPAddress {
	return &IPAddress{local: local, public: public}
}

// Spec implements Provider.
func (*IPAddress) Spec() Spec { return Spec{Section: SectionNetwork, MinQuery: 2} }

// ipAddressRow is the Copy IP Address row.
type ipAddressRow struct{}

// errOffline is a machine with no address left on any network.
var errOffline = errors.New("no connected network has an address")

// Load implements Loader: the row with the local addresses, none while
// offline.
func (a *IPAddress) Load(ctx context.Context, publish func([]Entry)) {
	addrs, err := a.local.Local(ctx)
	if err != nil {
		logRead(ctx, "the local addresses", err)
		return
	}
	if len(addrs) == 0 {
		return
	}
	publish([]Entry{{
		ID: "ip-address", Learn: "ip-address", Title: shelllocale.T("launcher-ip-address"), Subtitle: strings.Join(addrs, ", "),
		Keywords: "ip address ipv4 local public network lan wan", Icon: launcher.IconName(symbolic.EthernetPort), Data: ipAddressRow{},
	}})
}

// Actions implements Provider: copy the local address as it is now, or
// look up the public one and copy it.
func (a *IPAddress) Actions(e Entry) []Action {
	if _, ok := e.Data.(ipAddressRow); !ok {
		return nil
	}
	out := []Action{{Title: shelllocale.T("launcher-action-copy-local-address"), Icon: symbolic.Copy, Run: func(ctx context.Context) Outcome {
		addrs, err := a.local.Local(ctx)
		switch {
		case err != nil:
			return failed(e.Title, err)
		case len(addrs) == 0:
			return Failed{Summary: shelllocale.T("launcher-ip-address-offline"), Err: errOffline}
		}
		return Copy{Text: addrs[0]}
	}}}
	if a.public != nil {
		out = append(out, Action{Title: shelllocale.T("launcher-action-copy-public-address"), Icon: symbolic.Globe, Run: func(ctx context.Context) Outcome {
			addr, err := a.public.Public(ctx)
			if err != nil {
				return Failed{Summary: shelllocale.T("launcher-ip-address-public-failed"), Err: err}
			}
			return Copy{Text: addr}
		}})
	}
	return out
}
