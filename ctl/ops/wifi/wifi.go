// Package wifi is the operations on wireless networks: the radio, the
// networks around the computer and the saved ones.
package wifi

import (
	"context"
	"fmt"
	"iter"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/ctl/ops/internal/switched"
	"github.com/stubbedev/lys/desktop/service/network"
)

// Noun is `lysctl wifi`.
func Noun(c *dial.Connections) op.Noun { return noun(onNetworkManager(c)) }

func noun(on op.Service[radio]) op.Noun {
	return op.Noun{
		Name:    "wifi",
		Area:    op.System,
		Summary: "The wireless networks around the computer and the saved ones",
		Declare: func() []op.Operation {
			return []op.Operation{
				status(on), power(on),
				list(on), scan(on), connect(on), disconnect(on), forget(on),
				watch(on),
			}
		},
	}
}

// Network is a wireless network in range, or one that is saved. What
// follows Saved is of one in range.
type Network struct {
	Name      string `json:"name"`
	Connected bool   `json:"connected"`
	Saved     bool   `json:"saved"`
	InRange   bool   `json:"in_range"`
	// Security is open, wep, wpa, wpa2, wpa3 or enterprise.
	Security string `json:"security,omitempty"`
	// Signal is in percent.
	Signal       int `json:"signal,omitzero"`
	FrequencyMHz int `json:"frequency_mhz,omitzero"`
}

func (n Network) isConnected() bool { return n.Connected }

func (n Network) state() op.Value {
	switch {
	case n.Connected:
		return op.Text("connected").In(op.Good)
	case n.Saved:
		return op.Text("saved")
	default:
		return op.Text("new").In(op.Muted)
	}
}

func (n Network) signal() op.Value {
	if !n.InRange {
		return op.Value{Number: true}
	}
	return op.Percent(n.Signal)
}

func (n Network) answer() op.Document { return op.Answer(op.Text(n.Name), n.state(), n.signal()) }

var networkFields = op.Fields[Network]{
	{Label: "Network", Value: func(n Network) op.Value { return op.Text(n.Name) }},
	{Label: "State", Value: Network.state},
	{Label: "Signal", Value: Network.signal},
	{Label: "Security", Value: func(n Network) op.Value { return op.Text(n.Security) }},
}

// Status is the radio and the network it is on.
type Status struct {
	Enabled bool `json:"enabled"`
	// Network is nil while the radio is on none.
	Network *Network `json:"network,omitempty"`
}

func (s Status) network() Network {
	if s.Network == nil {
		return Network{}
	}
	return *s.Network
}

var statusFields = op.Fields[Status]{
	{Label: "Wi-Fi", Value: func(s Status) op.Value { return switched.Value(s.Enabled) }},
	{Label: "Network", Value: func(s Status) op.Value { return op.Text(s.network().Name) }},
	{Label: "Signal", Value: func(s Status) op.Value { return s.network().signal() }},
	{Label: "Security", Value: func(s Status) op.Value { return op.Text(s.network().Security) }},
}

func (s Status) line() op.Document {
	return op.Answer(switched.Value(s.Enabled), op.Text(s.network().Name), s.network().signal())
}

func status(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, op.None, Status]{
		Verb: "status", Effect: op.Read, Public: true,
		Summary: "Show whether Wi-Fi is on and the network it is on",
		Run: func(ctx context.Context, r radio, _ op.None) (Status, error) {
			state, err := r.State(ctx)
			return state.status(), err
		},
		View: statusFields.Record,
	})
}

func watch(on op.Service[radio]) op.Operation {
	return op.Watch(on, op.WatchSpec[radio, op.None, Status]{
		Verb:    "watch",
		Summary: "Print the status now and when Wi-Fi changes network",
		Help:    "A signal that only gets stronger or weaker prints nothing.",
		Run: func(ctx context.Context, r radio, _ op.None) iter.Seq2[Status, error] {
			return distinct.Of(r.Follow(ctx), State.status)
		},
		View: Status.line,
	})
}

// Power is whether the radio is on.
type Power struct {
	Enabled bool `json:"enabled"`
}

func power(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, *op.Switch, Power]{
		Verb: "power", Effect: op.Write, Public: true,
		Summary: "Print whether Wi-Fi is on, or turn it on or off",
		Help:    "Without STATE the power is printed.",
		Params: func(to **op.Switch) []op.Param {
			return []op.Param{switched.Param(to, "Turn it on or off, or switch between the two")}
		},
		Run: func(ctx context.Context, r radio, to *op.Switch) (Power, error) {
			enabled, err := switched.Change(ctx, to, func(ctx context.Context) (bool, error) {
				state, err := r.State(ctx)
				return state.Enabled, err
			}, r.SetEnabled)
			return Power{Enabled: enabled}, err
		},
		View: func(p Power) op.Document { return op.Answer(switched.Value(p.Enabled)) },
	})
}

func list(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, op.None, []Network]{
		Verb: "list", Effect: op.Read, Public: true,
		Summary: "List the networks in range and the saved ones",
		Help:    "The networks in range are those heard of late; scan listens anew.",
		Run:     func(ctx context.Context, r radio, _ op.None) ([]Network, error) { return networks(ctx, r) },
		View:    networkFields.Table("There are no networks.", Network.isConnected),
	})
}

func networks(ctx context.Context, r radio) ([]Network, error) {
	state, err := r.State(ctx)
	return state.Networks, err
}

func scan(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, op.None, []Network]{
		Verb: "scan", Effect: op.Write, Public: true,
		Summary: "Listen for networks and list those in range",
		Run: func(ctx context.Context, r radio, _ op.None) ([]Network, error) {
			if err := r.Scan(ctx); err != nil {
				return nil, err
			}
			heard, err := networks(ctx, r)
			return slices.DeleteFunc(heard, func(n Network) bool { return !n.InRange }), err
		},
		View: networkFields.Table("No network is in range.", Network.isConnected),
	})
}

// networkParam names a network, completed from those that fit.
func networkParam(on op.Service[radio], into *string, help string, fits func(Network) bool) op.Param {
	return op.Arg("network", into, help).
		Completing(named.Completing(on, func(ctx context.Context, r radio) ([]Network, error) {
			all, err := networks(ctx, r)
			return slices.DeleteFunc(all, func(n Network) bool { return !fits(n) }), err
		}, func(n Network) op.Candidate { return op.Candidate{Value: n.Name, Help: n.Security} }))
}

func known(all []Network, name string) (Network, bool) {
	i := slices.IndexFunc(all, func(n Network) bool { return n.Name == name })
	if i < 0 {
		return Network{}, false
	}
	return all[i], true
}

// Security is how a network that hides its name is secured.
type Security string

// securities are the ones a passphrase alone, or none, gets into.
func securities() []network.SecurityType {
	return []network.SecurityType{network.SecurityNone, network.SecurityWEP, network.SecurityWPA, network.SecurityWPA2, network.SecurityWPA3}
}

func wordFor(s network.SecurityType) string { return strings.ToLower(s.String()) }

// Values lists the securities.
func (Security) Values() []string {
	all := securities()
	words := make([]string, len(all))
	for i, s := range all {
		words[i] = wordFor(s)
	}
	return words
}

// kind is the security meant: without a word, what the passphrase says.
func (s Security) kind(passphrase op.Secret) network.SecurityType {
	for _, kind := range securities() {
		if wordFor(kind) == string(s) {
			return kind
		}
	}
	if passphrase == "" {
		return network.SecurityNone
	}
	return network.SecurityWPA2
}

type connectParams struct {
	Network    string
	Passphrase op.Secret
	Hidden     bool
	Security   Security
}

func connect(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, connectParams, Network]{
		Verb: "connect", Effect: op.Write,
		Summary: "Connect to a network",
		Help: "A saved network needs no passphrase; one that is given replaces the saved one. " +
			"A network that signs in with an account is joined first from the network menu, and by name after that.",
		Examples: []op.Example{
			{Args: "Home --passphrase -", Does: "join a network, asking for its passphrase"},
			{Args: "Attic --hidden --passphrase - < key", Does: "join a network that hides its name with the passphrase in a file"},
		},
		WaitsForUser: true,
		Params: func(p *connectParams) []op.Param {
			return []op.Param{
				networkParam(on, &p.Network, "The name of the network", func(n Network) bool { return n.InRange && !n.Connected }),
				op.Flag("passphrase", &p.Passphrase, "The passphrase of the network").Short('p'),
				op.Flag("hidden", &p.Hidden, "Look for a network that hides its name"),
				op.Flag("security", &p.Security, "How a hidden network is secured, wpa2 when it has a passphrase"),
			}
		},
		Run:  join,
		View: Network.answer,
	})
}

func join(ctx context.Context, r radio, p connectParams) (Network, error) {
	if p.Security != "" && !p.Hidden {
		return Network{}, op.Errorf(op.Misused, "only a hidden network does not tell how it is secured; say that it is hidden, or leave the security out")
	}
	if p.Hidden {
		kind := p.Security.kind(p.Passphrase)
		if err := r.JoinHidden(ctx, p.Network, kind, string(p.Passphrase)); err != nil {
			return Network{}, err
		}
		return Network{Name: p.Network, Connected: true, Saved: true, Security: wordFor(kind)}, nil
	}
	to, err := look(ctx, r, p.Network)
	switch {
	case err != nil:
		return Network{}, err
	case to.Connected && p.Passphrase == "":
		return to, nil
	}
	if err := r.Join(ctx, p.Network, string(p.Passphrase)); err != nil {
		return Network{}, err
	}
	to.Connected, to.Saved = true, true
	return to, nil
}

// look finds the network called name, listening for it when it was not
// heard of late.
func look(ctx context.Context, r radio, name string) (Network, error) {
	all, err := networks(ctx, r)
	if err != nil {
		return Network{}, err
	}
	if found, ok := known(all, name); ok && found.InRange {
		return found, nil
	}
	if err := r.Scan(ctx); err != nil {
		return Network{}, err
	}
	if all, err = networks(ctx, r); err != nil {
		return Network{}, err
	}
	found, ok := known(all, name)
	if !ok {
		return Network{}, fmt.Errorf("%w: %q", network.ErrNotInRange, name)
	}
	return found, nil
}

func disconnect(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, op.None, Status]{
		Verb: "disconnect", Effect: op.Write, Public: true,
		Summary: "Leave the network, which stays saved",
		Run: func(ctx context.Context, r radio, _ op.None) (Status, error) {
			state, err := r.State(ctx)
			if err != nil {
				return Status{}, err
			}
			return Status{Enabled: state.Enabled}, r.Disconnect(ctx)
		},
		View: func(Status) op.Document { return op.Answer(op.Text("disconnected").In(op.Muted)) },
	})
}

func forget(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, string, Network]{
		Verb: "forget", Effect: op.Destructive, Public: true,
		Summary: "Delete a saved network and its passphrase",
		Params: func(name *string) []op.Param {
			return []op.Param{networkParam(on, name, "The name of a saved network", func(n Network) bool { return n.Saved })}
		},
		Confirm: func(name string) string { return fmt.Sprintf("Forget the network %s and its passphrase?", name) },
		Run: func(ctx context.Context, r radio, name string) (Network, error) {
			all, err := networks(ctx, r)
			if err != nil {
				return Network{}, err
			}
			of, ok := known(all, name)
			if !ok || !of.Saved {
				return Network{}, fmt.Errorf("no saved network is called %q", name)
			}
			of.Connected, of.Saved = false, false
			return of, r.Forget(ctx, name)
		},
		View: func(n Network) op.Document { return op.Answer(op.Text("forgot " + n.Name)) },
	})
}
