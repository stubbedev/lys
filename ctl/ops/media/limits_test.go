package media

import (
	"encoding/json/jsontext"
	"iter"
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/desktop/service/mpris"
)

func TestAPlayerOfAnAppPastTheLimitsIsNotThere(t *testing.T) {
	const noVLC = `the fake service: no player is called "VLC media player"`
	none, vlc, spotify := "the fake service: there is no active player", opstest.Denied{op.App: {"org.videolan.vlc"}}, opstest.Denied{op.App: {"spotify"}}
	for _, tc := range []struct {
		opstest.Case
		did []string
	}{
		{Verb: "pause", Denied: spotify, Fails: none},
		{Verb: "next", Denied: spotify, Fails: none},
		{Verb: "status", Denied: spotify, Fails: none},
		{Verb: "lyrics", Denied: spotify, Fails: none},
		{Verb: "position", Args: `{"position":"5"}`, Denied: spotify, Fails: none},
		{Verb: "loop", Args: `{"mode":"track"}`, Denied: spotify, Fails: none},
		{Verb: "pause", Args: `{"player":"VLC media player"}`, Denied: vlc, Fails: noVLC},
		{Verb: "shuffle", Args: `{"state":"on","player":"VLC media player"}`, Denied: vlc, Fails: noVLC},
		{Verb: "use", Args: `{"player":"VLC media player"}`, Denied: vlc, Fails: noVLC},
		{Verb: "pause", Denied: vlc, Want: "{}", did: []string{"pause " + spotifyID}},
		{Verb: "pause", Args: `{"player":"VLC media player"}`, Denied: spotify, Want: "{}", did: []string{"pause " + vlcID}},
		{Verb: "loop", Args: `{"mode":"track"}`, Denied: vlc, Want: `{"loop":"track"}`, did: []string{"loop " + spotifyID + " track"}},
	} {
		fake := newFakeMedia()
		fake.players.All[0].DesktopEntry = "org.videolan.vlc"
		tc.Run(t, noun(clitest.Service[media](fake)))
		if !slices.Equal(fake.calls, tc.did) {
			t.Errorf("%s %s without %v called %q, want %q", tc.Verb, tc.Args, tc.Denied, fake.calls, tc.did)
		}
	}
}

func TestThePlayersWithinLimits(t *testing.T) {
	fake := newFakeMedia()
	fake.follows = []mpris.Players{fake.players}
	l := limited{media: fake, limits: func(_ op.Scope, name string) bool { return name != "spotify" && name != "chromium" }}
	check := func(what string, players mpris.Players, err error) {
		if err != nil || players.Active != "" || len(players.All) != 1 || players.All[0].ID != vlcID {
			t.Errorf("%s: %+v, %v", what, players, err)
		}
	}
	players, err := l.Players(t.Context())
	check("players", players, err)
	next, stop := iter.Pull2(l.Follow(t.Context()))
	defer stop()
	players, err, _ = next()
	check("follow", players, err)
	if len(fake.players.All) != 4 || fake.players.Active != spotifyID {
		t.Errorf("the limits changed the players of the service: %+v", fake.players)
	}
}

// Every operation that is on the active player is refused while that is past
// the limits, with none of them named here.
func TestNoOperationIsOnAnActivePlayerPastTheLimits(t *testing.T) {
	fake := newFakeMedia()
	for _, o := range noun(clitest.Service[media](fake)).Operations() {
		if o.Streams || o.Verb == "list" {
			continue
		}
		call := o.Call()
		arguments := "{}"
		if o.Verb == "use" {
			arguments = `{"player":"Spotify"}`
		}
		if err := call.Decode(jsontext.Value(arguments)); err != nil {
			t.Fatalf("%s: %v", o.Verb, err)
		}
		if _, err := call.Run(op.WithLimits(t.Context(), func(_ op.Scope, name string) bool { return name != "spotify" })); err == nil {
			t.Errorf("%s ran", o.Verb)
		}
	}
	if len(fake.calls) != 0 {
		t.Errorf("called %q", fake.calls)
	}
}
