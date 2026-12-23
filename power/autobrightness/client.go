package autobrightness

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

func (c *Client) State(ctx context.Context) (State, error) {
	return dbusx.Read(ctx, c.remote, state)
}

func (c *Client) Room(ctx context.Context) (Room, error) { return dbusx.Read(ctx, c.remote, room) }

// Follow has the handlers take the room and the state now and each new
// one, the room first where both arrive at once, and failed told as
// dbusx.Follow says.
func (c *Client) Follow(ctx context.Context, handleState func(State), handleRoom func(Room), failed func(error)) (*dbusx.Watch, error) {
	return dbusx.FollowAll(ctx, c.remote, failed, dbusx.OnProperty(room, handleRoom), dbusx.OnProperty(state, handleState))
}

func (c *Client) Resume(ctx context.Context) error {
	if err := c.remote.Call(ctx, ResumeMethod, nil); err != nil {
		return fmt.Errorf("hand the backlight back to %s: %w", ServiceName, err)
	}
	return nil
}
