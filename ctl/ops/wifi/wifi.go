// Package wifi is the operations on wireless networks: the radio, the
// networks around the computer and the saved ones.
package wifi

import (
	"context"
	"iter"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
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
		Summary: locale.Key("wifi-summary"),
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
		return op.Message(locale.Key("wifi-connected")).In(op.Good)
	case n.Saved:
		return op.Message(locale.Key("wifi-saved"))
	default:
		return op.Message(locale.Key("wifi-new")).In(op.Muted)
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
	{Label: "wifi-label-network", Value: func(n Network) op.Value { return op.Text(n.Name) }},
	{Label: "ctl-label-state", Value: Network.state},
	{Label: "wifi-label-signal", Value: Network.signal},
	{Label: "wifi-label-security", Value: func(n Network) op.Value { return op.Text(n.Security) }},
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
	{Label: "wifi-label-wifi", Value: func(s Status) op.Value { return switched.Value(s.Enabled) }},
	{Label: "wifi-label-network", Value: func(s Status) op.Value { return op.Text(s.network().Name) }},
	{Label: "wifi-label-signal", Value: func(s Status) op.Value { return s.network().signal() }},
	{Label: "wifi-label-security", Value: func(s Status) op.Value { return op.Text(s.network().Security) }},
}

func (s Status) line() op.Document {
	return op.Answer(switched.Value(s.Enabled), op.Text(s.network().Name), s.network().signal())
}

func status(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, op.None, Status]{
		Verb: "status", Effect: op.Read, Public: true,
		Summary: locale.Key("wifi-status"),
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
		Summary: locale.Key("wifi-watch"),
		Help:    locale.Key("wifi-watch-help"),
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
		Summary: locale.Key("wifi-power"),
		Help:    locale.Key("wifi-power-help"),
		Params: func(to **op.Switch) []op.Param {
			return []op.Param{switched.Param(to, locale.Key("wifi-power-state"))}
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
		Summary: locale.Key("wifi-list"),
		Help:    locale.Key("wifi-list-help"),
		Run:     func(ctx context.Context, r radio, _ op.None) ([]Network, error) { return networks(ctx, r) },
		View:    networkFields.Table(locale.Key("wifi-list-empty"), Network.isConnected),
	})
}

func networks(ctx context.Context, r radio) ([]Network, error) {
	state, err := r.State(ctx)
	return state.Networks, err
}

func scan(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, op.None, []Network]{
		Verb: "scan", Effect: op.Write, Public: true,
		Summary: locale.Key("wifi-scan"),
		Run: func(ctx context.Context, r radio, _ op.None) ([]Network, error) {
			if err := r.Scan(ctx); err != nil {
				return nil, err
			}
			heard, err := networks(ctx, r)
			return slices.DeleteFunc(heard, func(n Network) bool { return !n.InRange }), err
		},
		View: networkFields.Table(locale.Key("wifi-scan-empty"), Network.isConnected),
	})
}

// networkParam names a network, completed from those that fit.
func networkParam(on op.Service[radio], into *string, help locale.Text, fits func(Network) bool) op.Param {
	return op.Arg("network", into, help).
		Completing(named.Completing(on, func(ctx context.Context, r radio) ([]Network, error) {
			all, err := networks(ctx, r)
			return slices.DeleteFunc(all, func(n Network) bool { return !fits(n) }), err
		}, func(n Network) op.Candidate { return op.Candidate{Value: n.Name, Help: locale.Verbatim(n.Security)} }))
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
		Summary: locale.Key("wifi-connect"),
		Help:    locale.Key("wifi-connect-help"),
		Examples: []op.Example{
			{Args: "Home --passphrase -", Does: locale.Key("wifi-connect-example-1")},
			{Args: "Attic --hidden --passphrase - < key", Does: locale.Key("wifi-connect-example-2")},
		},
		WaitsForUser: true,
		Params: func(p *connectParams) []op.Param {
			return []op.Param{
				networkParam(on, &p.Network, locale.Key("wifi-connect-network"), func(n Network) bool { return n.InRange && !n.Connected }),
				op.Flag("passphrase", &p.Passphrase, locale.Key("wifi-connect-passphrase")).Short('p'),
				op.Flag("hidden", &p.Hidden, locale.Key("wifi-connect-hidden")),
				op.Flag("security", &p.Security, locale.Say("wifi-connect-security", locale.Str("default", wordFor(network.SecurityWPA2)))),
			}
		},
		Run:  join,
		View: Network.answer,
	})
}

func join(ctx context.Context, r radio, p connectParams) (Network, error) {
	if p.Security != "" && !p.Hidden {
		return Network{}, op.Fail(op.Misused, "wifi-error-security-not-hidden")
	}
	if p.Hidden {
		kind := p.Security.kind(p.Passphrase)
		if err := r.JoinHidden(ctx, p.Network, kind, string(p.Passphrase)); err != nil {
			return Network{}, said(err, p.Network)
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
		return Network{}, said(err, p.Network)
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
		return Network{}, locale.Fail("wifi-error-not-in-range", named.Quoted(name))
	}
	return found, nil
}

func disconnect(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, op.None, Status]{
		Verb: "disconnect", Effect: op.Write, Public: true,
		Summary: locale.Key("wifi-disconnect"),
		Run: func(ctx context.Context, r radio, _ op.None) (Status, error) {
			state, err := r.State(ctx)
			if err != nil {
				return Status{}, err
			}
			return Status{Enabled: state.Enabled}, r.Disconnect(ctx)
		},
		View: func(Status) op.Document { return op.Answer(op.Message(locale.Key("wifi-disconnected")).In(op.Muted)) },
	})
}

func forget(on op.Service[radio]) op.Operation {
	return op.New(on, op.Spec[radio, string, Network]{
		Verb: "forget", Effect: op.Destructive, Public: true,
		Summary: locale.Key("wifi-forget"),
		Params: func(name *string) []op.Param {
			return []op.Param{networkParam(on, name, locale.Key("wifi-forget-network"), func(n Network) bool { return n.Saved })}
		},
		Confirm: func(name string) locale.Text { return locale.Say("wifi-forget-confirm", locale.Str("name", name)) },
		Run: func(ctx context.Context, r radio, name string) (Network, error) {
			all, err := networks(ctx, r)
			if err != nil {
				return Network{}, err
			}
			of, ok := known(all, name)
			if !ok || !of.Saved {
				return Network{}, locale.Fail("wifi-error-no-saved-network", named.Quoted(name))
			}
			of.Connected, of.Saved = false, false
			return of, r.Forget(ctx, name)
		},
		View: func(n Network) op.Document {
			return op.Answer(op.Message(locale.Say("wifi-forgot", locale.Str("name", n.Name))))
		},
	})
}
