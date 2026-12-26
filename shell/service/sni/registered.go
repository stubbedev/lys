package sni

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/statusnotifier"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func registrations(ctx context.Context, conn *dbus.Conn) ([]string, error) {
	var regs []string
	if err := conn.Object(statusnotifier.WatcherName, statusnotifier.WatcherPath).CallWithContext(ctx, dbusx.MethodGet, 0, statusnotifier.WatcherInterface, "RegisteredStatusNotifierItems").Store(&regs); err != nil {
		return nil, fmt.Errorf("read the items registered with %s: %w", statusnotifier.WatcherName, err)
	}
	return regs, nil
}

// Registered reads, once, the items registered with the running
// watcher, without their pixmaps, all at the same time: one that does not
// answer holds up no other. It is left out and named in the error beside
// the items that did.
func Registered(ctx context.Context, conn *dbus.Conn) ([]Item, error) {
	regs, err := registrations(ctx, conn)
	if err != nil {
		return nil, err
	}
	read, errs := make([]*Item, len(regs)), make([]error, len(regs))
	reader := itemReader{conn: conn, refused: logutil.Logged("sni")}
	var reads sync.WaitGroup
	for i, reg := range regs {
		reads.Go(func() {
			bus, path := ParseAddress(reg)
			it, _, err := reader.item(ctx, bus, path)
			if err != nil {
				errs[i] = fmt.Errorf("read the tray item %s: %w", reg, err)
				return
			}
			read[i] = it
		})
	}
	reads.Wait()
	items := make([]Item, 0, len(regs))
	for _, it := range read {
		if it != nil {
			items = append(items, *it)
		}
	}
	return items, errors.Join(errs...)
}
