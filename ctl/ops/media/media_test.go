package media

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/lib/mpris2"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/shell/service/lyrics"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

const (
	vlcID     = mpris2.BusNamePrefix + "vlc"
	spotifyID = mpris2.BusNamePrefix + "spotify"
	tab1ID    = mpris2.BusNamePrefix + "chromium.instance1"
	tab2ID    = mpris2.BusNamePrefix + "chromium.instance2"
)

// fakeMedia is a paused VLC, a playing and active Spotify and two players
// called Chromium. It keeps the calls that change something.
type fakeMedia struct {
	players mpris.Players
	// follows is what Follow yields.
	follows  []mpris.Players
	position time.Duration
	failure  error
	lyrics   lyrics.Lyrics
	calls    []string
}

func newFakeMedia() *fakeMedia {
	return &fakeMedia{position: 90 * time.Second, players: mpris.Players{Active: spotifyID, All: []mpris.PlayerState{
		{ID: vlcID, Identity: "VLC media player", State: mpris.StatePaused, Title: "Film", Volume: 50},
		{
			ID: spotifyID, Identity: "Spotify", State: mpris.StatePlaying, Title: "Song", Artist: "Band", Album: "Album",
			Length: 200 * time.Second, Loop: mpris.LoopPlaylist, Shuffle: mpris.ShuffleOff, Volume: 80, CanSeek: true, CanGoNext: true,
		},
		{ID: tab1ID, Identity: "Chromium"},
		{ID: tab2ID, Identity: "Chromium"},
	}}}
}

func (f *fakeMedia) call(name string, args ...any) error {
	f.calls = append(f.calls, fmt.Sprint(append([]any{name}, args...)...))
	return f.failure
}

func (f *fakeMedia) Players(context.Context) (mpris.Players, error) { return f.players, f.failure }

func (f *fakeMedia) Follow(context.Context) iter.Seq2[mpris.Players, error] {
	return func(yield func(mpris.Players, error) bool) {
		for _, players := range f.follows {
			if !yield(players, nil) {
				return
			}
		}
		if f.failure != nil {
			yield(mpris.Players{}, f.failure)
		}
	}
}

func (f *fakeMedia) Play(_ context.Context, player string) error  { return f.call("play ", player) }
func (f *fakeMedia) Pause(_ context.Context, player string) error { return f.call("pause ", player) }

func (f *fakeMedia) PlayPause(_ context.Context, player string) error {
	return f.call("toggle ", player)
}
func (f *fakeMedia) Stop(_ context.Context, player string) error { return f.call("stop ", player) }
func (f *fakeMedia) Next(_ context.Context, player string) error { return f.call("next ", player) }
func (f *fakeMedia) Previous(_ context.Context, player string) error {
	return f.call("previous ", player)
}

func (f *fakeMedia) Position(context.Context, string) (time.Duration, error) {
	return f.position, f.failure
}

func (f *fakeMedia) SetPosition(_ context.Context, player string, position time.Duration) error {
	return f.call("position ", player, " ", position)
}

func (f *fakeMedia) SetShuffle(_ context.Context, player string, on bool) error {
	return f.call("shuffle ", player, " ", on)
}

func (f *fakeMedia) ToggleShuffle(_ context.Context, player string) error {
	i := slices.IndexFunc(f.players.All, func(p mpris.PlayerState) bool { return p.ID == player })
	f.players.All[i].Shuffle = mpris.ShuffleOn
	return f.call("toggle shuffle ", player)
}

func (f *fakeMedia) SetLoop(_ context.Context, player string, mode mpris.LoopMode) error {
	return f.call("loop ", player, " ", mode)
}

func (f *fakeMedia) SetActivePlayer(_ context.Context, player string) error {
	return f.call("use ", player)
}

func (f *fakeMedia) Lyrics(_ context.Context, track lyrics.Track) (lyrics.Lyrics, error) {
	return f.lyrics, f.call("lyrics ", track)
}

func (f *fakeMedia) run(args ...string) clitest.Outcome {
	return clitest.Run(noun(clitest.Service[media](f)), append([]string{"media"}, args...)...)
}

func done(out string) clitest.Outcome { return clitest.Outcome{Out: out} }

func failed(status int, verb, why string) clitest.Outcome {
	return clitest.Outcome{Status: status, Err: "lysctl media " + verb + ": " + why + "\n"}
}

const spotifyJSON = `{"id":"org.mpris.MediaPlayer2.spotify","identity":"Spotify","desktop_entry":"","state":"playing","title":"Song","artist":"Band","album":"Album","art_url":"","loop":"playlist","shuffle":"off","volume":80,"can_seek":true,"can_go_next":true,"can_go_previous":false,`

func TestCommands(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		want  clitest.Outcome
		calls []string
	}{
		{[]string{"list"}, done("-\tVLC media player\tpaused\tFilm\t\t" + vlcID + "\n*\tSpotify\tplaying\tSong\tBand\t" + spotifyID + "\n-\tChromium\tstopped\t\t\t" + tab1ID + "\n-\tChromium\tstopped\t\t\t" + tab2ID + "\n"), nil},
		{[]string{"status"}, done("Player\tSpotify\nState\tplaying\nTitle\tSong\nArtist\tBand\nID\t" + spotifyID + "\nAlbum\tAlbum\nLength\t3m20s\nLoop\tplaylist\nShuffle\toff\nVolume\t80%\n"), nil},
		{[]string{"status", "--json"}, done(spotifyJSON + `"length_seconds":200,"active":true}` + "\n"), nil},
		{[]string{"status", "--player", "Chromium"}, failed(1, "status", `the fake service: 2 players are called "Chromium"; name one of them by its ID`), nil},
		{[]string{"status", "-p", "mpv"}, failed(1, "status", `the fake service: no player is called "mpv"`), nil},

		{[]string{"play"}, done(""), []string{"play "}},
		{[]string{"play", "-p", "vlc MEDIA player"}, done(""), []string{"play " + vlcID}},
		{[]string{"pause", "--player", vlcID}, done(""), []string{"pause " + vlcID}},
		{[]string{"toggle"}, done(""), []string{"toggle "}},
		{[]string{"stop"}, done(""), []string{"stop "}},
		{[]string{"next"}, done(""), []string{"next "}},
		{[]string{"previous", "-p", tab2ID}, done(""), []string{"previous " + tab2ID}},
		{[]string{"next", "-p", "mpv"}, failed(1, "next", `the fake service: no player is called "mpv"`), nil},

		{[]string{"position"}, done("1m30s\t3m20s\n"), nil},
		{[]string{"position", "-p", vlcID, "--json"}, done(`{"position_seconds":90}` + "\n"), nil},
		{[]string{"position", "45.5", "--json"}, done(`{"position_seconds":45.5,"length_seconds":200}` + "\n"), []string{"position " + spotifyID + " 45.5s"}},
		{[]string{"position", "2m5s"}, done("2m5s\t3m20s\n"), []string{"position " + spotifyID + " 2m5s"}},
		{[]string{"position", "+10"}, done("1m40s\t3m20s\n"), []string{"position " + spotifyID + " 1m40s"}},
		{[]string{"position", "-10s"}, done("1m20s\t3m20s\n"), []string{"position " + spotifyID + " 1m20s"}},
		{[]string{"position", "-2m"}, done("0s\t3m20s\n"), []string{"position " + spotifyID + " 0s"}},
		{[]string{"position", "+1h"}, done("3m20s\t3m20s\n"), []string{"position " + spotifyID + " 3m20s"}},
		{[]string{"position", "+1h", "-p", vlcID}, done("1h1m30s\n"), []string{"position " + vlcID + " 1h1m30s"}},

		{[]string{"shuffle"}, done("off\n"), nil},
		{[]string{"shuffle", "on", "--json"}, done(`{"shuffle":true}` + "\n"), []string{"shuffle " + spotifyID + " true"}},
		{[]string{"shuffle", "off"}, done("off\n"), []string{"shuffle " + spotifyID + " false"}},
		{[]string{"shuffle", "toggle"}, done("on\n"), []string{"toggle shuffle " + spotifyID}},
		{[]string{"shuffle", "-p", vlcID}, failed(1, "shuffle", "the fake service: VLC media player has no shuffle"), nil},

		{[]string{"loop"}, done("playlist\n"), nil},
		{[]string{"loop", "track", "--json"}, done(`{"loop":"track"}` + "\n"), []string{"loop " + spotifyID + " track"}},
		{[]string{"loop", "none", "-p", vlcID}, done("none\n"), []string{"loop " + vlcID + " none"}},
		{[]string{"loop", "-p", vlcID}, failed(1, "loop", "the fake service: VLC media player has no loop mode"), nil},

		{[]string{"use", "vlc media player"}, done("VLC media player\n"), []string{"use " + vlcID}},
		{[]string{"use", "mpv"}, failed(1, "use", `the fake service: no player is called "mpv"`), nil},
	} {
		t.Run(fmt.Sprint(tc.args), func(t *testing.T) {
			fake := newFakeMedia()
			if got := fake.run(tc.args...); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if !slices.Equal(fake.calls, tc.calls) {
				t.Errorf("called %q, want %q", fake.calls, tc.calls)
			}
		})
	}
}

func TestTheLyricsAreThoseOfTheTrack(t *testing.T) {
	const asked = "lyrics {Band Song Album 3m20s}"
	sung := lyrics.Lyrics{Synced: true, Lines: []lyrics.Line{{At: time.Second, Text: "La la"}, {At: 2 * time.Second}, {At: 3 * time.Second, Text: "La"}}}
	for _, tc := range []struct {
		args   []string
		lyrics lyrics.Lyrics
		want   clitest.Outcome
		calls  []string
	}{
		{[]string{"lyrics"}, sung, done("La la\n\nLa\n"), []string{asked}},
		{[]string{"lyrics", "--json"}, sung, done(`{"title":"Song","artist":"Band","text":"La la\n\nLa"}` + "\n"), []string{asked}},
		{[]string{"lyrics"}, lyrics.Lyrics{}, failed(1, "lyrics", `the fake service: lrclib.net has no lyrics of "Song" by "Band"`), []string{asked}},
		{[]string{"lyrics", "-p", "mpv"}, sung, failed(1, "lyrics", `the fake service: no player is called "mpv"`), nil},
	} {
		fake := newFakeMedia()
		fake.lyrics = tc.lyrics
		if got := fake.run(tc.args...); got != tc.want {
			t.Errorf("%q: got %+v, want %+v", tc.args, got, tc.want)
		}
		if !slices.Equal(fake.calls, tc.calls) {
			t.Errorf("%q called %q, want %q", tc.args, fake.calls, tc.calls)
		}
	}
}

func TestAMalformedArgumentReachesNoPlayer(t *testing.T) {
	for _, args := range [][]string{{"position", "soon"}, {"position", ""}, {"loop", "forever"}, {"shuffle", "maybe"}, {"use"}, {"next", "vlc"}} {
		fake := newFakeMedia()
		if got := fake.run(args...); got.Status != 2 || got.Out != "" || len(fake.calls) != 0 {
			t.Errorf("%q: %+v and called %q, want status 2 and no call", args, got, fake.calls)
		}
	}
}

func TestEveryCommandReportsAFailure(t *testing.T) {
	for _, args := range [][]string{
		{"list"},
		{"status"},
		{"play"},
		{"pause"},
		{"toggle"},
		{"stop"},
		{"next"},
		{"previous"},
		{"next", "-p", vlcID},
		{"position"},
		{"position", "10"},
		{"position", "+10"},
		{"shuffle"},
		{"shuffle", "on"},
		{"shuffle", "toggle"},
		{"loop"},
		{"loop", "none"},
		{"use", vlcID},
		{"lyrics"},
		{"watch"},
	} {
		fake := newFakeMedia()
		fake.failure = errors.New("no media")
		if got, want := fake.run(args...), failed(1, args[0], "the fake service: no media"); got != want {
			t.Errorf("%q: got %+v, want %+v", args, got, want)
		}
	}
}

func TestWithoutAnActivePlayer(t *testing.T) {
	fake := newFakeMedia()
	fake.players = mpris.Players{}
	for _, args := range [][]string{{"status"}, {"position"}, {"shuffle"}, {"loop"}} {
		if got := fake.run(args...); got.Status != 1 || got.Out != "" {
			t.Errorf("%q: %+v, want status 1", args, got)
		}
	}
	if got := fake.run("list", "--json"); got != done("[]\n") {
		t.Errorf("list: %+v", got)
	}
}

func TestAPlayerIsCompleted(t *testing.T) {
	const want = vlcID + "\tVLC media player\n" + spotifyID + "\tSpotify\n" + tab1ID + "\tChromium\n" + tab2ID + "\tChromium\n:4\n"
	for _, args := range [][]string{{"use", ""}, {"next", "--player", ""}} {
		got := clitest.Run(noun(clitest.Service[media](newFakeMedia())), append([]string{"__complete", "media"}, args...)...)
		if got.Out != want {
			t.Errorf("%q: got %q, want %q", args, got.Out, want)
		}
	}
}

// following is the players after each change of Spotify, then after it
// left.
func following(changes ...func(*mpris.PlayerState)) []mpris.Players {
	players := newFakeMedia().players
	all := []mpris.Players{players}
	for _, change := range changes {
		players.All = slices.Clone(players.All)
		change(&players.All[1])
		all = append(all, players)
	}
	return append(all, mpris.Players{All: players.All[:1]})
}

func TestWatchPrintsWhatChanges(t *testing.T) {
	changes := following(
		func(p *mpris.PlayerState) { p.Title = "Next" },
		func(p *mpris.PlayerState) { p.State = mpris.StatePaused },
	)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "playing\tSpotify\tSong\tBand\nplaying\tSpotify\tNext\tBand\npaused\tSpotify\tNext\tBand\nno player\n"},
		{[]string{"-p", "spotify"}, "playing\tSpotify\tSong\tBand\nplaying\tSpotify\tNext\tBand\npaused\tSpotify\tNext\tBand\nno player\n"},
		{[]string{"-p", vlcID}, "paused\tVLC media player\tFilm\n"},
		{[]string{"-p", "mpv"}, "no player\n"},
	} {
		fake := newFakeMedia()
		fake.follows = changes
		if got := fake.run(append([]string{"watch"}, tc.args...)...); got != done(tc.want) {
			t.Errorf("%q: got %+v, want %q", tc.args, got, tc.want)
		}
	}
}

func TestWatchIsSilentWhileALiveStreamGrows(t *testing.T) {
	grow := make([]func(*mpris.PlayerState), 600)
	for i := range grow {
		grow[i] = func(p *mpris.PlayerState) { p.Length += 100 * time.Millisecond }
	}
	fake := newFakeMedia()
	fake.follows = following(grow...)
	want := done(`{"player":` + spotifyJSON + `"active":true}}` + "\n" + `{"player":null}` + "\n")
	if got := fake.run("watch", "--json"); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestWatchRefusesANameThatSeveralPlayersHave(t *testing.T) {
	fake := newFakeMedia()
	fake.follows = following()
	if got := fake.run("watch", "-p", "chromium"); got.Status != 1 || got.Out != "" {
		t.Errorf("got %+v, want status 1", got)
	}
}

func TestOnATerminal(t *testing.T) {
	for _, args := range [][]string{{"list"}, {"status"}, {"position"}, {"watch"}} {
		fake := newFakeMedia()
		fake.follows = following()
		got := clitest.Terminal.Run(noun(clitest.Service[media](fake)), append([]string{"media"}, args...)...)
		clitest.Golden(t, args[0]+".golden", got.Out)
	}
}
