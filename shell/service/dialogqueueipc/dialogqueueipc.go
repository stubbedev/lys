// Package dialogqueueipc is dev.stubbe.lys.DialogQueue1: the shell asking its
// user whether another program may do something.
package dialogqueueipc

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the dialog queue's interface.
const Interface = "dev.stubbe.lys.DialogQueue1"

// Address is where the shell serves its dialog queue, which a call may
// start it for.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.DialogQueuePath, Interface: Interface, Activatable: true}

// Decision is what the user answered.
type Decision string

// The answers. AllowChat, for the rest of the chat, is one only to a
// request that names a chat.
const (
	AllowOnce Decision = "allow-once"
	AllowChat Decision = "allow-chat"
	Deny      Decision = "deny"
)

// Known reports whether d is one of the answers.
func (d Decision) Known() bool { return d == AllowOnce || d == AllowChat || d == Deny }

// Request is one question, (sssssss): its title, its body and the labels of
// its buttons, "" for the shell's own.
type Request struct {
	Title      string
	Body       string
	GrantLabel string
	DenyLabel  string
	// Tool is what the caller wants to use.
	Tool string
	// ChatID is the chat the tool is wanted in, "" for none.
	ChatID string
	// AllowChatLabel names AllowChat.
	AllowChatLabel string
}

// Host asks the user, blocking until they answer. A question they dismiss is
// denied.
type Host interface {
	Decide(Request) Decision
}

// Daemon serves a Host as dev.stubbe.lys.DialogQueue1.
type Daemon struct{ host Host }

// NewDaemon wraps the host for export.
func NewDaemon(host Host) *Daemon { return &Daemon{host: host} }

// Export serves the interface on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	return dbusx.Export(conn, Address.Path, dbusx.Interface{Name: Address.Interface, Methods: d})
}

// Decide asks the user and returns allow-once, allow-chat or deny.
func (d *Daemon) Decide(r Request) (string, *dbus.Error) { return string(d.host.Decide(r)), nil }

// Client calls the shell's dialog queue; it waits on the user, so it is
// bounded only by ctx.
type Client struct{ remote dbusx.Remote }

// NewClient addresses the dialog queue over conn.
func NewClient(conn *dbus.Conn) *Client { return &Client{remote: dbusx.NewRemote(conn, Address)} }

// Decide asks the user for a decision on r. An answer that there is not is
// an error.
func (c *Client) Decide(ctx context.Context, r Request) (Decision, error) {
	d, err := dbusx.Ask[Decision](ctx, c.remote, "Decide", r)
	if err != nil {
		return Deny, err
	}
	if !d.Known() || d == AllowChat && r.ChatID == "" {
		return Deny, fmt.Errorf("the shell answered %q to %q, which is no decision on it", d, r.Title)
	}
	return d, nil
}
