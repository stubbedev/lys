package audio

import (
	"context"
	"iter"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/latest"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// sound is what the operations need of the audio service. A device goes by
// its name, and "" is the one in use.
type sound interface {
	Devices(context.Context, pulse.DeviceType) ([]pulse.DeviceState, error)
	// Follow is the devices now and after each change, until ctx ends.
	Follow(context.Context, pulse.DeviceType) iter.Seq2[[]pulse.DeviceState, error]
	SetVolume(ctx context.Context, kind pulse.DeviceType, device string, percent float64) (float64, error)
	AdjustVolume(ctx context.Context, kind pulse.DeviceType, device string, by float64) (float64, error)
	SetMuted(ctx context.Context, kind pulse.DeviceType, device string, muted bool) error
	ToggleMuted(ctx context.Context, kind pulse.DeviceType, device string) (bool, error)
	SetDefault(ctx context.Context, kind pulse.DeviceType, device string) error

	Streams(context.Context) ([]pulse.StreamState, error)
	SetStreamVolume(ctx context.Context, id uint32, percent float64) (float64, error)
	SetStreamMuted(ctx context.Context, id uint32, muted bool) error
	MoveStream(ctx context.Context, id uint32, device string) error

	Cards(context.Context) ([]pulse.CardEntry, error)
	SetCardProfile(ctx context.Context, card uint32, profile string) error
}

func onAudio1(c *dial.Connections) op.Service[sound] {
	return dial.Session(c, dial.Identity{Name: locale.Key("audio-service"), Provider: identity.Name},
		func(conn *dbus.Conn) sound { return service{pulse.NewClient(conn)} })
}

// service is the audio service over Audio1.
type service struct{ *pulse.Client }

func (s service) Follow(ctx context.Context, kind pulse.DeviceType) iter.Seq2[[]pulse.DeviceState, error] {
	return latest.Of(ctx, func(ctx context.Context, handle func([]pulse.DeviceState), failed func(error)) (*dbusx.Watch, error) {
		return s.FollowDevices(ctx, kind, handle, failed)
	})
}
