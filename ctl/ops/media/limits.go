package media

import (
	"cmp"
	"context"
	"iter"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/lib/mpris2"
	"github.com/stubbedev/lys/shell/service/lyrics"
)

// limited is the players of the apps within the limits. While the active
// one is not among them, none is active.
type limited struct {
	media  media
	limits op.Limits
}

// appOf is the app of a player: the one it names, or else the one its bus
// name does.
func appOf(p mpris.PlayerState) string {
	name, _, _ := strings.Cut(strings.TrimPrefix(p.ID, mpris2.BusNamePrefix), ".")
	return cmp.Or(p.DesktopEntry, name)
}

func (l limited) within(players mpris.Players) mpris.Players {
	past := func(p mpris.PlayerState) bool { return !l.limits(op.App, appOf(p)) }
	if slices.ContainsFunc(players.All, func(p mpris.PlayerState) bool { return p.ID == players.Active && past(p) }) {
		players.Active = ""
	}
	players.All = slices.DeleteFunc(slices.Clone(players.All), past)
	return players
}

// on runs do on the player by its ID, so that another one that turns active
// meanwhile is left alone.
func (l limited) on(ctx context.Context, id string, do func(context.Context, string) error) error {
	players, err := l.Players(ctx)
	if err != nil {
		return err
	}
	player, err := players.Named(id)
	if err != nil {
		return err
	}
	return do(ctx, player.ID)
}

func (l limited) Players(ctx context.Context) (mpris.Players, error) {
	players, err := l.media.Players(ctx)
	return l.within(players), err
}

func (l limited) Follow(ctx context.Context) iter.Seq2[mpris.Players, error] {
	return func(yield func(mpris.Players, error) bool) {
		for players, err := range l.media.Follow(ctx) {
			if !yield(l.within(players), err) {
				return
			}
		}
	}
}

func (l limited) Play(ctx context.Context, player string) error {
	return l.on(ctx, player, l.media.Play)
}

func (l limited) Pause(ctx context.Context, player string) error {
	return l.on(ctx, player, l.media.Pause)
}

func (l limited) PlayPause(ctx context.Context, player string) error {
	return l.on(ctx, player, l.media.PlayPause)
}

func (l limited) Stop(ctx context.Context, player string) error {
	return l.on(ctx, player, l.media.Stop)
}

func (l limited) Next(ctx context.Context, player string) error {
	return l.on(ctx, player, l.media.Next)
}

func (l limited) Previous(ctx context.Context, player string) error {
	return l.on(ctx, player, l.media.Previous)
}

func (l limited) Position(ctx context.Context, player string) (at time.Duration, err error) {
	err = l.on(ctx, player, func(ctx context.Context, id string) error {
		at, err = l.media.Position(ctx, id)
		return err
	})
	return at, err
}

func (l limited) SetPosition(ctx context.Context, player string, position time.Duration) error {
	return l.on(ctx, player, func(ctx context.Context, id string) error { return l.media.SetPosition(ctx, id, position) })
}

func (l limited) SetShuffle(ctx context.Context, player string, on bool) error {
	return l.on(ctx, player, func(ctx context.Context, id string) error { return l.media.SetShuffle(ctx, id, on) })
}

func (l limited) ToggleShuffle(ctx context.Context, player string) error {
	return l.on(ctx, player, l.media.ToggleShuffle)
}

func (l limited) SetLoop(ctx context.Context, player string, mode mpris.LoopMode) error {
	return l.on(ctx, player, func(ctx context.Context, id string) error { return l.media.SetLoop(ctx, id, mode) })
}

func (l limited) SetActivePlayer(ctx context.Context, player string) error {
	return l.on(ctx, player, l.media.SetActivePlayer)
}

func (l limited) Lyrics(ctx context.Context, track lyrics.Track) (lyrics.Lyrics, error) {
	return l.media.Lyrics(ctx, track)
}
