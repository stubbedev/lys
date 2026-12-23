package mpris

import (
	"context"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Client calls Media1. A player goes by its id, and "" is the active one.
// A player that is not there, or none being active, is dbusx.ErrNotFound,
// and one that cannot do it dbusx.ErrUnavailable.
type Client struct{ remote dbusx.Remote }

// NewClient calls the service over conn, which stays the caller's.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{remote: dbusx.NewRemote(conn, Address)}
}

// Players reads the players and which one is active.
func (c *Client) Players(ctx context.Context) (Players, error) { return players.Read(ctx, c.remote) }

// Follow has handle take the players now and whenever they change, and
// failed told as dbusx.Follow says.
func (c *Client) Follow(ctx context.Context, handle func(Players), failed func(error)) (*dbusx.Watch, error) {
	return players.Follow(ctx, c.remote, handle, failed)
}

// Play starts or resumes playback; a player already playing stays so.
func (c *Client) Play(ctx context.Context, player string) error {
	return c.remote.Call(ctx, "Play", nil, player)
}

// Pause pauses playback; a player already paused stays so.
func (c *Client) Pause(ctx context.Context, player string) error {
	return c.remote.Call(ctx, "Pause", nil, player)
}

// PlayPause plays a player that does not, and pauses one that does.
func (c *Client) PlayPause(ctx context.Context, player string) error {
	return c.remote.Call(ctx, "PlayPause", nil, player)
}

// Stop stops playback.
func (c *Client) Stop(ctx context.Context, player string) error {
	return c.remote.Call(ctx, "Stop", nil, player)
}

// Next skips to the next track.
func (c *Client) Next(ctx context.Context, player string) error {
	return c.remote.Call(ctx, "Next", nil, player)
}

// Previous goes back to the previous track.
func (c *Client) Previous(ctx context.Context, player string) error {
	return c.remote.Call(ctx, "Previous", nil, player)
}

// Position is how far into its track the player is now. Nothing announces
// it.
func (c *Client) Position(ctx context.Context, player string) (time.Duration, error) {
	ms, err := dbusx.Ask[int64](ctx, c.remote, "Position", player)
	return intconv.Duration(ms, time.Millisecond), err
}

// SetPosition moves the player to position in its track, the start for one
// before it. One past the end of a track of known length is
// dbusx.ErrInvalidArgs.
func (c *Client) SetPosition(ctx context.Context, player string, position time.Duration) error {
	return c.remote.Call(ctx, "SetPosition", nil, player, position.Milliseconds())
}

// SetShuffle turns shuffle on or off.
func (c *Client) SetShuffle(ctx context.Context, player string, on bool) error {
	return c.remote.Call(ctx, "SetShuffle", nil, player, on)
}

// ToggleShuffle turns shuffle on when it is off, and off when it is on.
func (c *Client) ToggleShuffle(ctx context.Context, player string) error {
	return c.remote.Call(ctx, "ToggleShuffle", nil, player)
}

// SetLoop sets what the player repeats; LoopUnsupported is
// dbusx.ErrInvalidArgs.
func (c *Client) SetLoop(ctx context.Context, player string, mode LoopMode) error {
	return c.remote.Call(ctx, "SetLoop", nil, player, mode.String())
}

// SetActivePlayer makes a player the active one.
func (c *Client) SetActivePlayer(ctx context.Context, player string) error {
	return c.remote.Call(ctx, "SetActivePlayer", nil, player)
}
