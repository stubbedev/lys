package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc"
)

const notifyTimeout = 5 * time.Second

func notify(summary string) error {
	ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
	defer cancel()
	conn, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return fmt.Errorf("notify %q: session bus: %w", summary, err)
	}
	_, err = fdnotify.Notify(ctx, conn, fdnotify.Message{AppName: wmipc.Program, Summary: summary})
	return errors.Join(err, conn.Close())
}
