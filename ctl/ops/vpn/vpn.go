// Package vpn is the operations on the VPNs NetworkManager keeps, a
// plugin's and WireGuard ones alike.
package vpn

import (
	"context"
	"iter"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	"github.com/stubbedev/lys/ctl/ops/internal/nm"
	"github.com/stubbedev/lys/desktop/service/network"
)

// Noun is `lysctl vpn`.
func Noun(c *dial.Connections) op.Noun { return noun(onNetworkManager(c), onVpn1(c)) }

func noun(on op.Service[manager], signingIn op.Service[signIns]) op.Noun {
	return op.Noun{
		Name:    "vpn",
		Area:    op.System,
		Summary: "The saved VPNs, and bringing them up and down",
		Declare: func() []op.Operation {
			saved := nm.Operations[manager]{On: on, Word: "VPN"}
			return []op.Operation{
				status(on),
				saved.List(), saved.Show(), saved.Connect("A sign-in in the browser is waited for."), saved.Disconnect(),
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
	{Label: "State", Value: Status.state},
	{Label: "VPN", Value: Status.names},
}

func (s Status) line() op.Document { return op.Answer(s.state(), s.names()) }

func status(on op.Service[manager]) op.Operation {
	return op.New(on, op.Spec[manager, op.None, Status]{
		Verb: "status", Effect: op.Read, Public: true,
		Summary: "Show whether a VPN is up, and which",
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
		Summary: "Print the status now and whenever it changes",
		Run: func(ctx context.Context, m manager, _ op.None) iter.Seq2[Status, error] {
			return distinct.Of(m.Follow(ctx), statusOf)
		},
		View: Status.line,
	})
}

func completeSignIn(on op.Service[signIns]) op.Operation {
	return op.New(on, op.Spec[signIns, string, op.None]{
		Verb: "complete-sign-in", Effect: op.Write,
		Summary: "Hand the browser's answer to the VPN sign-in that waits for it",
		Help:    "The desktop runs this when a browser is sent to a globalprotectcallback: address at the end of a sign-in.",
		Params: func(uri *string) []op.Param {
			return []op.Param{op.Arg("uri", uri, "The address the browser was sent to")}
		},
		Run: func(ctx context.Context, s signIns, uri string) (op.None, error) {
			return op.None{}, s.CompleteSignIn(ctx, uri)
		},
		View: op.Done,
	})
}
