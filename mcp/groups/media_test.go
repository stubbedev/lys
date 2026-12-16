package groups

import (
	"context"
	"slices"
	"testing"

	"github.com/stubbedev/lys/mcp"
)

type fakeTransport struct {
	MediaService
	calls []string
}

func (f *fakeTransport) record(call, player string) error {
	f.calls = append(f.calls, call+" "+player)
	return nil
}

func (f *fakeTransport) PlayPause(_ context.Context, player string) error {
	return f.record("PlayPause", player)
}

func (f *fakeTransport) Play(_ context.Context, player string) error {
	return f.record("Play", player)
}

func (f *fakeTransport) Pause(_ context.Context, player string) error {
	return f.record("Pause", player)
}

func TestMediaPlayAndPauseSetTheStateInsteadOfToggling(t *testing.T) {
	media := &fakeTransport{}
	g := NewMediaGroup(media, nil)
	for _, name := range []string{"media.play", "media.pause", "media.play_pause"} {
		if _, err := callTool(t, g, mcp.DefaultSettings(), nil, name, `{"player":"mpv"}`); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	want := []string{"Play mpv", "Pause mpv", "PlayPause mpv"}
	if !slices.Equal(media.calls, want) {
		t.Fatalf("calls = %v, want %v", media.calls, want)
	}
}
