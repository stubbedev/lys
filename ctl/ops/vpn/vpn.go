// Package vpn is the operations on the VPNs NetworkManager keeps, a
// plugin's and WireGuard ones alike.
package vpn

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
	"github.com/stubbedev/lys/ctl/ops/internal/nm"
	"github.com/stubbedev/lys/desktop/service/network"
)

// Noun is `lysctl vpn`.
func Noun(c *dial.Connections) op.Noun { return noun(onNetworkManager(c), onVpn1(c)) }

func noun(on op.Service[manager], signingIn op.Service[signIns]) op.Noun {
	return op.Noun{
		Name:    "vpn",
		Area:    op.System,
		Summary: locale.Key("vpn-summary"),
		Declare: func() []op.Operation {
			saved := nm.Operations[manager]{On: on, Arg: "vpn", Words: nm.Words{
				Param: "vpn-param-vpn", List: "vpn-list", Empty: "vpn-list-empty", Show: "vpn-show",
				Connect: "vpn-connect", ConnectHelp: "vpn-connect-help", Disconnect: "vpn-disconnect",
				Kind: named.Kind{NoneCalled: "vpn-error-no-vpn", SeveralCalled: "vpn-error-several-vpns"},
			}}
			return []op.Operation{
				status(on),
				saved.List(), saved.Show(), saved.Connect(), saved.Disconnect(),
				completeSignIn(signingIn),
				watch(on),
			}
		},
	}
}

// Status is which VPNs are up.
type Status struct {
	// State is that of the VPN that is furthest: connected with one up, then
	// connecting, disconnecting, and disconnected without any.
	State string `json:"state"`
	// Active is the VPNs that are up, or on their way up or down.
	Active []nm.Connection `json:"active"`
}

func statusOf(vpns []nm.Connection) Status {
	active := slices.DeleteFunc(vpns, func(c nm.Connection) bool { return !c.IsActive() })
	for _, state := range []network.ActiveState{network.ActiveActivated, network.ActiveActivating, network.ActiveDeactivating} {
		if slices.ContainsFunc(active, func(c nm.Connection) bool { return c.State == state.String() }) {
			return Status{State: state.String(), Active: active}
		}
	}
	return Status{State: network.ActiveDeactivated.String(), Active: []nm.Connection{}}
}

func (s Status) state() op.Value { return nm.StateValue(s.State) }

func (s Status) names() op.Value {
	names := make([]string, len(s.Active))
	for i, vpn := range s.Active {
		names[i] = vpn.Name
	}
	return op.Text(strings.Join(names, ", "))
}

var statusFields = op.Fields[Status]{
	{Label: "ctl-label-state", Value: Status.state},
	{Label: "vpn-label-vpn", Value: Status.names},
}

func (s Status) line() op.Document { return op.Answer(s.state(), s.names()) }

func status(on op.Service[manager]) op.Operation {
	return op.New(on, op.Spec[manager, op.None, Status]{
		Verb: "status", Effect: op.Read, Public: true,
		Summary: locale.Key("vpn-status"),
		Run: func(ctx context.Context, m manager, _ op.None) (Status, error) {
			vpns, err := nm.Sorted(ctx, m)
			return statusOf(vpns), err
		},
		View: statusFields.Record,
	})
}

func watch(on op.Service[manager]) op.Operation {
	return op.Watch(on, op.WatchSpec[manager, op.None, Status]{
		Verb:    "watch",
		Summary: locale.Key("vpn-watch"),
		Run: func(ctx context.Context, m manager, _ op.None) iter.Seq2[Status, error] {
			return distinct.Of(m.Follow(ctx), statusOf)
		},
		View: Status.line,
	})
}

func completeSignIn(on op.Service[signIns]) op.Operation {
	return op.New(on, op.Spec[signIns, string, op.None]{
		Verb: "complete-sign-in", Effect: op.Write,
		Summary: locale.Key("vpn-complete-sign-in"),
		Help:    locale.Key("vpn-complete-sign-in-help"),
		Params: func(uri *string) []op.Param {
			return []op.Param{op.Arg("uri", uri, locale.Key("vpn-complete-sign-in-uri"))}
		},
		Run: func(ctx context.Context, s signIns, uri string) (op.None, error) {
			return op.None{}, s.CompleteSignIn(ctx, uri)
		},
		View: op.Done,
	})
}
