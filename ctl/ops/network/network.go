// Package network is the operations on how the computer is connected: its
// links and the connections NetworkManager keeps. The networks a wireless
// link may join are the wifi noun's.
package network

import (
	"cmp"
	"context"
	"fmt"
	"iter"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/ctl/ops/internal/switched"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/rfkill"
)

// Noun is `lysctl network`.
func Noun(c *dial.Connections) op.Noun {
	return noun(onNetworkManager(c, rfkill.New(rfkill.DevicePath)))
}

func noun(on op.Service[manager]) op.Noun {
	return op.Noun{
		Name:    "network",
		Area:    op.System,
		Summary: "How the computer is connected, and the saved connections",
		Declare: func() []op.Operation {
			return []op.Operation{
				status(on), airplane(on),
				list(on), show(on), connect(on), disconnect(on), autoconnect(on), proxy(on), forget(on),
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
		return stateValue(l.State)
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

func stateValue(state string) op.Value {
	value := op.Text(state)
	switch state {
	case network.StatusConnected.String():
		return value.In(op.Good)
	case network.StatusDisconnected.String():
		return value.In(op.Muted)
	default:
		return value.In(op.Warn)
	}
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
		return op.Text("yes").In(op.Good)
	case network.ConnectivityPortal.String():
		return op.Text("after a sign-in").In(op.Warn)
	case network.ConnectivityUnknown.String():
		return op.Text(s.Connectivity).In(op.Muted)
	default:
		return op.Text("no").In(op.Bad)
	}
}

func (s Status) wifi() op.Value {
	if s.Wifi != nil && !s.WifiEnabled {
		return switched.Value(false)
	}
	return s.Wifi.value()
}

var statusFields = op.Fields[Status]{
	{Label: "Internet", Value: Status.internet},
	{Label: "Over", Value: func(s Status) op.Value { return op.Text(s.Primary) }},
	{Label: "Wired", Value: func(s Status) op.Value { return s.Wired.value() }},
	{Label: "Wi-Fi", Value: Status.wifi},
	{Label: "Address", Value: func(s Status) op.Value { return op.Text(s.link().Address) }},
	{Label: "Gateway", Value: func(s Status) op.Value { return op.Text(s.link().Gateway) }},
	{Label: "DNS", Value: func(s Status) op.Value { return op.Text(strings.Join(s.link().DNS, ", ")) }},
}

func (s Status) line() op.Document {
	state := network.StatusDisconnected.String()
	if s.Primary != network.ConnectionNone.String() {
		state = network.StatusConnected.String()
	}
	return op.Answer(stateValue(state), op.Text(s.Primary), op.Text(s.link().Network), op.Text(s.link().Address), op.Text(s.Connectivity))
}

func status(on op.Service[manager]) op.Operation {
	return op.New(on, op.Spec[manager, op.None, Status]{
		Verb: "status", Effect: op.Read,
		Summary: "Show what the computer is connected to",
		Run:     func(ctx context.Context, m manager, _ op.None) (Status, error) { return m.Status(ctx) },
		View:    statusFields.Record,
	})
}

func watch(on op.Service[manager]) op.Operation {
	return op.Watch(on, op.WatchSpec[manager, op.None, Status]{
		Verb:    "watch",
		Summary: "Print the status now and whenever it changes",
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
		Verb: "airplane", Effect: op.Write,
		Summary: "Print whether airplane mode is on, or turn it on or off",
		Help:    "Airplane mode turns off every radio, Wi-Fi and Bluetooth among them. Without STATE it is printed.",
		Params: func(to **op.Switch) []op.Param {
			return []op.Param{switched.Param(to, "Turn it on or off, or switch between the two")}
		},
		Run: func(ctx context.Context, m manager, to *op.Switch) (Airplane, error) {
			on, err := switched.Change(ctx, to, m.Airplane, m.SetAirplane)
			return Airplane{Airplane: on}, err
		},
		View: func(a Airplane) op.Document { return op.Answer(switched.Value(a.Airplane)) },
	})
}

// Connection is a connection that is saved.
type Connection struct {
	Name string `json:"name"`
	UUID string `json:"uuid"`
	// Kind is what it goes over, as in wifi, wired, vpn or wireguard.
	Kind string `json:"kind"`
	// Network is the name of the network of a wireless one.
	Network     string `json:"network,omitempty"`
	State       string `json:"state"`
	Autoconnect bool   `json:"autoconnect"`
}

func (c Connection) isConnected() bool { return c.State == network.ActiveActivated.String() }

func (c Connection) isActive() bool { return c.State != network.ActiveDeactivated.String() }

func (c Connection) called(name string) bool { return c.Name == name || c.UUID == name }

func (c Connection) candidate() op.Candidate { return op.Candidate{Value: c.Name, Help: c.Kind} }

func (c Connection) answer() op.Document { return op.Answer(op.Text(c.Name), stateValue(c.State)) }

var connectionFields = op.Fields[Connection]{
	{Label: "Name", Value: func(c Connection) op.Value { return op.Text(c.Name) }},
	{Label: "State", Value: func(c Connection) op.Value { return stateValue(c.State) }},
	{Label: "Kind", Value: func(c Connection) op.Value { return op.Text(c.Kind) }},
	{Label: "Automatic", Value: func(c Connection) op.Value { return op.YesNo(c.Autoconnect) }},
	{Label: "UUID", Value: func(c Connection) op.Value { return op.Text(c.UUID).In(op.Muted) }},
}

func list(on op.Service[manager]) op.Operation {
	return op.New(on, op.Spec[manager, op.None, []Connection]{
		Verb: "list", Effect: op.Read,
		Summary: "List the saved connections and mark those that are up",
		Run:     func(ctx context.Context, m manager, _ op.None) ([]Connection, error) { return connections(ctx, m) },
		View:    connectionFields.Table("No connection is saved.", Connection.isConnected),
	})
}

func connections(ctx context.Context, m manager) ([]Connection, error) {
	saved, err := m.Connections(ctx)
	slices.SortFunc(saved, func(a, b Connection) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.UUID, b.UUID))
	})
	return saved, err
}

// connectionParam names a connection, completed from those that fit.
func connectionParam(on op.Service[manager], into *string, fits func(Connection) bool) op.Param {
	return op.Arg("connection", into, "The name or the UUID of a connection, as list shows them").
		Completing(named.Completing(on, func(ctx context.Context, m manager) ([]Connection, error) {
			saved, err := connections(ctx, m)
			return slices.DeleteFunc(saved, func(c Connection) bool { return !fits(c) }), err
		}, Connection.candidate))
}

func anyConnection(Connection) bool { return true }

func find(ctx context.Context, m manager, name string) (Connection, error) {
	saved, err := connections(ctx, m)
	if err != nil {
		return Connection{}, err
	}
	return named.One(named.Kind{Word: "connection", Key: "UUID"}, saved, name, Connection.called)
}

// onConnection declares an operation on one connection: what is done to it
// and the connection as it is then.
func onConnection(on op.Service[manager], spec op.Spec[manager, string, Connection], fits func(Connection) bool, do func(context.Context, manager, *Connection) error) op.Operation {
	spec.Params = func(name *string) []op.Param { return []op.Param{connectionParam(on, name, fits)} }
	spec.Run = func(ctx context.Context, m manager, name string) (Connection, error) {
		connection, err := find(ctx, m, name)
		if err != nil {
			return Connection{}, err
		}
		return connection, do(ctx, m, &connection)
	}
	return op.New(on, spec)
}

func show(on op.Service[manager]) op.Operation {
	return onConnection(on, op.Spec[manager, string, Connection]{
		Verb: "show", Effect: op.Read,
		Summary: "Show a saved connection",
		View:    connectionFields.Record,
	}, anyConnection, func(context.Context, manager, *Connection) error { return nil })
}

func connect(on op.Service[manager]) op.Operation {
	return onConnection(on, op.Spec[manager, string, Connection]{
		Verb: "connect", Effect: op.Write,
		Summary:      "Bring a saved connection up",
		Help:         "The desktop asks for a password that is not saved. A new Wi-Fi network is joined with lysctl wifi connect.",
		WaitsForUser: true,
		View:         Connection.answer,
	}, func(c Connection) bool { return !c.isConnected() }, func(ctx context.Context, m manager, c *Connection) error {
		if c.isConnected() {
			return nil
		}
		c.State = network.ActiveActivated.String()
		return m.Connect(ctx, c.UUID)
	})
}

func disconnect(on op.Service[manager]) op.Operation {
	return onConnection(on, op.Spec[manager, string, Connection]{
		Verb: "disconnect", Effect: op.Write,
		Summary: "Take a connection down, which stays saved",
		View:    Connection.answer,
	}, Connection.isActive, func(ctx context.Context, m manager, c *Connection) error {
		c.State = network.ActiveDeactivated.String()
		return m.Disconnect(ctx, c.UUID)
	})
}

func forget(on op.Service[manager]) op.Operation {
	return onConnection(on, op.Spec[manager, string, Connection]{
		Verb: "forget", Effect: op.Destructive,
		Summary: "Delete a saved connection and its password",
		Confirm: func(name string) string { return fmt.Sprintf("Forget the connection %s and its password?", name) },
		View:    func(c Connection) op.Document { return op.Answer(op.Text("forgot " + c.Name)) },
	}, anyConnection, func(ctx context.Context, m manager, c *Connection) error { return m.Forget(ctx, c.UUID) })
}

// Autoconnect is whether a connection comes up by itself.
type Autoconnect struct {
	Autoconnect bool `json:"autoconnect"`
}

type autoconnectParams struct {
	Connection string
	To         *op.Switch
}

func autoconnect(on op.Service[manager]) op.Operation {
	return op.New(on, op.Spec[manager, autoconnectParams, Autoconnect]{
		Verb: "autoconnect", Effect: op.Write,
		Summary: "Print or set whether a connection comes up by itself",
		Help:    "Without STATE it is printed.",
		Params: func(p *autoconnectParams) []op.Param {
			return []op.Param{
				connectionParam(on, &p.Connection, anyConnection),
				switched.Param(&p.To, "Let it come up by itself or not, or switch between the two"),
			}
		},
		Run: func(ctx context.Context, m manager, p autoconnectParams) (Autoconnect, error) {
			connection, err := find(ctx, m, p.Connection)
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

func proxy(on op.Service[manager]) op.Operation {
	return op.New(on, op.Spec[manager, proxyParams, Proxy]{
		Verb: "proxy", Effect: op.Write,
		Summary: "Print or set how a connection finds its proxy",
		Help:    "PROXY is " + noProxy + ", " + autoProxy + ", which asks the network, or the address of a PAC file. Without it the proxy is printed. A change applies the next time the connection comes up.",
		Params: func(p *proxyParams) []op.Param {
			return []op.Param{
				connectionParam(on, &p.Connection, anyConnection),
				op.OptionalArg("proxy", &p.To, "What to use from now on").
					Completing(func(context.Context) ([]op.Candidate, error) {
						return []op.Candidate{
							{Value: noProxy, Help: "Connect directly"},
							{Value: autoProxy, Help: "Ask the network"},
						}, nil
					}),
			}
		},
		Run: func(ctx context.Context, m manager, p proxyParams) (Proxy, error) {
			connection, err := find(ctx, m, p.Connection)
			if err != nil {
				return Proxy{}, err
			}
			if p.To == "" {
				used, err := m.Proxy(ctx, connection.UUID)
				return Proxy{Proxy: proxyText(used)}, err
			}
			to, err := parseProxy(p.To)
			if err != nil {
				return Proxy{}, op.Errorf(op.Misused, "%w", err)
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
