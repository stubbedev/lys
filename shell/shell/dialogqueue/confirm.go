package dialogqueue

import (
	"context"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// ConfirmInterface is the interface the shell's dialog queue answers as.
const ConfirmInterface = "dev.stubbe.lys.DialogQueue1"

// ConfirmAddress is where the shell serves its dialog queue, which a call
// may start it for.
var ConfirmAddress = dbusx.Address{Name: shellbus.Name, Path: shellbus.DialogQueuePath, Interface: ConfirmInterface, Activatable: true}

// Decision is what a confirmation answered: allow this call once,
// allow the tool for this chat, or deny it.
type Decision string

// Decision values a confirmation can answer with.
const (
	DecisionAllowOnce Decision = "allow-once"
	DecisionAllowChat Decision = "allow-chat"
	DecisionDeny      Decision = "deny"
)

// ConfirmRequest is the title, body and button labels of one confirmation,
// with the tool and chat it belongs to when a chat-scoped decision is offered.
type ConfirmRequest struct {
	Title          string
	Body           string
	GrantLabel     string
	DenyLabel      string
	Tool           string
	ChatID         string
	AllowChatLabel string
}

// ConfirmHost asks the shell user to grant or deny a confirmation.
type ConfirmHost interface {
	Confirm(ConfirmRequest) bool
}

// ConfirmDecider is implemented by hosts that can offer the per-chat
// AllowChat decision in addition to AllowOnce and Deny.
type ConfirmDecider interface {
	Decide(ConfirmRequest) Decision
}

// ConfirmDaemon serves ConfirmHost on the bus.
type ConfirmDaemon struct {
	Host ConfirmHost
}

// Confirm asks the host and answers its decision.
func (d *ConfirmDaemon) Confirm(req ConfirmRequest) (bool, *dbus.Error) {
	return d.Host.Confirm(req), nil
}

// Decide serves the richer confirmation protocol when the host implements
// ConfirmDecider; hosts that only answer bool report the method unsupported
// so callers fall back to the portal dialog with explicit choices.
func (d *ConfirmDaemon) Decide(req ConfirmRequest) (string, *dbus.Error) {
	if dec, ok := d.Host.(ConfirmDecider); ok {
		return string(dec.Decide(req)), nil
	}
	if req.ChatID == "" {
		if d.Host.Confirm(req) {
			return string(DecisionAllowOnce), nil
		}
		return string(DecisionDeny), nil
	}
	return "", dbus.NewError(dbusx.NameUnknownMethod, []any{"per-chat decisions are not supported"})
}

// ServeConfirm serves ConfirmHost as dev.stubbe.lys.DialogQueue1 until the returned func runs.
func ServeConfirm(conn *dbus.Conn, host ConfirmHost) (func(), error) {
	return dbusx.Export(conn, ConfirmAddress.Path, dbusx.Interface{Name: ConfirmAddress.Interface, Methods: &ConfirmDaemon{Host: host}})
}

// ConfirmClient asks the shell's dialog queue over the bus.
type ConfirmClient struct {
	remote dbusx.Remote
}

// NewConfirmClient returns a client for conn's dialog queue.
func NewConfirmClient(conn *dbus.Conn) *ConfirmClient {
	return &ConfirmClient{remote: dbusx.NewRemote(conn, ConfirmAddress)}
}

// Confirm asks the user and returns whether they granted req.
func (c *ConfirmClient) Confirm(ctx context.Context, req ConfirmRequest) (bool, error) {
	return dbusx.Ask[bool](ctx, c.remote, "Confirm", req)
}

// Decide asks the user for a per-chat decision on req.
func (c *ConfirmClient) Decide(ctx context.Context, req ConfirmRequest) (Decision, error) {
	d, err := dbusx.Ask[Decision](ctx, c.remote, "Decide", req)
	if err != nil {
		return DecisionDeny, err
	}
	switch d {
	case DecisionAllowOnce, DecisionAllowChat, DecisionDeny:
		return d, nil
	default:
		return DecisionDeny, nil
	}
}
