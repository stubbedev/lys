package groups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/lyrics"
)

// MediaService is Media1 as the tools use it; "" is the active player.
type MediaService interface {
	Players(context.Context) (mpris.Players, error)
	SetActivePlayer(ctx context.Context, player string) error
	PlayPause(ctx context.Context, player string) error
	Play(ctx context.Context, player string) error
	Pause(ctx context.Context, player string) error
	Stop(ctx context.Context, player string) error
	Next(ctx context.Context, player string) error
	Previous(ctx context.Context, player string) error
	SetPosition(ctx context.Context, player string, position time.Duration) error
	SetShuffle(ctx context.Context, player string, on bool) error
	ToggleShuffle(ctx context.Context, player string) error
	SetLoop(ctx context.Context, player string, mode mpris.LoopMode) error
}

type LyricsService interface {
	Lyrics(context.Context, lyrics.Track) (string, error)
}

type MediaGroup struct {
	media  MediaService
	lyrics LyricsService
}

func NewMediaGroup(media MediaService, lyrics LyricsService) *MediaGroup {
	return &MediaGroup{media: media, lyrics: lyrics}
}

func (g *MediaGroup) Name() string              { return "media" }
func (g *MediaGroup) Resources() []mcp.Resource { return nil }

type playerRow struct {
	mpris.PlayerState

	// LengthMS is 0 when the player tells none.
	LengthMS int64 `json:"length_ms"`
}

func rowOf(p mpris.PlayerState) playerRow {
	return playerRow{PlayerState: p, LengthMS: p.Length.Milliseconds()}
}

type playerTarget struct {
	Player string `json:"player"`
}

func (t playerTarget) target() string { return t.Player }

func playerSchema(extra map[string]any, required ...string) map[string]any {
	extra["player"] = mcp.Str("Player id; the active player when empty")
	return mcp.Schema(extra, required...)
}

// playerTool is a tool that has do work on a player.
func playerTool[A interface{ target() string }](name, description string, schema map[string]any, do func(ctx context.Context, player string, args A) error) mcp.Tool {
	return mcp.Tool{
		Name: name, Description: description, Effect: mcp.EffectWrite, InputSchema: schema,
		Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
			a, err := decode[A](raw)
			if err != nil {
				return mcp.Result{}, err
			}
			return mcp.Result{Data: map[string]any{"ok": true}}, do(ctx, a.target(), a)
		},
	}
}

func transportTool(name, description string, do func(ctx context.Context, player string) error) mcp.Tool {
	return playerTool(name, description, playerSchema(map[string]any{}), func(ctx context.Context, player string, _ playerTarget) error {
		return do(ctx, player)
	})
}

func (g *MediaGroup) player(ctx context.Context, raw json.RawMessage) (mpris.PlayerState, error) {
	a, err := decode[playerTarget](raw)
	if err != nil {
		return mpris.PlayerState{}, err
	}
	players, err := g.media.Players(ctx)
	if err != nil {
		return mpris.PlayerState{}, err
	}
	return players.Named(a.Player)
}

type seekArgs struct {
	playerTarget

	PositionMS *int64 `json:"position_ms"`
}

func (g *MediaGroup) seek(ctx context.Context, player string, a seekArgs) error {
	if a.PositionMS == nil {
		return errors.New("position_ms is required")
	}
	return g.media.SetPosition(ctx, player, intconv.Duration(*a.PositionMS, time.Millisecond))
}

type shuffleArgs struct {
	playerTarget

	State string `json:"state"`
}

func (g *MediaGroup) shuffle(ctx context.Context, player string, a shuffleArgs) error {
	switch a.State {
	case mpris.ShuffleOn.String():
		return g.media.SetShuffle(ctx, player, true)
	case mpris.ShuffleOff.String():
		return g.media.SetShuffle(ctx, player, false)
	case "toggle":
		return g.media.ToggleShuffle(ctx, player)
	}
	return fmt.Errorf("state is %q, want on, off or toggle", a.State)
}

type loopArgs struct {
	playerTarget

	Mode mpris.LoopMode `json:"mode"`
}

func (g *MediaGroup) loop(ctx context.Context, player string, a loopArgs) error {
	if a.Mode == mpris.LoopUnsupported {
		return errors.New("mode is required")
	}
	return g.media.SetLoop(ctx, player, a.Mode)
}

func (g *MediaGroup) Tools() []mcp.Tool {
	tools := []mcp.Tool{
		{
			Name: "media.players", Description: "List media players with their track and state.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				players, err := g.media.Players(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				rows := make([]playerRow, len(players.All))
				for i, p := range players.All {
					rows[i] = rowOf(p)
				}
				return mcp.Result{Data: rows}, nil
			},
		},
		{
			Name: "media.active", Description: "Read or set the active player.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"player": mcp.Str("Player id; empty reads")}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				a, err := decode[playerTarget](raw)
				if err != nil {
					return mcp.Result{}, err
				}
				if a.Player != "" {
					return mcp.Result{Data: map[string]any{"active": a.Player}}, g.media.SetActivePlayer(ctx, a.Player)
				}
				players, err := g.media.Players(ctx)
				return mcp.Result{Data: map[string]any{"active": players.Active}}, err
			},
		},
		{
			Name: "media.now_playing", Description: "Read the active or named player's track and state.",
			Effect:      mcp.EffectRead,
			InputSchema: playerSchema(map[string]any{}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				p, err := g.player(ctx, raw)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: rowOf(p)}, nil
			},
		},
		transportTool("media.play_pause", "Toggle play/pause.", g.media.PlayPause),
		transportTool("media.play", "Start or resume playback; a playing player keeps playing.", g.media.Play),
		transportTool("media.pause", "Pause playback; a paused player stays paused.", g.media.Pause),
		transportTool("media.stop", "Stop playback.", g.media.Stop),
		transportTool("media.next", "Skip to the next track.", g.media.Next),
		transportTool("media.previous", "Skip to the previous track.", g.media.Previous),
		playerTool("media.seek", "Seek the current track to a position in milliseconds.",
			playerSchema(map[string]any{"position_ms": mcp.Int("Position in milliseconds from the start")}, "position_ms"), g.seek),
		playerTool("media.shuffle", "Set shuffle on, off or toggle.",
			playerSchema(map[string]any{"state": mcp.Str("on, off or toggle")}, "state"), g.shuffle),
		playerTool("media.loop", "Set loop mode none, track or playlist.",
			playerSchema(map[string]any{"mode": mcp.Str("none, track or playlist")}, "mode"), g.loop),
	}
	if g.lyrics != nil {
		tools = append(tools, mcp.Tool{
			Name: "media.lyrics", Description: "Look up lyrics for the playing track from LRCLIB.",
			Effect:      mcp.EffectRead,
			InputSchema: playerSchema(map[string]any{}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				p, err := g.player(ctx, raw)
				if err != nil {
					return mcp.Result{}, err
				}
				text, err := g.lyrics.Lyrics(ctx, lyrics.Track{Artist: p.Artist, Title: p.Title, Album: p.Album, Length: p.Length})
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Text: text, MimeType: "text/plain"}, nil
			},
		})
	}
	return tools
}
