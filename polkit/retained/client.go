package retained

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

type Client struct{ remote dbusx.Remote }

func NewClient(conn *dbus.Conn) *Client {
	return &Client{remote: dbusx.NewRemote(conn, address)}
}

func (c *Client) Authorizations(ctx context.Context) ([]Authorization, error) {
	return dbusx.Read(ctx, c.remote, authorizations)
}

func (c *Client) Follow(ctx context.Context, handle func([]Authorization), failed func(error)) (*dbusx.Watch, error) {
	return dbusx.Follow(ctx, c.remote, authorizations, handle, failed)
}

func (c *Client) RevokeAll(ctx context.Context) error {
	if err := c.remote.Call(ctx, "RevokeAll", nil); err != nil {
		return fmt.Errorf("revoke every retained authorization through %s: %w", ServiceName, err)
	}
	return nil
}

func (c *Client) Revoke(ctx context.Context, id string) error {
	if err := c.remote.Call(ctx, "Revoke", nil, id); err != nil {
		return fmt.Errorf("revoke retained authorization %s through %s: %w", id, ServiceName, err)
	}
	return nil
}
