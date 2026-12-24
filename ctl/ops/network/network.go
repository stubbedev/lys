// Package network is the operations on how the computer is connected: its
// links and the connections NetworkManager keeps. The networks a wireless
// link may join are the wifi noun's.
package network

import (
	"cmp"
	"context"
	"iter"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/ctl/ops/internal/nm"
	"github.com/stubbedev/lys/ctl/ops/internal/switched"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/rfkill"
)

// Noun is `lysctl network`.
func Noun(c *dial.Connections) op.Noun {
	return noun(onNetworkManager(c, rfkill.New(rfkill.DevicePath)))
}

type connections = nm.Operations[manager]

func noun(on op.Service[manager]) op.Noun {
	return op.Noun{
		Name:    "network",
		Area:    op.System,
		Summary: locale.Key("network-summary"),
		Declare: func() []op.Operation {
			saved := connections{On: on, Arg: "connection", Words: nm.Words{
				Param: "network-param-connection", List: "network-list", Empty: "network-list-empty", Show: "network-show",
				Connect: "network-connect", ConnectHelp: "network-connect-help", Disconnect: "network-disconnect",
				Kind: named.Kind{NoneCalled: "network-error-no-connection", SeveralCalled: "network-error-several-connections"},
			}}
			return []op.Operation{
				status(on), airplane(on),
				saved.List(), saved.Show(), saved.Connect(), saved.Disconnect(),
				autoconnect(saved), proxy(saved), forget(saved),
				watch(on),
			}
		},
	}
}

// Link is a network device and what it is connected to. What follows its
// state is of a connected one.
type Link struct {
	State string `json:"state"`
	// Network is the name of a wireless one.
	Network string `json:"network,omitempty"`
	// Signal is in percent.
	Signal          int      `json:"signal,omitzero"`
	FrequencyMHz    int      `json:"frequency_mhz,omitzero"`
	SpeedMbps       int      `json:"speed_mbps,omitzero"`
	Address         string   `json:"address,omitempty"`
	IPv6            string   `json:"ipv6,omitempty"`
	Gateway         string   `json:"gateway,omitempty"`
	DNS             []string `json:"dns,omitempty"`
	HardwareAddress string   `json:"hardware_address,omitempty"`
}

func (l *Link) isConnected() bool { return l != nil && l.State == network.StatusConnected.String() }

func (l *Link) value() op.Value {
	if l == nil {
		return op.Value{}
	}
	if !l.isConnected() {
		return nm.StateValue(l.State)
	}
	parts := []string{l.State}
	if l.Network != "" {
		parts = append(parts, l.Network, strconv.Itoa(l.Signal)+"%")
	}
	if l.SpeedMbps != 0 {
		parts = append(parts, strconv.Itoa(l.SpeedMbps)+" Mbit/s")
	}
	return op.Text(strings.Join(parts, ", ")).In(op.Good)
}

// Status is how the computer is connected.
type Status struct {
	// Connectivity is how far the connection reaches: none, portal, which
	// waits for a sign-in, limited, site, full or unknown.
	Connectivity string `json:"connectivity"`
	// Primary is what the traffic goes over, as in wifi, wired or vpn.
	Primary string `json:"primary"`
	// Wired and Wifi are nil without such a device.
	Wired       *Link `json:"wired,omitempty"`
	Wifi        *Link `json:"wifi,omitempty"`
	WifiEnabled bool  `json:"wifi_enabled"`
}

// link is the connected link, the wired one first.
func (s Status) link() Link {
	for _, link := range []*Link{s.Wired, s.Wifi} {
		if link.isConnected() {
			return *link
		}
	}
	return Link{}
}

func (s Status) internet() op.Value {
	switch s.Connectivity {
	case network.ConnectivityFull.String():
		return op.Message(locale.Key("ctl-yes")).In(op.Good)
	case network.ConnectivityPortal.String():
		return op.Message(locale.Key("network-after-sign-in")).In(op.Warn)
	case network.ConnectivityUnknown.String():
		return op.Text(s.Connectivity).In(op.Muted)
	default:
		return op.Message(locale.Key("ctl-no")).In(op.Bad)
	}
}

func (s Status) wifi() op.Value {
	if s.Wifi != nil && !s.WifiEnabled {
		return switched.Value(false)
	}
	return s.Wifi.value()
}

var statusFields = op.Fields[Status]{
	{Label: "network-label-internet", Value: Status.internet},
	{Label: "network-label-over", Value: func(s Status) op.Value { return op.Text(s.Primary) }},
	{Label: "network-label-wired", Value: func(s Status) op.Value { return s.Wired.value() }},
	{Label: "network-label-wifi", Value: Status.wifi},
	{Label: "ctl-label-address", Value: func(s Status) op.Value { return op.Text(s.link().Address) }},
	{Label: "network-label-gateway", Value: func(s Status) op.Value { return op.Text(s.link().Gateway) }},
	{Label: "network-label-dns", Value: func(s Status) op.Value { return op.Text(strings.Join(s.link().DNS, ", ")) }},
}

func (s Status) line() op.Document {
	state := network.StatusDisconnected.String()
	if s.Primary != network.ConnectionNone.String() {
		state = network.StatusConnected.String()
	}
	return op.Answer(nm.StateValue(state), op.Text(s.Primary), op.Text(s.link().Network), op.Text(s.link().Address), op.Text(s.Connectivity))
}

func status(on op.Service[manager]) op.Operation {
	return op.New(on, op.Spec[manager, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: locale.Key("network-status"),
		Run:     func(ctx context.Context, m manager, _ op.None) (Status, error) { return m.Status(ctx) },
		View:    statusFields.Record,
	})
}

func watch(on op.Service[manager]) op.Operation {
	return op.Watch(on, op.WatchSpec[manager, op.None, Status]{
		Verb:    "watch",
		Summary: locale.Key("network-watch"),
		Run: func(ctx context.Context, m manager, _ op.None) iter.Seq2[Status, error] {
			return distinct.Of(m.Follow(ctx), func(s Status) Status { return s })
		},
		View: Status.line,
	})
}

// Airplane is whether every radio is off.
type Airplane struct {
	Airplane bool `json:"airplane"`
}

func airplane(on op.Service[manager]) op.Operation {
	return op.New(on, op.Spec[manager, *op.Switch, Airplane]{
		Verb: "airplane", Effect: op.Write, Public: true,
		Summary: locale.Key("network-airplane"),
		Help:    locale.Key("network-airplane-help"),
		Params: func(to **op.Switch) []op.Param {
			return []op.Param{switched.Param(to, locale.Key("network-airplane-state"))}
		},
		Run: func(ctx context.Context, m manager, to *op.Switch) (Airplane, error) {
			on, err := switched.Change(ctx, to, m.Airplane, m.SetAirplane)
			return Airplane{Airplane: on}, err
		},
		View: func(a Airplane) op.Document { return op.Answer(switched.Value(a.Airplane)) },
	})
}

func forget(saved connections) op.Operation {
	return saved.OnOne(op.Spec[manager, string, nm.Connection]{
		Verb: "forget", Effect: op.Destructive, Public: true,
		Summary: locale.Key("network-forget"),
		Confirm: func(name string) locale.Text { return locale.Say("network-forget-confirm", locale.Str("name", name)) },
		View: func(c nm.Connection) op.Document {
			return op.Answer(op.Message(locale.Say("network-forgot", locale.Str("name", c.Name))))
		},
	}, nm.Any, func(ctx context.Context, m manager, c *nm.Connection) error { return m.Forget(ctx, c.UUID) })
}

// Autoconnect is whether a connection comes up by itself.
type Autoconnect struct {
	Autoconnect bool `json:"autoconnect"`
}

type autoconnectParams struct {
	Connection string
	To         *op.Switch
}

func autoconnect(saved connections) op.Operation {
	return op.New(saved.On, op.Spec[manager, autoconnectParams, Autoconnect]{
		Verb: "autoconnect", Effect: op.Write, Public: true,
		Summary: locale.Key("network-autoconnect"),
		Help:    locale.Key("network-autoconnect-help"),
		Params: func(p *autoconnectParams) []op.Param {
			return []op.Param{
				saved.Param(&p.Connection, nm.Any),
				switched.Param(&p.To, locale.Key("network-autoconnect-state")),
			}
		},
		Run: func(ctx context.Context, m manager, p autoconnectParams) (Autoconnect, error) {
			connection, err := saved.Find(ctx, m, p.Connection)
			if err != nil {
				return Autoconnect{}, err
			}
			automatic, err := switched.Change(ctx, p.To,
				func(context.Context) (bool, error) { return connection.Autoconnect, nil },
				func(ctx context.Context, on bool) error { return m.SetAutoconnect(ctx, connection.UUID, on) })
			return Autoconnect{Autoconnect: automatic}, err
		},
		View: func(a Autoconnect) op.Document { return op.Answer(switched.Value(a.Autoconnect)) },
	})
}

// The proxies that are not the address of a script.
const (
	noProxy   = "none"
	autoProxy = "auto"
)

// Proxy is how a connection finds its proxy: none, auto or the address of
// a PAC file.
type Proxy struct {
	Proxy string `json:"proxy"`
}

type proxyParams struct {
	Connection string
	To         string
}

func proxy(saved connections) op.Operation {
	return op.New(saved.On, op.Spec[manager, proxyParams, Proxy]{
		Verb: "proxy", Effect: op.Write,
		Summary: locale.Key("network-proxy"),
		Help:    locale.Say("network-proxy-help", locale.Str("none", noProxy), locale.Str("auto", autoProxy)),
		Params: func(p *proxyParams) []op.Param {
			return []op.Param{
				saved.Param(&p.Connection, nm.Any),
				op.OptionalArg("proxy", &p.To, locale.Key("network-proxy-proxy")).
					Completing(func(context.Context) ([]op.Candidate, error) {
						return []op.Candidate{
							{Value: noProxy, Help: locale.Key("network-proxy-none")},
							{Value: autoProxy, Help: locale.Key("network-proxy-auto")},
						}, nil
					}),
			}
		},
		Run: func(ctx context.Context, m manager, p proxyParams) (Proxy, error) {
			connection, err := saved.Find(ctx, m, p.Connection)
			if err != nil {
				return Proxy{}, err
			}
			if p.To == "" {
				used, err := m.Proxy(ctx, connection.UUID)
				return Proxy{Proxy: proxyText(used)}, err
			}
			to, err := parseProxy(p.To)
			if err != nil {
				return Proxy{}, op.Kinded(op.Misused, err)
			}
			return Proxy{Proxy: proxyText(to)}, m.SetProxy(ctx, connection.UUID, to)
		},
		View: func(p Proxy) op.Document { return op.Answer(op.Text(p.Proxy)) },
	})
}

func parseProxy(text string) (network.Proxy, error) {
	switch text {
	case noProxy:
		return network.NoProxy(), nil
	case autoProxy:
		return network.AutoProxy("")
	default:
		return network.AutoProxy(text)
	}
}

func proxyText(p network.Proxy) string {
	if p.Method() == network.ProxyNone {
		return noProxy
	}
	return cmp.Or(p.PACURL(), autoProxy)
}
