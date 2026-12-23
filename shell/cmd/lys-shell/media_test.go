package main

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/mpris2"
	"github.com/stubbedev/lys/lib/mpris2/mpristest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/waittest"
)

var withoutShuffle = mpristest.Properties{"Shuffle": nil}

// startPlayer has a player of the name org.mpris.MediaPlayer2.<suffix>
// that cannot go back.
func startPlayer(t *testing.T, suffix, identity, status string, but ...mpristest.Properties) *mpristest.Player {
	t.Helper()
	return mpristest.Start(t, dbustest.SessionConn(t), mpris2.BusNamePrefix+suffix, append([]mpristest.Properties{{
		"Identity": identity, "PlaybackStatus": status, "CanGoPrevious": false,
		"Metadata": mpristest.Metadata(map[string]any{
			"xesam:title":  "Song",
			"xesam:artist": []string{"A", "B"},
			"xesam:album":  "Record",
			"mpris:length": int64(185_000_000),
		}),
	}}, but...)...)
}

func serveMedia(t *testing.T, priority []string) *mpris.Service {
	t.Helper()
	conn := dbustest.SessionConn(t)
	c, err := mpris.New(conn, []string{"*ignored*"}, priority)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	shellbustest.Serve(t, conn, mpris.NewDaemon(c).Export)
	return c
}

func TestMediaCommands(t *testing.T) {
	dbustest.Session(t)
	// vlc is discovered at start; spotify (and the ignored player)
	// appear later, so the list order is deterministic.
	vlc := startPlayer(t, "vlc", "VLC media player", "Paused", withoutShuffle)
	c := serveMedia(t, nil)
	spotify := startPlayer(t, "spotify", "Spotify", "Playing")
	startPlayer(t, "ignored.instance1", "Hidden", "Playing", withoutShuffle)
	waittest.Until(t, func() bool { return len(c.Players()) == 2 && activeName(c) == "org.mpris.MediaPlayer2.spotify" }, "both players listed with spotify active")

	steps := []struct {
		args []string
		want string
	}{
		{[]string{"media", "list"}, "Available media players:\n  1. VLC media player (org.mpris.MediaPlayer2.vlc) [paused]\n  2. Spotify (org.mpris.MediaPlayer2.spotify) [playing]\n"},
		// The first playing player is active (no priority configured).
		{[]string{"media", "active"}, "Active player: Spotify - Song [playing]\n"},
		{[]string{"media", "active", "1"}, "Set active player to: org.mpris.MediaPlayer2.vlc\n"},
		{[]string{"media", "active"}, "Active player: VLC media player - Song [paused]\n"},
		{[]string{"media", "next"}, ""},
		{[]string{"media", "play-pause", "spot"}, ""},
		{[]string{"media", "loop", "track", "2"}, "Loop mode set to track\n"},
		{[]string{"media", "shuffle", "off", "spotify"}, ""},
		{[]string{"media", "shuffle", "toggle", "spotify"}, ""},
		{[]string{"media", "shuffle", "on", "spotify"}, ""},
		{[]string{"media", "info", "spotify"}, "Player: Spotify\nStatus: playing\nTitle: Song\nArtist: A, B\nAlbum: Record\nLength: 03:05\nVolume: 50%\nShuffle: on\nLoop: track\nCapabilities: Seek, Next\n"},
	}
	for _, s := range steps {
		stdout, stderr, code := runCaptured(t, false, s.args...)
		if code != 0 || stdout != s.want {
			t.Errorf("%v: code %d stdout %q stderr %q\nwant %q", s.args, code, stdout, stderr, s.want)
		}
	}
	stdout, stderr, code := runCaptured(t, false, "media", "loop", "none", "+2")
	if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "Error: No player matching '+2'\n") {
		t.Errorf("a signed player number: code %d stdout %q stderr %q, want it refused as no matching player", code, stdout, stderr)
	}
	if got := strings.Join(vlc.Calls(), ","); got != "Next" {
		t.Errorf("vlc calls = %s", got)
	}
	if got := strings.Join(spotify.Calls(), ","); got != "PlayPause,Set LoopStatus Track,Set Shuffle false,Set Shuffle true,Set Shuffle true" {
		t.Errorf("spotify calls = %s", got)
	}
}

func TestMediaPriorityAndHotplug(t *testing.T) {
	dbustest.Session(t)
	startPlayer(t, "vlc", "VLC", "Playing", withoutShuffle)
	c := serveMedia(t, []string{"*firefox*"})
	if got := activeName(c); got != "org.mpris.MediaPlayer2.vlc" {
		t.Fatalf("active = %q", got)
	}
	// A player matching the priority glob takes over when it appears.
	startPlayer(t, "firefox.instance_1_2", "Firefox", "Paused", withoutShuffle)
	waittest.Until(t, func() bool { return activeName(c) == "org.mpris.MediaPlayer2.firefox.instance_1_2" }, "the priority player to take over")
}

func TestMediaStop(t *testing.T) {
	dbustest.Session(t)
	vlc := startPlayer(t, "vlc", "VLC", "Playing", withoutShuffle)
	c := serveMedia(t, nil)
	spotify := startPlayer(t, "spotify", "Spotify", "Paused", withoutShuffle)
	waittest.Until(t, func() bool { return len(c.Players()) == 2 && activeName(c) == "org.mpris.MediaPlayer2.vlc" }, "both players listed with vlc active")

	if stdout, stderr, code := runCaptured(t, false, "media", "stop"); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("media stop: code %d stdout %q stderr %q", code, stdout, stderr)
	}
	want := "Available media players:\n  1. VLC (org.mpris.MediaPlayer2.vlc) [stopped]\n  2. Spotify (org.mpris.MediaPlayer2.spotify) [paused]\n"
	if stdout, stderr, code := runCaptured(t, false, "media", "list"); code != 0 || stdout != want {
		t.Errorf("after media stop: code %d stdout %q stderr %q, want %q", code, stdout, stderr, want)
	}
	if stdout, stderr, code := runCaptured(t, false, "media", "stop", "spot"); code != 0 || stdout != "" || stderr != "" {
		t.Errorf("media stop spot: code %d stdout %q stderr %q", code, stdout, stderr)
	}
	want = "Available media players:\n  1. VLC (org.mpris.MediaPlayer2.vlc) [stopped]\n  2. Spotify (org.mpris.MediaPlayer2.spotify) [stopped]\n"
	if stdout, stderr, code := runCaptured(t, false, "media", "list"); code != 0 || stdout != want {
		t.Errorf("after media stop spot: code %d stdout %q stderr %q, want %q", code, stdout, stderr, want)
	}

	if _, stderr, code := runCaptured(t, false, "media", "stop", "mpv"); code != 1 || stderr != "Error: No player matching 'mpv'\nAvailable players:\n  1. VLC\n  2. Spotify\n" {
		t.Errorf("media stop mpv: code %d stderr %q, want the unknown player named", code, stderr)
	}

	spotify.Set("CanControl", false)
	waittest.Until(t, func() bool {
		for _, p := range c.Players() {
			if p.BusName == "org.mpris.MediaPlayer2.spotify" {
				return p.RefusesControl
			}
		}
		return false
	}, "spotify's CanControl false in the snapshot")
	wantErr := "Error: Failed to stop playback: the player cannot be controlled: org.mpris.MediaPlayer2.spotify\n"
	if stdout, stderr, code := runCaptured(t, false, "media", "stop", "spotify"); code != 1 || stdout != "" || stderr != wantErr {
		t.Errorf("media stop on a player with CanControl false: code %d stdout %q stderr %q, want %q", code, stdout, stderr, wantErr)
	}

	if got := strings.Join(vlc.Calls(), ","); got != "Stop" {
		t.Errorf("vlc calls = %s, want Stop", got)
	}
	if got := strings.Join(spotify.Calls(), ","); got != "Stop" {
		t.Errorf("spotify calls = %s, want one Stop, none after CanControl went false", got)
	}
}

func TestMediaErrors(t *testing.T) {
	dbustest.Session(t)
	if _, stderr, code := runCaptured(t, false, "media", "list"); code != 1 || stderr != "Error: Media service not running. Start lys-shell shell first.\n" {
		t.Errorf("not running: code %d %q", code, stderr)
	}
	c := serveMedia(t, nil)
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"media", "next"}, "Error: Failed to skip to next track: there is no active player\n"},
		{[]string{"media", "play-pause"}, "Error: Failed to toggle play/pause: there is no active player\n"},
		{[]string{"media", "stop"}, "Error: Failed to stop playback: there is no active player\n"},
		{[]string{"media", "next", "1"}, "Error: No media players available\n"},
		{[]string{"media", "stop", "1"}, "Error: No media players available\n"},
		{[]string{"media", "info"}, "Error: there is no active player\n"},
	}
	for _, c := range cases {
		if _, stderr, code := runCaptured(t, false, c.args...); code != 1 || stderr != c.want {
			t.Errorf("%v: code %d %q, want %q", c.args, code, stderr, c.want)
		}
	}
	if stdout, _, _ := runCaptured(t, false, "media", "list"); stdout != "No media players found\n" {
		t.Errorf("empty list: %q", stdout)
	}
	if stdout, _, _ := runCaptured(t, false, "media", "active"); stdout != "No active player set\n" {
		t.Errorf("no active: %q", stdout)
	}

	startPlayer(t, "vlc", "VLC", "Paused", withoutShuffle)
	waittest.Until(t, func() bool { return len(c.Players()) == 1 }, "the one player to be listed")
	cases = []struct {
		args []string
		want string
	}{
		{[]string{"media", "next", "0"}, "Error: Player numbers start at 1\n"},
		{[]string{"media", "next", "5"}, "Error: Player 5 not found (available: 1-1)\n"},
		{[]string{"media", "next", "mpv"}, "Error: No player matching 'mpv'\nAvailable players:\n  1. VLC\n"},
		{[]string{"media", "previous"}, "Error: Failed to go to previous track: org.mpris.MediaPlayer2.vlc cannot go to a previous track\n"},
		{[]string{"media", "shuffle"}, "Error: Failed to set shuffle: org.mpris.MediaPlayer2.vlc cannot shuffle\n"},
	}
	for _, c := range cases {
		_, stderr, code := runCaptured(t, false, c.args...)
		if code != 1 || stderr != c.want {
			t.Errorf("%v: code %d %q, want %q", c.args, code, stderr, c.want)
		}
	}
}

// activeName is the media service's active bus name, "" when none.
func activeName(s *mpris.Service) string {
	p, _ := s.Active()
	return p.BusName
}
