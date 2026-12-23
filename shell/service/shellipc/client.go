package shellipc

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Client asks the running shell, which it never starts unless told to.
type Client struct {
	conn   *dbus.Conn
	remote dbusx.Remote
}

// NewClient is a client on conn, a connection to the session bus.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{conn: conn, remote: dbusx.NewRemote(conn, Address)}
}

// Running reports whether the session has a shell, one that is still
// starting too.
func (c *Client) Running(ctx context.Context) (bool, error) {
	_, err := dbusx.NameOwner(ctx, c.conn, AppID)
	switch {
	case err == nil:
		return true, nil
	case dbusx.Unowned(err):
		return false, nil
	default:
		return false, fmt.Errorf("look for the shell: %w", err)
	}
}

// Started reports whether the running shell has finished starting.
func (c *Client) Started(ctx context.Context) (bool, error) {
	return dbusx.Read(ctx, c.remote, Started)
}

// Lock has the shell lock the session and returns once it is locked;
// dbusx.ErrRefused is a shell whose config disables locking, or a
// compositor that did not lock.
func (c *Client) Lock(ctx context.Context) error { return c.remote.Call(ctx, "Lock", nil) }

// Inspect opens the shell's widget inspector.
func (c *Client) Inspect(ctx context.Context) error { return c.remote.Call(ctx, "Inspect", nil) }

// Start has the bus start the shell and returns once it serves its
// interfaces; a shell that runs is left as it is.
func (c *Client) Start(ctx context.Context) error {
	if err := c.conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.StartServiceByName", 0, Address.Name, uint32(0)).Err; err != nil {
		return fmt.Errorf("start the shell: %w", err)
	}
	return nil
}

// Stop has the shell quit and returns once it has left the session, which
// can then have another. A session without a shell is
// dbusx.ErrNotRunning.
func (c *Client) Stop(ctx context.Context) error {
	left, failed := make(chan struct{}, 1), make(chan error, 1)
	watch, err := dbusx.WatchSignals(ctx, c.conn, dbusx.FromBus(),
		func(err error) {
			select {
			case failed <- err:
			default:
			}
		},
		dbusx.OnNameLost(func(string, dbus.Sequence) error {
			select {
			case left <- struct{}{}:
			default:
			}
			return nil
		}).WithArg0(AppID))
	if err != nil {
		return fmt.Errorf("watch the shell stop: %w", err)
	}
	return errors.Join(c.quit(ctx, left, failed), watch.Stop())
}

func (c *Client) quit(ctx context.Context, left <-chan struct{}, failed <-chan error) error {
	leftUnanswered := func(err error) bool { return dbusx.Gone(err) && !dbusx.Unowned(err) }
	if err := c.remote.Call(ctx, "Quit", nil); err != nil && !leftUnanswered(err) {
		return err
	}
	select {
	case <-left:
		return nil
	case err := <-failed:
		return fmt.Errorf("watch the shell stop: %w", err)
	case <-ctx.Done():
		return fmt.Errorf("wait for the shell to stop: %w", ctx.Err())
	}
}
