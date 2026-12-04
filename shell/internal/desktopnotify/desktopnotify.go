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

// Send posts one notification with the daemon's default timeout and
// returns its id. appIcon is a themed icon name or an absolute path.
func (s *Sender) Send(ctx context.Context, appName, summary, body, appIcon string) (uint32, error) {
	return s.send(ctx, appName, summary, body, appIcon, iconHints(appIcon))
}

// urgencyCritical is the freedesktop urgency hint's critical level, which
// the daemon shows until dismissed and lets through do-not-disturb.
const urgencyCritical byte = 2

// SendCritical is Send at critical urgency.
func (s *Sender) SendCritical(ctx context.Context, appName, summary, body, appIcon string) (uint32, error) {
	hints := iconHints(appIcon)
	hints["urgency"] = dbus.MakeVariant(urgencyCritical)
	return s.send(ctx, appName, summary, body, appIcon, hints)
}

func (s *Sender) send(ctx context.Context, appName, summary, body, appIcon string, hints map[string]dbus.Variant) (uint32, error) {
	p, err := fdnotify.Notify(ctx, s.conn, fdnotify.Message{AppName: appName, AppIcon: appIcon, Summary: summary, Body: body, Hints: hints})
	if err != nil {
		return 0, fmt.Errorf("desktopnotify: %w", err)
	}
	return p.ID, nil
}

// sendTimeout bounds Notify's fire-and-forget delivery.
const sendTimeout = 5 * time.Second

// iconHints carries appIcon in the image-path hint too, as libnotify
// does: lys-shell's own popup reads that hint in its default icon mode.
func iconHints(appIcon string) map[string]dbus.Variant {
	hints := map[string]dbus.Variant{}
	if appIcon != "" {
		hints["image-path"] = dbus.MakeVariant(appIcon)
	}
	return hints
}

// Notify is Send on a fresh session-bus connection, on its own
// goroutine: errors are logged, never returned, since a missing
// notification must not fail the caller's real work.
func Notify(appName, summary, body, appIcon string) {
	go func() {
		conn, err := dbus.ConnectSessionBus()
		if err != nil {
			log.Printf("notify: no session bus: %v", err)
			return
		}
		defer func() { _ = conn.Close() }()
		ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
		defer cancel()
		if _, err := NewSender(conn).Send(ctx, appName, summary, body, appIcon); err != nil {
			log.Printf("notify: %v", err)
		}
	}()
}
