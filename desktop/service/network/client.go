package network

import (
	"context"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Client reads NetworkManager state and saved profiles over a system-bus
// connection without owning the service's watches or secret agent.
type Client struct {
	conn *dbus.Conn
	n    nm
}

// NewClient addresses NetworkManager over conn, which stays the caller's.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{conn: conn, n: nm{conn: conn}}
}

// Snapshot reads the bar's network state.
func (c *Client) Snapshot(ctx context.Context) (Snapshot, error) {
	return NewOn(c.conn).Read(ctx)
}

// Details reads the first connected device of kind.
func (c *Client) Details(ctx context.Context, kind Link) (LinkDetails, bool, error) {
	return NewOn(c.conn).Details(ctx, kind)
}

// Settings snapshots NetworkManager's saved connections.
func (c *Client) Settings(ctx context.Context) (*Settings, error) {
	s := &Settings{nm: c.n}
	if err := s.reload(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

// Wifi is the wireless device with the saved profiles, false when there
// is none.
func (c *Client) Wifi(ctx context.Context) (*Wifi, bool, error) {
	device, ok, err := findWifiDevice(ctx, c.n)
	if err != nil || !ok {
		return nil, false, err
	}
	s, err := c.Settings(ctx)
	if err != nil {
		return nil, false, err
	}
	return &Wifi{nm: c.n, settings: s, Device: device}, true, nil
}
