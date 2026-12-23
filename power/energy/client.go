package energy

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

func (c *Client) Report(ctx context.Context) (Report, error) {
	return dbusx.Read(ctx, c.remote, report)
}

func (c *Client) Follow(ctx context.Context, handle func(Report), failed func(error)) (*dbusx.Watch, error) {
	return dbusx.Follow(ctx, c.remote, report, handle, failed)
}

func (c *Client) Watch(ctx context.Context) error {
	if err := c.remote.Call(ctx, WatchMethod, nil); err != nil {
		return fmt.Errorf("ask %s to watch: %w", ServiceName, err)
	}
	return nil
}
