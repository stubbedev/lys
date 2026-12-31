package bar

import (
	"context"
	"log"
	"sync"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// lateStart brings up a client the bars attach once it lands: apply
// hands it to the module context on the UI loop, stop ends it with the
// shell. ctx ends with the shell and bounds the start's calls.
type lateStart func(ctx context.Context) (apply func(*ModuleContext), stop func(), err error)

// lateLanded hears of a service that appeared, or whose client started,
// with the client to apply, nil when there is none.
type lateLanded func(service lateService, apply func(*ModuleContext))

// lateServices starts the clients of lateServiceTable off the bars'
// first frame, telling of each as it lands, and tells of a service each
// time its name gains an owner, first starting its client when starts
// holds one the shell still lacks. A start that fails is retried on the
// next appearance; one that succeeded is not run again.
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
// client of starts at once. landed runs off the UI loop.
func (l *lateServices) watch(ctx context.Context, conn *dbus.Conn, starts map[string]lateStart, landed lateLanded) error {
	clients := make(map[string]*lateClient, len(starts))
	for name, start := range starts {
		clients[name] = &lateClient{start: start}
	}
	for _, service := range lateServiceTable {
		c := clients[service.name]
		unwatch, err := dbusx.WatchOwner(ctx, conn, service.name, func(dbus.Sequence) {
			landed(service, l.bring(ctx, service.name, c))
		})
		if err != nil {
			return err
		}
		l.mu.Lock()
		l.unwatches = append(l.unwatches, unwatch)
		l.mu.Unlock()
	}
	for _, service := range lateServiceTable {
		c := clients[service.name]
		if c == nil {
			continue
		}
		l.starting.Go(func() {
			if apply := l.bring(ctx, service.name, c); apply != nil {
				landed(service, apply)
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
