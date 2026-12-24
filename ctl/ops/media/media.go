// Package media is the operations on the media players: what they play, and
// how.
package media

import (
	"context"
	"iter"
	"slices"
	"strconv"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/distinct"
	"github.com/stubbedev/lys/ctl/ops/internal/switched"
	"github.com/stubbedev/lys/desktop/service/mpris"
)

// Noun is `lysctl media`.
func Noun(c *dial.Connections) op.Noun { return noun(onMedia1(c)) }

func noun(on op.Service[media]) op.Noun {
	on = op.Within(on, func(m media, limits op.Limits) media { return limited{media: m, limits: limits} })
	return op.Noun{
		Name:    "media",
		Area:    op.Media,
		Summary: locale.Key("media-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{
				list(on), status(on),
				control(on, "play", locale.Key("media-play"), media.Play),
				control(on, "pause", locale.Key("media-pause"), media.Pause),
				control(on, "toggle", locale.Key("media-toggle"), media.PlayPause),
				control(on, "stop", locale.Key("media-stop"), media.Stop),
				control(on, "next", locale.Key("media-next"), media.Next),
				control(on, "previous", locale.Key("media-previous"), media.Previous),
				position(on), shuffle(on), loop(on), use(on), words(on), watch(on),
			}
		},
	}
}

func list(on op.Service[media]) op.Operation {
	return op.New(on, op.Spec[media, op.None, []Player]{
		Verb: "list", Effect: op.Read, Public: true,
		Summary: locale.Key("media-list"),
		Run: func(ctx context.Context, m media, _ op.None) ([]Player, error) {
			players, err := m.Players(ctx)
			if err != nil {
				return nil, err
			}
			listed := make([]Player, len(players.All))
			for i, state := range players.All {
				listed[i] = playerOf(state, players)
			}
			return listed, nil
		},
		View: playerFields.Table(locale.Key("media-list-empty"), Player.isActive),
	})
}

func status(on op.Service[media]) op.Operation {
	return op.New(on, op.Spec[media, chosen, Player]{
		Verb: "status", Effect: op.Read, Public: true,
		Summary: locale.Key("media-status"),
		Params:  func(p *chosen) []op.Param { return []op.Param{p.param(on)} },
		Run:     func(ctx context.Context, m media, p chosen) (Player, error) { return p.player(ctx, m) },
		View: append(slices.Clip(playerFields),
			op.Field[Player]{Label: "media-label-album", Value: func(p Player) op.Value { return op.Text(p.Album) }},
			op.Field[Player]{Label: "media-label-length", Value: func(p Player) op.Value { return op.If(p.Length > 0, op.Duration(p.Length)) }},
			op.Field[Player]{Label: "media-label-loop", Value: func(p Player) op.Value { return op.Text(p.Loop.String()) }},
			op.Field[Player]{Label: "media-label-shuffle", Value: func(p Player) op.Value { return op.Text(p.Shuffle.String()) }},
			op.Field[Player]{Label: "ctl-label-volume", Value: func(p Player) op.Value { return op.Percent(p.Volume) }},
		).Record,
	})
}

func control(on op.Service[media], verb string, summary locale.Text, do func(media, context.Context, string) error) op.Operation {
	return op.New(on, op.Spec[media, chosen, op.None]{
		Verb: verb, Effect: op.Write, Public: true,
		Summary: summary,
		Params:  func(p *chosen) []op.Param { return []op.Param{p.param(on)} },
		Run: func(ctx context.Context, m media, p chosen) (op.None, error) {
			id, err := p.id(ctx, m)
			if err != nil {
				return op.None{}, err
			}
			return op.None{}, do(m, ctx, id)
		},
		View: op.Done,
	})
}

// Position is how far into its track a player is.
type Position struct {
	PositionSeconds float64 `json:"position_seconds"`
	LengthSeconds   float64 `json:"length_seconds,omitzero"`

	position, length time.Duration
}

func (p Position) view() op.Document {
	return op.Answer(op.Duration(p.position), op.If(p.length > 0, op.Duration(p.length).In(op.Muted)))
}

// place is a moment of a track, or a step from the current one.
type place struct {
	at   time.Duration
	step bool
}

// UnmarshalText reads "90" and "1m30s" as a moment, and either with a sign
// as a step.
func (p *place) UnmarshalText(text []byte) error {
	s := string(text)
	at, err := time.ParseDuration(s)
	if err != nil {
		at, err = time.ParseDuration(s + "s")
	}
	if err != nil {
		return locale.Fail("media-error-not-position", locale.Str("value", strconv.Quote(s)))
	}
	*p = place{at: at, step: s[0] == '+' || s[0] == '-'}
	return nil
}

// from is where the place is for a player at now in a track of that
// length, 0 for one it does not tell. A step ends with the track.
func (p place) from(now, length time.Duration) time.Duration {
	if !p.step {
		return p.at
	}
	at := max(now+p.at, 0)
	if length > 0 {
		at = min(at, length)
	}
	return at
}

type positionParams struct {
	chosen

	Place *place
}

func position(on op.Service[media]) op.Operation {
	return op.New(on, op.Spec[media, positionParams, Position]{
		Verb: "position", Effect: op.Write, Public: true,
		Summary: locale.Key("media-position"),
		Help:    locale.Key("media-position-help"),
		Examples: []op.Example{
			{Args: "1m30s", Does: locale.Key("media-position-example-1")},
			{Args: "+10", Does: locale.Key("media-position-example-2")},
			{Args: "-10", Does: locale.Key("media-position-example-3")},
		},
		Params: func(p *positionParams) []op.Param {
			return []op.Param{
				op.OptionalArg("position", &p.Place, locale.Key("media-position-position")),
				p.param(on),
			}
		},
		Run:  changePosition,
		View: Position.view,
	})
}

func changePosition(ctx context.Context, m media, p positionParams) (Position, error) {
	player, err := p.player(ctx, m)
	if err != nil {
		return Position{}, err
	}
	var at time.Duration
	if p.Place == nil || p.Place.step {
		if at, err = m.Position(ctx, player.ID); err != nil {
			return Position{}, err
		}
	}
	if p.Place != nil {
		at = p.Place.from(at, player.Length)
		if err := m.SetPosition(ctx, player.ID, at); err != nil {
			return Position{}, err
		}
	}
	return Position{PositionSeconds: at.Seconds(), LengthSeconds: player.LengthSeconds, position: at, length: player.Length}, nil
}

// Shuffle is whether a player plays its tracks in a random order.
type Shuffle struct {
	On bool `json:"shuffle"`
}

func (s Shuffle) view() op.Document { return op.Answer(switched.Value(s.On)) }

type shuffleParams struct {
	chosen

	State *op.Switch
}

func shuffle(on op.Service[media]) op.Operation {
	return op.New(on, op.Spec[media, shuffleParams, Shuffle]{
		Verb: "shuffle", Effect: op.Write, Public: true,
		Summary:  locale.Key("media-shuffle"),
		Help:     locale.Key("media-shuffle-help"),
		Examples: []op.Example{{Args: "toggle", Does: locale.Key("media-shuffle-example-1")}},
		Params: func(p *shuffleParams) []op.Param {
			return []op.Param{switched.Param(&p.State, locale.Key("media-shuffle-state")), p.param(on)}
		},
		Run:  changeShuffle,
		View: Shuffle.view,
	})
}

func changeShuffle(ctx context.Context, m media, p shuffleParams) (Shuffle, error) {
	player, err := p.player(ctx, m)
	if err != nil {
		return Shuffle{}, err
	}
	if p.State != nil && *p.State != op.Toggle {
		on := *p.State == op.On
		return Shuffle{On: on}, m.SetShuffle(ctx, player.ID, on)
	}
	if p.State != nil {
		if err := m.ToggleShuffle(ctx, player.ID); err != nil {
			return Shuffle{}, err
		}
		if player, err = (chosen{player.ID}).player(ctx, m); err != nil {
			return Shuffle{}, err
		}
	}
	if player.Shuffle == mpris.ShuffleUnsupported {
		return Shuffle{}, locale.Fail("media-error-no-shuffle", locale.Str("player", player.Identity))
	}
	return Shuffle{On: player.Shuffle == mpris.ShuffleOn}, nil
}

// Loop is what a player repeats.
type Loop struct {
	Mode mpris.LoopMode `json:"loop"`
}

func (l Loop) view() op.Document { return op.Answer(op.Text(l.Mode.String())) }

type loopParams struct {
	chosen

	Mode *mpris.LoopMode
}

func loop(on op.Service[media]) op.Operation {
	return op.New(on, op.Spec[media, loopParams, Loop]{
		Verb: "loop", Effect: op.Write, Public: true,
		Summary:  locale.Key("media-loop"),
		Help:     locale.Key("media-loop-help"),
		Examples: []op.Example{{Args: "track", Does: locale.Key("media-loop-example-1")}},
		Params: func(p *loopParams) []op.Param {
			return []op.Param{op.OptionalArg("mode", &p.Mode, locale.Key("media-loop-mode")), p.param(on)}
		},
		Run:  changeLoop,
		View: Loop.view,
	})
}

func changeLoop(ctx context.Context, m media, p loopParams) (Loop, error) {
	player, err := p.player(ctx, m)
	if err != nil {
		return Loop{}, err
	}
	if p.Mode != nil {
		return Loop{Mode: *p.Mode}, m.SetLoop(ctx, player.ID, *p.Mode)
	}
	if player.Loop == mpris.LoopUnsupported {
		return Loop{}, locale.Fail("media-error-no-loop", locale.Str("player", player.Identity))
	}
	return Loop{Mode: player.Loop}, nil
}

type useParams struct{ Player string }

func use(on op.Service[media]) op.Operation {
	return op.New(on, op.Spec[media, useParams, Player]{
		Verb: "use", Effect: op.Write, Public: true,
		Summary:  locale.Key("media-use"),
		Help:     locale.Key("media-use-help"),
		Examples: []op.Example{{Args: "Spotify", Does: locale.Key("media-use-example-1")}},
		Params: func(p *useParams) []op.Param {
			return []op.Param{op.Arg("player", &p.Player, locale.Key("media-use-player")).Completing(completing(on))}
		},
		Run: func(ctx context.Context, m media, p useParams) (Player, error) {
			player, err := chosen{p.Player}.player(ctx, m)
			if err != nil {
				return Player{}, err
			}
			player.Active = true
			return player, m.SetActivePlayer(ctx, player.ID)
		},
		View: func(p Player) op.Document { return op.Answer(op.Text(p.Identity).In(op.Active)) },
	})
}

func watch(on op.Service[media]) op.Operation {
	return op.Watch(on, op.WatchSpec[media, chosen, Now]{
		Verb:    "watch",
		Summary: locale.Key("media-watch"),
		Help:    locale.Key("media-watch-help"),
		Params:  func(p *chosen) []op.Param { return []op.Param{p.param(on)} },
		Run:     follow,
		View:    Now.view,
	})
}

func follow(ctx context.Context, m media, p chosen) iter.Seq2[Now, error] {
	nows := func(yield func(Now, error) bool) {
		for players, err := range m.Follow(ctx) {
			var now Now
			if err == nil {
				now, err = p.now(players)
			}
			if !yield(now, err) {
				return
			}
		}
	}
	return distinct.Of(nows, func(now Now) Now { return now })
}
