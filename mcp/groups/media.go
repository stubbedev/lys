package groups

import (
	"context"
	"encoding/json"
	"maps"
	"strconv"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mcp"
)

const (
	mediaDaemonName = "dev.stubbe.lys.Media1"
	mediaDaemonPath = dbus.ObjectPath("/dev/stubbe/lys/Media")
)

type MediaPlayerRow struct {
	ID       string `json:"id"`
	Identity string `json:"identity"`
	State    string `json:"state"`
}

type MediaService interface {
	ListPlayers(context.Context) ([]MediaPlayerRow, error)
	GetActivePlayer(context.Context) (string, error)
	SetActivePlayer(context.Context, string) error
	GetPlayerInfo(context.Context, string) (map[string]string, error)
	PlayPause(context.Context, string) error
	Play(context.Context, string) error
	Pause(context.Context, string) error
	Stop(context.Context, string) error
	Next(context.Context, string) error
	Previous(context.Context, string) error
	Seek(context.Context, string, int64) error
	SetShuffle(context.Context, string, string) error
	SetLoopStatus(context.Context, string, string) error
}

type LyricsService interface {
	Lyrics(context.Context, string, string, string, int64) (string, error)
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

func (g *MediaGroup) Tools() []mcp.Tool {
	playerSchema := func(extra map[string]any, req ...string) map[string]any {
		props := map[string]any{"player": mcp.Str("Player bus name; active when empty")}
		maps.Copy(props, extra)
		return mcp.Schema(props, req...)
	}
	playerCall := func(name, desc string, extra map[string]any, fn func(ctx context.Context, player string, raw json.RawMessage) error) mcp.Tool {
		return mcp.Tool{
			Name: name, Description: desc, Effect: mcp.EffectWrite, InputSchema: playerSchema(extra),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Player string `json:"player"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := fn(ctx, a.Player, raw); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"ok": true, "player": a.Player}}, nil
			},
		}
	}
	_ = playerCall
	tools := []mcp.Tool{
		{
			Name: "media.players", Description: "List media players.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				rows, err := g.media.ListPlayers(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: rows}, nil
			},
		},
		{
			Name: "media.active", Description: "Read or set the active player.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"player": mcp.Str("Player bus name; empty reads")}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Player string `json:"player"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.Player != "" {
					if err := g.media.SetActivePlayer(ctx, a.Player); err != nil {
						return mcp.Result{}, err
					}
					return mcp.Result{Data: map[string]any{"active": a.Player}}, nil
				}
				active, err := g.media.GetActivePlayer(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"active": active}}, nil
			},
		},
		{
			Name: "media.now_playing", Description: "Read the active or named player's track and state.",
			Effect:      mcp.EffectRead,
			InputSchema: playerSchema(nil),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Player string `json:"player"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				info, err := g.media.GetPlayerInfo(ctx, a.Player)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: info}, nil
			},
		},
		{
			Name: "media.play_pause", Description: "Toggle play/pause.",
			Effect:      mcp.EffectWrite,
			InputSchema: playerSchema(nil),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Player string `json:"player"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"ok": true}}, g.media.PlayPause(ctx, a.Player)
			},
		},
		{
			Name: "media.play", Description: "Start or resume playback; a playing player keeps playing.",
			Effect:      mcp.EffectWrite,
			InputSchema: playerSchema(nil),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Player string `json:"player"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"ok": true}}, g.media.Play(ctx, a.Player)
			},
		},
		{
			Name: "media.pause", Description: "Pause playback; a paused player stays paused.",
			Effect:      mcp.EffectWrite,
			InputSchema: playerSchema(nil),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Player string `json:"player"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"ok": true}}, g.media.Pause(ctx, a.Player)
			},
		},
		{
			Name: "media.stop", Description: "Stop playback.",
			Effect:      mcp.EffectWrite,
			InputSchema: playerSchema(nil),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Player string `json:"player"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"ok": true}}, g.media.Stop(ctx, a.Player)
			},
		},
		{
			Name: "media.next", Description: "Skip to the next track.",
			Effect:      mcp.EffectWrite,
			InputSchema: playerSchema(nil),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Player string `json:"player"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"ok": true}}, g.media.Next(ctx, a.Player)
			},
		},
		{
			Name: "media.previous", Description: "Skip to the previous track.",
			Effect:      mcp.EffectWrite,
			InputSchema: playerSchema(nil),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Player string `json:"player"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"ok": true}}, g.media.Previous(ctx, a.Player)
			},
		},
		{
			Name: "media.seek", Description: "Seek the current track to a position in microseconds.",
			Effect:      mcp.EffectWrite,
			InputSchema: playerSchema(map[string]any{"position_us": mcp.Int("Position in microseconds")}, "position_us"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Player     string `json:"player"`
					PositionUS int64  `json:"position_us"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"ok": true}}, g.media.Seek(ctx, a.Player, a.PositionUS)
			},
		},
		{
			Name: "media.shuffle", Description: "Set shuffle on, off or toggle.",
			Effect:      mcp.EffectWrite,
			InputSchema: playerSchema(map[string]any{"state": mcp.Str("on, off or toggle")}, "state"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Player string `json:"player"`
					State  string `json:"state"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"ok": true}}, g.media.SetShuffle(ctx, a.Player, a.State)
			},
		},
		{
			Name: "media.loop", Description: "Set loop mode none, track or playlist.",
			Effect:      mcp.EffectWrite,
			InputSchema: playerSchema(map[string]any{"mode": mcp.Str("none, track or playlist")}, "mode"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Player string `json:"player"`
					Mode   string `json:"mode"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"ok": true}}, g.media.SetLoopStatus(ctx, a.Player, a.Mode)
			},
		},
	}
	if g.lyrics != nil {
		tools = append(tools, mcp.Tool{
			Name: "media.lyrics", Description: "Look up lyrics for the playing track from LRCLIB.",
			Effect:      mcp.EffectRead,
			InputSchema: playerSchema(nil),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Player string `json:"player"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				info, err := g.media.GetPlayerInfo(ctx, a.Player)
				if err != nil {
					return mcp.Result{}, err
				}
				var length int64
				if rawLen, ok := info["length_us"]; ok {
					length, _ = strconv.ParseInt(rawLen, 10, 64)
				}
				text, err := g.lyrics.Lyrics(ctx, info["artist"], info["title"], info["album"], length)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Text: text, MimeType: "text/plain"}, nil
			},
		})
	}
	return tools
}

type RealMedia struct {
	conn *dbus.Conn
}

func NewRealMedia(conn *dbus.Conn) *RealMedia { return &RealMedia{conn: conn} }

func (r *RealMedia) call(ctx context.Context, method string, out any, args ...any) error {
	call := r.conn.Object(mediaDaemonName, mediaDaemonPath).CallWithContext(ctx, mediaDaemonName+"."+method, 0, args...)
	if call.Err != nil {
		return call.Err
	}
	if out != nil {
		return call.Store(out)
	}
	return nil
}

func (r *RealMedia) ListPlayers(ctx context.Context) ([]MediaPlayerRow, error) {
	var rows []struct {
		ID       string
		Identity string
		State    string
	}
	if err := r.call(ctx, "ListPlayers", &rows); err != nil {
		return nil, err
	}
	out := make([]MediaPlayerRow, len(rows))
	for i, row := range rows {
		out[i] = MediaPlayerRow{ID: row.ID, Identity: row.Identity, State: row.State}
	}
	return out, nil
}

func (r *RealMedia) GetActivePlayer(ctx context.Context) (string, error) {
	var s string
	return s, r.call(ctx, "GetActivePlayer", &s)
}

func (r *RealMedia) SetActivePlayer(ctx context.Context, player string) error {
	return r.call(ctx, "SetActivePlayer", nil, player)
}

func (r *RealMedia) GetPlayerInfo(ctx context.Context, player string) (map[string]string, error) {
	var info map[string]string
	return info, r.call(ctx, "GetPlayerInfo", &info, player)
}

func (r *RealMedia) PlayPause(ctx context.Context, player string) error {
	return r.call(ctx, "PlayPause", nil, player)
}

func (r *RealMedia) Play(ctx context.Context, player string) error {
	return r.call(ctx, "Play", nil, player)
}

func (r *RealMedia) Pause(ctx context.Context, player string) error {
	return r.call(ctx, "Pause", nil, player)
}

func (r *RealMedia) Stop(ctx context.Context, player string) error {
	return r.call(ctx, "Stop", nil, player)
}

func (r *RealMedia) Next(ctx context.Context, player string) error {
	return r.call(ctx, "Next", nil, player)
}

func (r *RealMedia) Previous(ctx context.Context, player string) error {
	return r.call(ctx, "Previous", nil, player)
}

func (r *RealMedia) Seek(ctx context.Context, player string, positionUS int64) error {
	return r.call(ctx, "Seek", nil, player, positionUS)
}

func (r *RealMedia) SetShuffle(ctx context.Context, player, state string) error {
	return r.call(ctx, "SetShuffle", nil, player, state)
}

func (r *RealMedia) SetLoopStatus(ctx context.Context, player, mode string) error {
	return r.call(ctx, "SetLoopStatus", nil, player, mode)
}
