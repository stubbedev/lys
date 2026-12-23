package pulse

import (
	"context"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Client calls Audio1. A device goes by its name, and "" is the default
// one. A volume is in percent and returned as it became, from 0 to 100.
type Client struct{ remote dbusx.Remote }

// NewClient calls the service over conn, which stays the caller's.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{remote: dbusx.NewRemote(conn, Address)}
}

// of is the word for t in the names of the methods.
func (t DeviceType) of() string {
	if t == DeviceInput {
		return "Input"
	}
	return "Output"
}

func (t DeviceType) property() dbusx.Property[[]DeviceState, []DeviceState] {
	if t == DeviceInput {
		return inputs
	}
	return outputs
}

// Devices lists the outputs or the inputs.
func (c *Client) Devices(ctx context.Context, t DeviceType) ([]DeviceState, error) {
	return dbusx.Read(ctx, c.remote, t.property())
}

// FollowDevices has handle take the outputs or the inputs now and
// whenever they change, and failed told as dbusx.Follow says.
func (c *Client) FollowDevices(ctx context.Context, t DeviceType, handle func([]DeviceState), failed func(error)) (*dbusx.Watch, error) {
	return dbusx.Follow(ctx, c.remote, t.property(), handle, failed)
}

// SetVolume sets the volume of a device.
func (c *Client) SetVolume(ctx context.Context, t DeviceType, device string, percent float64) (float64, error) {
	return dbusx.Ask[float64](ctx, c.remote, "Set"+t.of()+"Volume", device, percent)
}

// AdjustVolume moves the volume of a device by some points.
func (c *Client) AdjustVolume(ctx context.Context, t DeviceType, device string, by float64) (float64, error) {
	return dbusx.Ask[float64](ctx, c.remote, "Adjust"+t.of()+"Volume", device, by)
}

// SetMuted mutes or unmutes a device.
func (c *Client) SetMuted(ctx context.Context, t DeviceType, device string, muted bool) error {
	return c.remote.Call(ctx, "Set"+t.of()+"Muted", nil, device, muted)
}

// ToggleMuted mutes a device or unmutes it, and returns which.
func (c *Client) ToggleMuted(ctx context.Context, t DeviceType, device string) (bool, error) {
	return dbusx.Ask[bool](ctx, c.remote, "Toggle"+t.of()+"Muted", device)
}

// SetDefault makes a device the default output or input.
func (c *Client) SetDefault(ctx context.Context, t DeviceType, device string) error {
	return c.remote.Call(ctx, "SetDefault"+t.of(), nil, device)
}

// Streams lists what applications play and record.
func (c *Client) Streams(ctx context.Context) ([]StreamState, error) {
	return dbusx.Read(ctx, c.remote, streams)
}

// FollowStreams is FollowDevices for the streams.
func (c *Client) FollowStreams(ctx context.Context, handle func([]StreamState), failed func(error)) (*dbusx.Watch, error) {
	return dbusx.Follow(ctx, c.remote, streams, handle, failed)
}

// SetStreamVolume sets the volume of a stream.
func (c *Client) SetStreamVolume(ctx context.Context, id uint32, percent float64) (float64, error) {
	return dbusx.Ask[float64](ctx, c.remote, "SetStreamVolume", id, percent)
}

// SetStreamMuted mutes or unmutes a stream.
func (c *Client) SetStreamMuted(ctx context.Context, id uint32, muted bool) error {
	return c.remote.Call(ctx, "SetStreamMuted", nil, id, muted)
}

// MoveStream moves a stream to another device of its direction.
func (c *Client) MoveStream(ctx context.Context, id uint32, device string) error {
	return c.remote.Call(ctx, "MoveStream", nil, id, device)
}

// Cards lists the sound cards.
func (c *Client) Cards(ctx context.Context) ([]CardEntry, error) {
	return dbusx.Read(ctx, c.remote, cards)
}

// FollowCards is FollowDevices for the cards.
func (c *Client) FollowCards(ctx context.Context, handle func([]CardEntry), failed func(error)) (*dbusx.Watch, error) {
	return dbusx.Follow(ctx, c.remote, cards, handle, failed)
}

// SetCardProfile switches the card with that index to another profile.
func (c *Client) SetCardProfile(ctx context.Context, card uint32, profile string) error {
	return c.remote.Call(ctx, "SetCardProfile", nil, card, profile)
}
