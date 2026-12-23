package wallpaperipc

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Client calls Wallpaper1. An output goes by its name, and "" is every one.
// One that is not connected, or a file that is not there, is
// dbusx.ErrNotFound. A call that changes something starts a stopped shell;
// State and Follow are dbusx.ErrNotRunning then.
type Client struct{ remote dbusx.Remote }

// NewClient calls the service over conn, which stays the caller's.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{remote: dbusx.NewRemote(conn, Address)}
}

// State reads the wallpapers that are set.
func (c *Client) State(ctx context.Context) (State, error) { return state.Read(ctx, c.remote) }

// Follow has handle take the state now and whenever it changes, and failed
// told as dbusx.Follow says.
func (c *Client) Follow(ctx context.Context, handle func(State), failed func(error)) (*dbusx.Watch, error) {
	return state.Follow(ctx, c.remote, handle, failed)
}

// Set shows the image at path, which is absolute, on output.
func (c *Client) Set(ctx context.Context, output, path string) error {
	return c.remote.Call(ctx, "Set", nil, output, path)
}

// SetFit scales the wallpaper of output by fit.
func (c *Client) SetFit(ctx context.Context, output string, fit wallpapermode.FitMode) error {
	return c.remote.Call(ctx, "SetFit", nil, output, string(fit))
}

// StartCycling shows the images of directory, an absolute path, on every
// output, the next one after each interval. One that is not one or more
// whole seconds is dbusx.ErrInvalidArgs.
func (c *Client) StartCycling(ctx context.Context, directory string, interval time.Duration, order wallpapermode.CyclingMode) error {
	if interval%time.Second != 0 {
		return fmt.Errorf("the interval %s is not a number of whole seconds: %w", interval, dbusx.ErrInvalidArgs)
	}
	return c.remote.Call(ctx, "StartCycling", nil, directory, wholeSeconds(interval), string(order))
}

// StopCycling keeps the wallpapers as they are.
func (c *Client) StopCycling(ctx context.Context) error {
	return c.remote.Call(ctx, "StopCycling", nil)
}

// Next shows the next image of the cycle; without one it is
// dbusx.ErrNotFound.
func (c *Client) Next(ctx context.Context) error { return c.remote.Call(ctx, "Next", nil) }

// Previous shows the previous image of the cycle; without one it is
// dbusx.ErrNotFound.
func (c *Client) Previous(ctx context.Context) error { return c.remote.Call(ctx, "Previous", nil) }

// SetThemingOutput takes the colors from the wallpaper of output, of the
// first by name for "".
func (c *Client) SetThemingOutput(ctx context.Context, output string) error {
	return c.remote.Call(ctx, "SetThemingOutput", nil, output)
}

// ExtractColors takes the colors from the wallpaper again.
func (c *Client) ExtractColors(ctx context.Context) error {
	return c.remote.Call(ctx, "ExtractColors", nil)
}
