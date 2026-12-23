package groups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/lyrics"
)

type fakeMedia struct {
	players mpris.Players
	fails   error
	calls   []string
}

func (f *fakeMedia) record(call string, args ...any) error {
	f.calls = append(f.calls, call+" "+fmt.Sprint(args...))
	return f.fails
}

func (f *fakeMedia) Players(context.Context) (mpris.Players, error) { return f.players, f.fails }

func (f *fakeMedia) SetActivePlayer(_ context.Context, player string) error {
	return f.record("SetActivePlayer", player)
}

func (f *fakeMedia) PlayPause(_ context.Context, player string) error {
	return f.record("PlayPause", player)
}

func (f *fakeMedia) Play(_ context.Context, player string) error { return f.record("Play", player) }

func (f *fakeMedia) Pause(_ context.Context, player string) error { return f.record("Pause", player) }

func (f *fakeMedia) Stop(_ context.Context, player string) error { return f.record("Stop", player) }

func (f *fakeMedia) Next(_ context.Context, player string) error { return f.record("Next", player) }

func (f *fakeMedia) Previous(_ context.Context, player string) error {
	return f.record("Previous", player)
}

func (f *fakeMedia) SetPosition(_ context.Context, player string, position time.Duration) error {
	return f.record("SetPosition", player, " ", position)
}

func (f *fakeMedia) SetShuffle(_ context.Context, player string, on bool) error {
	return f.record("SetShuffle", player, " ", on)
}

func (f *fakeMedia) ToggleShuffle(_ context.Context, player string) error {
	return f.record("ToggleShuffle", player)
}

func (f *fakeMedia) SetLoop(_ context.Context, player string, mode mpris.LoopMode) error {
	return f.record("SetLoop", player, " ", mode)
}

func TestMediaToolsCallThePlayerTheyName(t *testing.T) {
	for _, tc := range []struct{ tool, args, want string }{
		{"media.play", `{"player":"mpv"}`, "Play mpv"},
		{"media.pause", `{"player":"mpv"}`, "Pause mpv"},
		{"media.play_pause", `{"player":"mpv"}`, "PlayPause mpv"},
		{"media.stop", `{"player":"mpv"}`, "Stop mpv"},
		{"media.next", `{}`, "Next "},
		{"media.previous", `{"player":"mpv"}`, "Previous mpv"},
		{"media.active", `{"player":"mpv"}`, "SetActivePlayer mpv"},
		{"media.seek", `{"player":"mpv","position_ms":1500}`, "SetPosition mpv 1.5s"},
		{"media.seek", `{"position_ms":0}`, "SetPosition  0s"},
		{"media.shuffle", `{"player":"mpv","state":"on"}`, "SetShuffle mpv true"},
		{"media.shuffle", `{"player":"mpv","state":"off"}`, "SetShuffle mpv false"},
		{"media.shuffle", `{"player":"mpv","state":"toggle"}`, "ToggleShuffle mpv"},
		{"media.loop", `{"player":"mpv","mode":"playlist"}`, "SetLoop mpv playlist"},
	} {
		media := &fakeMedia{}
		if _, err := callTool(t, NewMediaGroup(media, nil), mcp.DefaultSettings(), nil, tc.tool, tc.args); err != nil {
			t.Errorf("%s %s: %v", tc.tool, tc.args, err)
		}
		if !slices.Equal(media.calls, []string{tc.want}) {
			t.Errorf("%s %s called %q, want %q", tc.tool, tc.args, media.calls, tc.want)
		}
		media = &fakeMedia{fails: dbusx.ErrUnavailable}
		if _, err := callTool(t, NewMediaGroup(media, nil), mcp.DefaultSettings(), nil, tc.tool, tc.args); !errors.Is(err, dbusx.ErrUnavailable) {
			t.Errorf("%s of a player that cannot = %v, want ErrUnavailable", tc.tool, err)
		}
	}
}

func TestMalformedMediaArgumentsReachNoPlayer(t *testing.T) {
	media := &fakeMedia{}
	for _, tc := range []struct{ tool, args, want string }{
		{"media.seek", `{}`, "position_ms is required"},
		{"media.shuffle", `{}`, "want on, off or toggle"},
		{"media.shuffle", `{"state":"maybe"}`, `"maybe"`},
		{"media.loop", `{}`, "mode is required"},
		{"media.loop", `{"mode":"twice"}`, "none, track, playlist"},
	} {
		if _, err := callTool(t, NewMediaGroup(media, nil), mcp.DefaultSettings(), nil, tc.tool, tc.args); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %s = %v, want an error with %q", tc.tool, tc.args, err, tc.want)
		}
	}
	if len(media.calls) != 0 {
		t.Errorf("they called %q", media.calls)
	}
}

type fakeLyrics struct{ asked lyrics.Track }

func (f *fakeLyrics) Lyrics(_ context.Context, track lyrics.Track) (string, error) {
	f.asked = track
	return "la la", nil
}

func TestMediaToolsReadThePlayers(t *testing.T) {
	song := mpris.PlayerState{ID: "mpv", Identity: "mpv", State: mpris.StatePlaying, Title: "Song", Artist: "Band", Album: "Record", Length: 90 * time.Second, Loop: mpris.LoopTrack, Volume: 40}
	media := &fakeMedia{players: mpris.Players{All: []mpris.PlayerState{{ID: "vlc"}, song}, Active: "mpv"}}
	words := &fakeLyrics{}
	g := NewMediaGroup(media, words)
	const row = `{"id":"mpv","identity":"mpv","desktop_entry":"","state":"playing","title":"Song","artist":"Band","album":"Record","art_url":"",` +
		`"loop":"track","shuffle":"","volume":40,"can_seek":false,"can_go_next":false,"can_go_previous":false,"length_ms":90000}`
	for _, tc := range []struct{ tool, args, want string }{
		{"media.now_playing", `{}`, row},
		{"media.now_playing", `{"player":"mpv"}`, row},
		{"media.active", `{}`, `{"active":"mpv"}`},
	} {
		res, err := callTool(t, g, mcp.DefaultSettings(), nil, tc.tool, tc.args)
		if err != nil {
			t.Fatalf("%s: %v", tc.tool, err)
		}
		if got, err := json.Marshal(res.Data); err != nil || string(got) != tc.want {
			t.Errorf("%s %s = %s, %v\nwant %s", tc.tool, tc.args, got, err, tc.want)
		}
	}
	res, err := callTool(t, g, mcp.DefaultSettings(), nil, "media.players", "")
	if rows, ok := res.Data.([]playerRow); err != nil || !ok || len(rows) != 2 || rows[1].ID != "mpv" {
		t.Errorf("media.players = %+v, %v", res.Data, err)
	}
	if res, err := callTool(t, g, mcp.DefaultSettings(), nil, "media.lyrics", ""); err != nil || res.Text != "la la" {
		t.Errorf("media.lyrics = %q, %v", res.Text, err)
	}
	if want := (lyrics.Track{Artist: "Band", Title: "Song", Album: "Record", Length: 90 * time.Second}); words.asked != want {
		t.Errorf("the lyrics of %+v were asked for, want %+v", words.asked, want)
	}
	for _, tool := range []string{"media.now_playing", "media.lyrics"} {
		if _, err := callTool(t, g, mcp.DefaultSettings(), nil, tool, `{"player":"ghost"}`); !errors.Is(err, dbusx.ErrNotFound) {
			t.Errorf("%s of no player = %v, want ErrNotFound", tool, err)
		}
	}
	media.players = mpris.Players{}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "media.now_playing", ""); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("what plays with no player = %v, want ErrNotFound", err)
	}
}
