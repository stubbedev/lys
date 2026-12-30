// Package fdnotify is the client side of org.freedesktop.Notifications:
// the bus name, object path, methods and signals every lys client of a
// notification daemon shares, and the calls that post, close and probe.
package fdnotify

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	// Interface is the notification daemon's well-known bus name and
	// the interface it serves.
	Interface = "org.freedesktop.Notifications"
	// Path is the object the daemon serves Interface on.
	Path dbus.ObjectPath = "/org/freedesktop/Notifications"
	// NotifyMethod posts a notification.
	NotifyMethod = Interface + ".Notify"
	// CloseMethod withdraws a notification.
	CloseMethod = Interface + ".CloseNotification"
	// CapabilitiesMethod lists what the daemon supports.
	CapabilitiesMethod = Interface + ".GetCapabilities"
)

// ActionInvocation is what ActionInvoked carries: the notification and
// the key of the action the user picked.
type ActionInvocation struct {
	ID  uint32 `dbus:"id"`
	Key string `dbus:"action_key"`
}

// TokenGrant is what ActivationToken carries: the notification and the
// token minted from the press on it.
type TokenGrant struct {
	ID    uint32 `dbus:"id"`
	Token string `dbus:"activation_token"`
}

// Closure is what NotificationClosed carries: the notification and why
// it closed.
type Closure struct {
	ID     uint32 `dbus:"id"`
	Reason uint32 `dbus:"reason"`
}

// The signals the specification has a daemon send from Path.
var (
	ActionInvoked      = dbusx.NewSignal[ActionInvocation](Interface, "ActionInvoked")
	ActivationToken    = dbusx.NewSignal[TokenGrant](Interface, "ActivationToken")
	NotificationClosed = dbusx.NewSignal[Closure](Interface, "NotificationClosed")
)

// The hints of the specification lys's senders give and its daemon reads.
const (
	UrgencyHint   = "urgency"
	ImagePathHint = "image-path"
	CategoryHint  = "category"
	// DesktopEntryHint is the id of the desktop file of the application, what
	// it is known by in every language.
	DesktopEntryHint = "desktop-entry"
	// ProgressHint is no hint of the specification: what the daemons that
	// draw a progress bar take its percentage from.
	ProgressHint = "value"
)

// RefHint is the hint lys-shell's own senders name what a notification is
// about in (a mail message), kept with it in the history: an action
// pressed on it, however late and after any restart, is answered from the
// reference rather than by a sender still waiting for it.
const RefHint = "x-lys-ref"

// ActionLooksHint is lys-shell's a{s(sa(ss))} hint of how the buttons of a
// notification look, each an ActionLook by its action's key. Another daemon shows
// the plain buttons.
const ActionLooksHint = "x-lys-action-looks"

// ActionLook is a button with a symbolic icon, "" for none, and, where it has
// choices, a menu of them in place of its own action.
type ActionLook struct {
	Icon    string
	Choices []Action
}

// ReminderCategory is the category of a notification that reminds of an event
// or a todo.
const ReminderCategory = "x-lys.reminder"

// Urgency is the specification's urgency, low to critical; the zero one is
// normal, what a notification without UrgencyHint has.
type Urgency int8

// The urgencies, in their order.
const (
	UrgencyLow Urgency = iota - 1
	UrgencyNormal
	UrgencyCritical
)

// UrgencyFromByte reads UrgencyHint: 0 low, 2 critical, anything else
// normal.
func UrgencyFromByte(v byte) Urgency {
	switch v {
	case 0:
		return UrgencyLow
	case 2:
		return UrgencyCritical
	}
	return UrgencyNormal
}

// Byte is u as UrgencyHint carries it.
func (u Urgency) Byte() byte {
	switch u {
	case UrgencyLow:
		return 0
	case UrgencyCritical:
		return 2
	default:
		return 1
	}
}

// Action is one notification button: Key is what the daemon reports
// when it is pressed, Label what it shows.
type Action struct {
	Key   string
	Label string
}

// Message is one notification. AppIcon is a themed icon name or an
// absolute path. ReplacesID, when not 0, is the notification it
// updates. A zero Timeout leaves the expiry to the daemon and a
// negative one never expires.
type Message struct {
	AppName    string
	AppIcon    string
	Summary    string
	Body       string
	ReplacesID uint32
	Actions    []Action
	Hints      map[string]dbus.Variant
	Timeout    time.Duration
}

// Args is m as NotifyMethod's argument tuple.
func (m Message) Args() []any {
	actions := make([]string, 0, 2*len(m.Actions))
	for _, a := range m.Actions {
		actions = append(actions, a.Key, a.Label)
	}
	hints := m.Hints
	if hints == nil {
		hints = map[string]dbus.Variant{}
	}
	return []any{m.AppName, m.ReplacesID, m.AppIcon, m.Summary, m.Body, actions, hints, ExpireTimeout(m.Timeout)}
}

// ExpireTimeout is d as the specification's expire_timeout: -1 for the
// daemon's default when d is zero, 0 to never expire when it is
// negative, else its milliseconds, never rounded down to 0.
func ExpireTimeout(d time.Duration) int32 {
	switch {
	case d == 0:
		return -1
	case d < 0:
		return 0
	default:
		return max(1, intconv.Clamp[int32](d.Milliseconds()))
	}
}

// Posted is the daemon's answer to Notify: the notification's id and
// the sequence of the reply, after which every signal the daemon sends
// about that id is about this notification.
type Posted struct {
	ID       uint32
	Sequence dbus.Sequence
}

// Notify posts m to the daemon that owns Interface on conn.
func Notify(ctx context.Context, conn *dbus.Conn, m Message) (Posted, error) {
	call := daemon(conn).CallWithContext(ctx, NotifyMethod, 0, m.Args()...)
	if call.Err != nil {
		return Posted{}, fmt.Errorf("notify %q: %w", m.Summary, call.Err)
	}
	var id uint32
	if err := call.Store(&id); err != nil {
		return Posted{}, fmt.Errorf("notify %q: reply: %w", m.Summary, err)
	}
	return Posted{ID: id, Sequence: call.ResponseSequence}, nil
}

// Close withdraws the notification id.
func Close(ctx context.Context, conn *dbus.Conn, id uint32) error {
	if err := daemon(conn).CallWithContext(ctx, CloseMethod, 0, id).Err; err != nil {
		return fmt.Errorf("close notification %d: %w", id, err)
	}
	return nil
}

// Capabilities are the optional features the daemon running now
// supports. It never starts a daemon: without one running, the error is
// the bus's NameHasNoOwner (dbusx.Unowned).
func Capabilities(ctx context.Context, conn *dbus.Conn) ([]string, error) {
	var caps []string
	if err := daemon(conn).CallWithContext(ctx, CapabilitiesMethod, dbus.FlagNoAutoStart).Store(&caps); err != nil {
		return nil, fmt.Errorf("notification daemon capabilities: %w", err)
	}
	return caps, nil
}

func daemon(conn *dbus.Conn) dbus.BusObject { return conn.Object(Interface, Path) }
