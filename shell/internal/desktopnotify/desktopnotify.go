// Package desktopnotify sends freedesktop notifications over the
// session bus: D-Bus directly rather than notify-send, whose absence
// from PATH would silently drop every notification.
package desktopnotify

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Sender delivers notifications on one bus connection.
type Sender struct {
	conn *dbus.Conn
}

// NewSender wraps an existing connection; the caller owns it.
func NewSender(conn *dbus.Conn) *Sender { return &Sender{conn: conn} }

// Notice is what one notification says: the application it comes
// from, its summary and body, its icon, a themed icon name or an
// absolute path, and Ref, what it is about as lys-shell's notification
// daemon answers its actions from ("" for nothing).
type Notice struct {
	AppName string
	Summary string
	Body    string
	Icon    string
	Ref     string
}

// message is n as the daemon receives it, its icon also in the
// image-path hint, as libnotify does: lys-shell's own popup reads that
// hint in its default icon mode.
func (n Notice) message() fdnotify.Message {
	hints := map[string]dbus.Variant{}
	if n.Icon != "" {
		hints["image-path"] = dbus.MakeVariant(n.Icon)
	}
	if n.Ref != "" {
		hints[notifymodel.RefHint] = dbus.MakeVariant(n.Ref)
	}
	return fdnotify.Message{AppName: n.AppName, AppIcon: n.Icon, Summary: n.Summary, Body: n.Body, Hints: hints}
}

// Send posts n with the daemon's default timeout and returns its id.
func (s *Sender) Send(ctx context.Context, n Notice) (uint32, error) {
	return s.send(ctx, n.message())
}

// urgencyCritical is the freedesktop urgency hint's critical level, which
// the daemon shows until dismissed and lets through do-not-disturb.
const urgencyCritical byte = 2

// SendCritical is Send at critical urgency.
func (s *Sender) SendCritical(ctx context.Context, n Notice) (uint32, error) {
	m := n.message()
	m.Hints["urgency"] = dbus.MakeVariant(urgencyCritical)
	return s.send(ctx, m)
}

func (s *Sender) send(ctx context.Context, m fdnotify.Message) (uint32, error) {
	p, err := fdnotify.Notify(ctx, s.conn, m)
	if err != nil {
		return 0, fmt.Errorf("desktopnotify: %w", err)
	}
	return p.ID, nil
}

// sendTimeout bounds Notify's fire-and-forget delivery.
const sendTimeout = 5 * time.Second

// Notify is Send on a fresh session-bus connection, on its own
// goroutine: errors are logged, never returned, since a missing
// notification must not fail the caller's real work.
func Notify(n Notice) {
	go func() {
		conn, err := dbus.ConnectSessionBus()
		if err != nil {
			log.Printf("notify: no session bus: %v", err)
			return
		}
		defer func() { _ = conn.Close() }()
		ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
		defer cancel()
		if _, err := NewSender(conn).Send(ctx, n); err != nil {
			log.Printf("notify: %v", err)
		}
	}()
}
