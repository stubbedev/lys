// Package desktopnotify sends freedesktop notifications over the
// session bus: D-Bus directly rather than notify-send, whose absence
// from PATH would silently drop every notification.
package desktopnotify

import (
	"context"
	"fmt"
	"log"
	"time"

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
// absolute path, its urgency, and Ref, what it is about as lys-shell's
// notification daemon answers its actions from ("" for nothing), and its Category, such as
// fdnotify.ReminderCategory ("" for none). A
// critical one stays up until dismissed and passes do-not-disturb.
type Notice struct {
	AppName string
	// DesktopEntry is the id of the application's desktop file ("" for none),
	// by which it is known whatever the language of AppName.
	DesktopEntry string
	Summary      string
	Body         string
	Icon         string
	Urgency      fdnotify.Urgency
	Ref          string
	Category     string
}

// message is n as the daemon receives it, its icon also in the
// image-path hint, as libnotify does: lys-shell's own popup reads that
// hint in its default icon mode.
func (n Notice) message() fdnotify.Message {
	hints := map[string]dbus.Variant{}
	if n.Icon != "" {
		hints[fdnotify.ImagePathHint] = dbus.MakeVariant(n.Icon)
	}
	if n.DesktopEntry != "" {
		hints[fdnotify.DesktopEntryHint] = dbus.MakeVariant(n.DesktopEntry)
	}
	if n.Ref != "" {
		hints[fdnotify.RefHint] = dbus.MakeVariant(n.Ref)
	}
	if n.Category != "" {
		hints[fdnotify.CategoryHint] = dbus.MakeVariant(n.Category)
	}
	if n.Urgency != fdnotify.UrgencyNormal {
		hints[fdnotify.UrgencyHint] = dbus.MakeVariant(n.Urgency.Byte())
	}
	return fdnotify.Message{AppName: n.AppName, AppIcon: n.Icon, Summary: n.Summary, Body: n.Body, Hints: hints}
}

// Send posts n with the daemon's default timeout.
func (s *Sender) Send(ctx context.Context, n Notice) error {
	_, err := s.send(ctx, n.message())
	return err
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
		if err := NewSender(conn).Send(ctx, n); err != nil {
			log.Printf("notify: %v", err)
		}
	}()
}
