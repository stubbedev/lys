// Package audio is the operations on sound: the volume, the mute, the
// devices, the apps that play and the sound cards.
package audio

import (
	"context"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
)

// Noun is `lysctl audio`.
func Noun(c *dial.Connections) op.Noun { return noun(onAudio1(c)) }

func noun(on op.Service[sound]) op.Noun {
	return op.Noun{
		Name:    "audio",
		Area:    op.Media,
		Summary: "The volume, the mute, the sound devices and the apps that play",
		Declare: func() []op.Operation {
			return []op.Operation{
				status(on), volume(on), mute(on), list(on), use(on), watch(on),
				apps(on), move(on), cards(on), profile(on),
			}
		},
	}
}

// Volume is the volume in percent, and whether it is muted.
type Volume struct {
	Volume int  `json:"volume"`
	Muted  bool `json:"muted"`
}

func (v Volume) values() []op.Value {
	return []op.Value{op.Percent(v.Volume), op.If(v.Muted, op.Text("muted").In(op.Warn))}
}

func (v Volume) view() op.Document { return op.Answer(v.values()...) }

type volumeParams struct {
	target

	Level *op.Level
}

func volume(on op.Service[sound]) op.Operation {
	return op.New(on, op.Spec[sound, volumeParams, Volume]{
		Verb: "volume", Effect: op.Write, Public: true,
		Summary: "Print or set the volume",
		Help:    "Without LEVEL the volume is printed. A mute stays as it is.",
		Examples: []op.Example{
			{Args: "50", Does: "set the output to 50%"},
			{Args: "+5", Does: "raise it by 5 points"},
			{Args: "-10 --input", Does: "lower the microphone by 10 points"},
			{Args: "30 --app Firefox", Does: "set what Firefox plays to 30%"},
		},
		Params: func(p *volumeParams) []op.Param {
			return append([]op.Param{
				op.OptionalArg("level", &p.Level, "The level from 0 to 100, or a step such as +5 or -10"),
			}, p.params(on)...)
		},
		Run: func(ctx context.Context, s sound, p volumeParams) (Volume, error) {
			k, err := p.knob(ctx, s)
			if err != nil {
				return Volume{}, err
			}
			return changeVolume(ctx, k, p.Level)
		},
		View: Volume.view,
	})
}

func changeVolume(ctx context.Context, k knob, level *op.Level) (Volume, error) {
	if level == nil {
		return k.read(ctx)
	}
	change := k.set
	if level.Relative {
		change = k.adjust
	}
	percent, err := change(ctx, level.Percent)
	if err != nil {
		return Volume{}, err
	}
	now, err := k.read(ctx)
	return volumeOf(percent, now.Muted), err
}

// Mute is whether the sound is muted.
type Mute struct {
	Muted bool `json:"muted"`
}

func (m Mute) view() op.Document {
	if m.Muted {
		return op.Answer(op.Text("muted").In(op.Warn))
	}
	return op.Answer(op.Text("unmuted"))
}

type muteParams struct {
	target

	State *op.Switch
}

func mute(on op.Service[sound]) op.Operation {
	return op.New(on, op.Spec[sound, muteParams, Mute]{
		Verb: "mute", Effect: op.Write, Public: true,
		Summary: "Print or set the mute",
		Help:    "Without STATE the mute is printed.",
		Examples: []op.Example{
			{Args: "toggle", Does: "mute the output, or unmute it"},
			{Args: "on --input", Does: "mute the microphone"},
		},
		Params: func(p *muteParams) []op.Param {
			return append([]op.Param{
				op.OptionalArg("state", &p.State, "Mute, unmute, or switch between the two"),
			}, p.params(on)...)
		},
		Run: func(ctx context.Context, s sound, p muteParams) (Mute, error) {
			k, err := p.knob(ctx, s)
			if err != nil {
				return Mute{}, err
			}
			return changeMute(ctx, k, p.State)
		},
		View: Mute.view,
	})
}

func changeMute(ctx context.Context, k knob, state *op.Switch) (Mute, error) {
	switch {
	case state == nil:
		now, err := k.read(ctx)
		return Mute{Muted: now.Muted}, err
	case *state == op.Toggle:
		muted, err := k.toggle(ctx)
		return Mute{Muted: muted}, err
	default:
		muted := *state == op.On
		return Mute{Muted: muted}, k.mute(ctx, muted)
	}
}
