package audio

import (
	"context"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/service/pulse"
)

// knob is what has a volume and a mute: a device, or the sound of an app.
type knob interface {
	read(context.Context) (Volume, error)
	// set and adjust return the volume in percent as it became.
	set(ctx context.Context, percent float64) (float64, error)
	adjust(ctx context.Context, by float64) (float64, error)
	mute(ctx context.Context, muted bool) error
	toggle(context.Context) (muted bool, err error)
}

// target is the knob an operation turns: that of the device in use unless
// a device or an app is named.
type target struct {
	side

	Device string
	App    string
}

func (t *target) params(on op.Service[sound]) []op.Param {
	return []op.Param{
		t.param(),
		op.Flag("device", &t.Device, deviceHelp).Short('d').Completing(devices(on, &t.side)),
		op.Flag("app", &t.App, appHelp).Short('a').Completing(completingApps(on, &t.side)),
	}
}

func (t target) knob(ctx context.Context, s sound) (knob, error) {
	switch {
	case t.App != "" && t.Device != "":
		return nil, op.Errorf(op.Misused, "name a device or an app, not both")
	case t.App != "":
		app, err := findApp(ctx, s, t.kind(), t.App)
		return appKnob{s, app}, err
	case t.Device != "":
		device, err := find(ctx, s, t.kind(), t.Device)
		return deviceKnob{s, t.kind(), device.Name}, err
	default:
		return deviceKnob{s, t.kind(), ""}, nil
	}
}

type deviceKnob struct {
	sound sound
	kind  pulse.DeviceType
	// device is its name, "" for the one in use.
	device string
}

func (k deviceKnob) read(ctx context.Context) (Volume, error) {
	device, err := find(ctx, k.sound, k.kind, k.device)
	return volumeOf(device.Volume, device.Muted), err
}

func (k deviceKnob) set(ctx context.Context, percent float64) (float64, error) {
	return k.sound.SetVolume(ctx, k.kind, k.device, percent)
}

func (k deviceKnob) adjust(ctx context.Context, by float64) (float64, error) {
	return k.sound.AdjustVolume(ctx, k.kind, k.device, by)
}

func (k deviceKnob) mute(ctx context.Context, muted bool) error {
	return k.sound.SetMuted(ctx, k.kind, k.device, muted)
}

func (k deviceKnob) toggle(ctx context.Context) (bool, error) {
	return k.sound.ToggleMuted(ctx, k.kind, k.device)
}

// appKnob turns the sound of an app, by how it was when it was found.
type appKnob struct {
	sound sound
	app   pulse.StreamState
}

func (k appKnob) read(context.Context) (Volume, error) {
	return volumeOf(k.app.Volume, k.app.Muted), nil
}

func (k appKnob) set(ctx context.Context, percent float64) (float64, error) {
	return k.sound.SetStreamVolume(ctx, k.app.ID, percent)
}

func (k appKnob) adjust(ctx context.Context, by float64) (float64, error) {
	return k.set(ctx, min(max(k.app.Volume+by, 0), 100))
}

func (k appKnob) mute(ctx context.Context, muted bool) error {
	return k.sound.SetStreamMuted(ctx, k.app.ID, muted)
}

func (k appKnob) toggle(ctx context.Context) (bool, error) {
	return !k.app.Muted, k.mute(ctx, !k.app.Muted)
}
