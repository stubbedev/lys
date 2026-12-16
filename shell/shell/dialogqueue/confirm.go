package dialogqueue

import (
	"context"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// ConfirmServiceName is the bus name the shell's dialog queue answers as.
const (
	ConfirmServiceName = "dev.stubbe.lys.DialogQueue1"
	ConfirmServicePath = dbus.ObjectPath("/dev/stubbe/lys/DialogQueue")
	ConfirmInterface   = "dev.stubbe.lys.DialogQueue1"
)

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
	return "", dbus.NewError("org.freedesktop.DBus.Error.UnknownMethod", []any{"per-chat decisions are not supported"})
}

// ServeConfirm serves ConfirmHost as dev.stubbe.lys.DialogQueue1 until the returned func runs.
func ServeConfirm(conn *dbus.Conn, host ConfirmHost) (func(), error) {
	return dbusx.Serve(conn, dbusx.Service{
		Name:      ConfirmServiceName,
		Path:      ConfirmServicePath,
		Interface: ConfirmInterface,
		Methods:   &ConfirmDaemon{Host: host},
	})
}

// ConfirmClient asks the shell's dialog queue over the bus.
type ConfirmClient struct {
	obj dbus.BusObject
}

// NewConfirmClient returns a client for conn's dialog queue.
func NewConfirmClient(conn *dbus.Conn) *ConfirmClient {
	return &ConfirmClient{obj: conn.Object(ConfirmServiceName, ConfirmServicePath)}
}

// Confirm asks the user and returns whether they granted req.
func (c *ConfirmClient) Confirm(ctx context.Context, req ConfirmRequest) (bool, error) {
	var ok bool
	err := c.obj.CallWithContext(ctx, ConfirmInterface+".Confirm", 0, req).Store(&ok)
	return ok, err
}

// Decide asks the user for a per-chat decision on req.
func (c *ConfirmClient) Decide(ctx context.Context, req ConfirmRequest) (Decision, error) {
	var d string
	err := c.obj.CallWithContext(ctx, ConfirmInterface+".Decide", 0, req).Store(&d)
	if err != nil {
		return DecisionDeny, err
	}
	switch Decision(d) {
	case DecisionAllowOnce, DecisionAllowChat, DecisionDeny:
		return Decision(d), nil
	default:
		return DecisionDeny, nil
	}
}
