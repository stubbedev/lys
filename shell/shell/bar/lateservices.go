package bar

import (
	"context"
	"log"
	"sync"

	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// lateServiceNames are the system services whose modules the bars
// build only while they run. One can start after the shell: NixOS
// starts NetworkManager without D-Bus activation, so a shell started
// while it restarts finds it absent, and a switch can bring any of
// them up later.
var lateServiceNames = []string{networkmanager.BusName, bluetooth.BusName, powerprofiles.BusName}

// lateStart brings up a client the bars attach once it lands: apply
// hands it to the module context on the UI loop, stop ends it with the
// shell. ctx ends with the shell and bounds the start's calls.
type lateStart func(ctx context.Context) (apply func(*ModuleContext), stop func(), err error)

// lateServices starts the clients of lateServiceNames off the bars'
// first frame, rebuilding the bars around each as it lands, and
// rebuilds them each time one of the names gains an owner, first
// starting that service's client when starts holds one the shell still
// lacks. A start that fails is retried on the next appearance; one that
// succeeded is not run again.
type lateServices struct {
	mu        sync.Mutex
	stops     []func()
	unwatches []func() error
	starting  sync.WaitGroup
}

// lateClient is one service's client until it has started.
type lateClient struct {
	mu    sync.Mutex
	start lateStart
}

// watch follows the names on conn until ctx ends, and starts every
// client of starts at once. invoke runs on the UI loop; rebuild gets the
// client to apply, nil when there is none.
func (l *lateServices) watch(ctx context.Context, conn *dbus.Conn, starts map[string]lateStart, invoke func(func()), rebuild func(apply func(*ModuleContext))) error {
	clients := make(map[string]*lateClient, len(starts))
	for name, start := range starts {
		clients[name] = &lateClient{start: start}
	}
	for _, name := range lateServiceNames {
		c := clients[name]
		unwatch, err := dbusx.WatchOwner(ctx, conn, name, func(dbus.Sequence) {
			apply := l.bring(ctx, name, c)
			invoke(func() { rebuild(apply) })
		})
		if err != nil {
			return err
		}
		l.mu.Lock()
		l.unwatches = append(l.unwatches, unwatch)
		l.mu.Unlock()
	}
	for _, name := range lateServiceNames {
		c := clients[name]
		if c == nil {
			continue
		}
		l.starting.Go(func() {
			if apply := l.bring(ctx, name, c); apply != nil {
				invoke(func() { rebuild(apply) })
			}
		})
	}
	return nil
}

// bring starts c's client unless it already started, and hands back
// what to apply when this call started it.
func (l *lateServices) bring(ctx context.Context, name string, c *lateClient) func(*ModuleContext) {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.start == nil {
		return nil
	}
	apply, stop, err := c.start(ctx)
	if err != nil {
		log.Printf("bar: the client of %s did not start: %v", name, err)
		return nil
	}
	c.start = nil
	l.mu.Lock()
	l.stops = append(l.stops, stop)
	l.mu.Unlock()
	return apply
}

// stop ends the watches, taking their match rules off the shared
// connection, waits out the starts still running, whose context has
// ended, and stops every client that started.
func (l *lateServices) stop() {
	l.mu.Lock()
	unwatches := l.unwatches
	l.unwatches = nil
	l.mu.Unlock()
	for _, unwatch := range unwatches {
		if err := unwatch(); err != nil {
			log.Printf("bar: %v", err)
		}
	}
	l.starting.Wait()
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, stop := range l.stops {
		stop()
	}
	l.stops = nil
}
