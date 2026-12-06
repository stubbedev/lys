package dbusx

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// settleTimeout bounds the read a connection sends itself before it
// announces a change.
const settleTimeout = 5 * time.Second

// PropertyChanges announces changes to the properties exported on one
// connection the way a single-threaded service such as systemd-logind
// orders them: a reply carrying a value from before a change never
// reaches a peer after the PropertiesChanged announcing it.
//
// godbus runs each read on a goroutine of its own and sends its reply
// once the getter has returned, outside any lock the getter took, so a
// lock alone cannot keep an older reply from overtaking a newer signal.
// PropertyChanges has the connection answer reads one at a time in
// arrival order, each reply sent before the next read runs, and
// announces a change only once a read the connection sends itself after
// applying it has been answered: every read that saw the older value
// arrived before that one and has had its reply sent. Replies and
// signals leave one connection in the order they are sent, and the bus
// delivers them in that order.
//
// The caller never waits for that read: a change is applied at once,
// and what it announces is sent from a goroutine of PropertyChanges's
// own, which runs while sends are queued.
type PropertyChanges struct {
	conn    *dbus.Conn
	failed  func(error)
	mu      sync.Mutex
	queued  []func() error
	sending bool
}

// OrderPropertyChanges has conn answer property reads (Get, GetAll) one
// at a time in arrival order and returns what announces changes to the
// properties exported on it; failed is told, on the goroutine sending
// them, of each announcement that could not be sent. Call it before
// exporting what it announces, so that no read of it is answered out of
// order; a getter on conn must then not wait on another read of conn.
// Each service on conn may order its own: they share the one lane of
// reads.
func OrderPropertyChanges(conn *dbus.Conn, failed func(error)) *PropertyChanges {
	conn.DispatchInOrder(PropertiesInterface, "Get", "GetAll")
	return &PropertyChanges{conn: conn, failed: failed}
}

// Announce applies change, which returns the properties of iface at path
// it changed with their new values, and returns without waiting on the
// bus; their PropertiesChanged goes out after the reply to every read of
// the older values. A change that returns none announces nothing.
// Changes are applied one at a time, and their signals go out in the
// order the changes were applied.
func (c *PropertyChanges) Announce(path dbus.ObjectPath, iface string, change func() map[string]any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	changed := change()
	if len(changed) == 0 {
		return
	}
	variants := make(map[string]dbus.Variant, len(changed))
	for name, v := range changed {
		variants[name] = dbus.MakeVariant(v)
	}
	c.queue(func() error {
		if err := c.settle(path, iface); err != nil {
			return err
		}
		if err := PropertiesChanged.signal.Emit(c.conn, path, ChangedProperties{Interface: iface, Changed: variants, Invalidated: []string{}}); err != nil {
			return fmt.Errorf("announce %v of %s at %s: %w", slices.Sorted(maps.Keys(changed)), iface, path, err)
		}
		return nil
	})
}

// Send has send, which sends another signal from the connection, run
// after the announcements queued before it, so that peers receive them
// in the order they were made. Its error goes to failed.
func (c *PropertyChanges) Send(send func() error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.queue(send)
}

func (c *PropertyChanges) queue(send func() error) {
	c.queued = append(c.queued, send)
	if c.sending {
		return
	}
	c.sending = true
	go c.drain()
}

func (c *PropertyChanges) drain() {
	for send := c.next(); send != nil; send = c.next() {
		if err := send(); err != nil {
			c.failed(err)
		}
	}
}

func (c *PropertyChanges) next() func() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.queued) == 0 {
		c.queued = nil
		c.sending = false
		return nil
	}
	send := c.queued[0]
	c.queued[0] = nil
	c.queued = c.queued[1:]
	return send
}

// settle reads iface at path from the connection itself, over the bus,
// returning once the reads that arrived before have been answered.
func (c *PropertyChanges) settle(path dbus.ObjectPath, iface string) error {
	ctx, cancel := context.WithTimeout(context.Background(), settleTimeout)
	defer cancel()
	if err := c.conn.Object(c.conn.Names()[0], path).CallWithContext(ctx, PropertiesInterface+".GetAll", 0, iface).Err; err != nil {
		return fmt.Errorf("read %s at %s back before announcing its change: %w", iface, path, err)
	}
	return nil
}
