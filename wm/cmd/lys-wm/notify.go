package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	notifyTimeout       = 5 * time.Second
	notificationsName   = "org.freedesktop.Notifications"
	notificationsObject = dbus.ObjectPath("/org/freedesktop/Notifications")
)

func notify(summary string) error {
	ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
	defer cancel()
	conn, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return fmt.Errorf("connect to the session bus: %w", err)
	}
	return errors.Join(postNotification(ctx, conn, summary), conn.Close())
}

func postNotification(ctx context.Context, conn *dbus.Conn, summary string) error {
	err := conn.Object(notificationsName, notificationsObject).CallWithContext(ctx, notificationsName+".Notify", 0,
		"lys-wm", uint32(0), "", summary, "", []string{}, map[string]dbus.Variant{}, int32(-1)).Err
	if err != nil {
		return fmt.Errorf("notify %q: %w", summary, err)
	}
	return nil
}
