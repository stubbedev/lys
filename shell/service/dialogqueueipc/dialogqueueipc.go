// Package dialogqueueipc is dev.stubbe.lys.DialogQueue1: the shell asking its
// user whether another program may do something.
package dialogqueueipc

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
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

// Host asks the user, blocking until they answer or ctx ends: the caller
// took the question back, or left. A question they dismiss is denied. The
// caller's handle is unique among the questions asked.
type Host interface {
	Decide(ctx context.Context, caller portaldialogs.Caller, r Request) Decision
}

// Daemon serves a Host as dev.stubbe.lys.DialogQueue1.
type Daemon struct{ host Host }

// NewDaemon wraps the host for export.
func NewDaemon(host Host) *Daemon { return &Daemon{host: host} }

// Export serves the interface on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	return dbusx.Export(conn, Address.Path, dbusx.Interface{
		Name: Address.Interface, Methods: methods{conn: conn, host: d.host, questions: newQuestions()},
	})
}

type methods struct {
	conn      *dbus.Conn
	host      Host
	questions *questions
}

// ownHandle is handle as sender alone can name it.
func ownHandle(sender dbus.Sender, handle string) string { return string(sender) + handle }

// Decide asks the user for caller and returns allow-once, allow-chat or
// deny. The question goes when its handle is dismissed or the sender leaves
// the bus.
func (m methods) Decide(sender dbus.Sender, caller portaldialogs.Caller, r Request) (string, *dbus.Error) {
	caller.Handle = ownHandle(sender, caller.Handle)
	ctx, answered, err := m.questions.ask(caller.Handle)
	if err != nil {
		return "", dbusx.Refuse(err)
	}
	defer answered()
	stop, err := m.takeBackWithout(ctx, sender, caller.Handle)
	if err != nil {
		return "", dbusx.Refuse(fmt.Errorf("ask %q: %w", r.Title, err))
	}
	defer stop()
	return string(m.host.Decide(ctx, caller, r)), nil
}

// takeBackWithout takes the question at handle back once sender is not on
// the bus, until stop runs.
func (m methods) takeBackWithout(ctx context.Context, sender dbus.Sender, handle string) (stop func(), err error) {
	watch, err := dbusx.WatchSignals(ctx, m.conn, dbusx.FromBus(),
		func(err error) { log.Printf("dialog queue: watch %s: %v", sender, err) },
		dbusx.OnOwnerChange(string(sender), func(_, owner string, _ dbus.Sequence) error {
			if owner == "" {
				m.questions.takeBack(handle)
			}
			return nil
		}))
	if err != nil {
		return nil, fmt.Errorf("watch %s: %w", sender, err)
	}
	if _, err := dbusx.NameOwner(ctx, m.conn, string(sender)); err != nil {
		m.questions.takeBack(handle)
	}
	return func() {
		if err := watch.Stop(); err != nil && !errors.Is(err, dbusx.ErrDisconnected) {
			log.Printf("dialog queue: watch %s: %v", sender, err)
		}
	}, nil
}

// Dismiss takes back the question the sender asked at handle. One it did
// not ask, or that is answered, is none of its business and stays.
func (m methods) Dismiss(sender dbus.Sender, handle string) *dbus.Error {
	m.questions.takeBack(ownHandle(sender, handle))
	return nil
}

// Client calls the shell's dialog queue; it waits on the user, so it is
// bounded only by ctx.
type Client struct{ remote dbusx.Remote }

// NewClient addresses the dialog queue over conn.
func NewClient(conn *dbus.Conn) *Client { return &Client{remote: dbusx.NewRemote(conn, Address)} }

// Decide asks the user for a decision on r in the name of asker, the
// desktop id or else the name of the program that wants to know, "" for one
// it cannot tell. When ctx ends first the question leaves the screen. An
// answer that there is not is an error.
func (c *Client) Decide(ctx context.Context, asker string, r Request) (Decision, error) {
	caller := portaldialogs.Caller{Handle: "/" + rand.Text(), AppID: asker}
	d, err := dbusx.Ask[Decision](ctx, c.remote, "Decide", caller, r)
	if err != nil {
		if ctx.Err() != nil {
			err = errors.Join(err, c.remote.Tell(context.WithoutCancel(ctx), "Dismiss", caller.Handle))
		}
		return Deny, err
	}
	if !d.Known() || d == AllowChat && r.ChatID == "" {
		return Deny, fmt.Errorf("the shell answered %q to %q, which is no decision on it", d, r.Title)
	}
	return d, nil
}
