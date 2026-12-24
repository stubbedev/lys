package media

import (
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/desktop/service/mpris"
)

// Player is a media player and what it plays.
type Player struct {
	mpris.PlayerState

	LengthSeconds float64 `json:"length_seconds,omitzero"`
	Active        bool    `json:"active"`
}

func playerOf(state mpris.PlayerState, players mpris.Players) Player {
	return Player{PlayerState: state, LengthSeconds: state.Length.Seconds(), Active: state.ID == players.Active}
}

func (p Player) isActive() bool { return p.Active }

func (p Player) state() op.Value {
	tone := op.Muted
	if p.State == mpris.StatePlaying {
		tone = op.Good
	}
	return op.Text(p.State.String()).In(tone)
}

var playerFields = op.Fields[Player]{
	{Label: "media-label-player", Value: func(p Player) op.Value { return op.Text(p.Identity) }},
	{Label: "ctl-label-state", Value: Player.state},
	{Label: "ctl-label-title", Value: func(p Player) op.Value { return op.Text(p.Title) }},
	{Label: "media-label-artist", Value: func(p Player) op.Value { return op.Text(p.Artist) }},
	{Label: "ctl-label-id", Value: func(p Player) op.Value { return op.Text(p.ID).In(op.Muted) }},
}

func called(p mpris.PlayerState, name string) bool {
	return p.ID == name || strings.EqualFold(p.Identity, name)
}

// one is the player that name means, the active one for "".
func one(players mpris.Players, name string) (Player, error) {
	var state mpris.PlayerState
	var err error
	if name == "" {
		state, err = players.Named(name)
	} else {
		state, err = named.One(named.Kind{NoneCalled: "media-error-no-player", SeveralCalled: "media-error-several-players"}, players.All, name, called)
	}
	return playerOf(state, players), err
}

// chosen is the player that an operation is on, nobody for the active one.
type chosen struct{ Name string }

func (c *chosen) param(on op.Service[media]) op.Param {
	return op.Flag("player", &c.Name, locale.Key("media-param-player")).
		Short('p').Completing(completing(on))
}

func completing(on op.Service[media]) func(context.Context) ([]op.Candidate, error) {
	return named.Completing(on, func(ctx context.Context, m media) ([]mpris.PlayerState, error) {
		players, err := m.Players(ctx)
		return players.All, err
	}, func(p mpris.PlayerState) op.Candidate {
		return op.Candidate{Value: p.ID, Help: locale.Verbatim(p.Identity)}
	})
}

func (c chosen) player(ctx context.Context, m media) (Player, error) {
	players, err := m.Players(ctx)
	if err != nil {
		return Player{}, err
	}
	return one(players, c.Name)
}

// id is what the service knows the player by. The active one needs no
// question.
func (c chosen) id(ctx context.Context, m media) (string, error) {
	if c.Name == "" {
		return "", nil
	}
	player, err := c.player(ctx, m)
	return player.ID, err
}

// Now is what plays. There is no player while none is active, or while the
// one that was asked for is not there.
type Now struct {
	Player *Player `json:"player"`
}

func (n Now) view() op.Document {
	if n.Player == nil {
		return op.Answer(op.Message(locale.Key("media-no-player")).In(op.Muted))
	}
	return op.Answer(n.Player.state(), op.Text(n.Player.Identity), op.Text(n.Player.Title), op.Text(n.Player.Artist))
}

// now leaves the length out: that of a live stream grows all the time.
func (c chosen) now(players mpris.Players) (Now, error) {
	missing := players.Active == ""
	if c.Name != "" {
		missing = !slices.ContainsFunc(players.All, func(p mpris.PlayerState) bool { return called(p, c.Name) })
	}
	if missing {
		return Now{}, nil
	}
	player, err := one(players, c.Name)
	if err != nil {
		return Now{}, err
	}
	player.Length, player.LengthSeconds = 0, 0
	return Now{Player: &player}, nil
}
