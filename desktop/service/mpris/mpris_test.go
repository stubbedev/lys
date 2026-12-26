package mpris

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/mpris2"
	"github.com/stubbedev/lys/lib/mpris2/mpristest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

const overtakeWindow = 200 * time.Millisecond

func TestStateFromString(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want PlaybackState
	}{
		{"Playing", StatePlaying},
		{"Paused", StatePaused},
		{"Stopped", StateStopped},
		{"\nPlaying\n", StatePlaying},
		{"garbage", StateStopped},
	} {
		if got := StateFromString(tc.raw); got != tc.want {
			t.Errorf("StateFromString(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

func TestLoopModeParseAndCycle(t *testing.T) {
	for raw, want := range map[string]LoopMode{"None": LoopNone, "Track": LoopTrack, "Playlist": LoopPlaylist, "Sometimes": LoopUnsupported} {
		if got := ParseLoopMode(raw); got != want {
			t.Errorf("ParseLoopMode(%q) = %v, want %v", raw, got, want)
		}
	}
	// toggle_loop: None -> Track -> Playlist -> None.
	mode := LoopNone
	for _, want := range []LoopMode{LoopTrack, LoopPlaylist, LoopNone} {
		next, ok := mode.Next()
		if !ok || next != want {
			t.Fatalf("%v.Next() = %v, %v; want %v", mode, next, ok, want)
		}
		mode = next
	}
	if _, ok := LoopUnsupported.Next(); ok {
		t.Error("an unsupported loop mode must not cycle")
	}
}

func TestSelectBest(t *testing.T) {
	vlc := Player{BusName: mpris2.BusNamePrefix + "vlc"}
	spotify := Player{BusName: mpris2.BusNamePrefix + "spotify", State: StatePlaying}
	mpv := Player{BusName: mpris2.BusNamePrefix + "mpv"}
	players := []Player{vlc, spotify, mpv}

	if got := SelectBest(players, []string{"*mpv*", "*vlc*"}); got.BusName != mpv.BusName {
		t.Errorf("priority = %q, want the first matching pattern's player (mpv)", got.BusName)
	}
	if got := SelectBest(players, []string{"*nope*"}); got.BusName != spotify.BusName {
		t.Errorf("no priority match = %q, want the playing player", got.BusName)
	}
	if got := SelectBest([]Player{vlc, mpv}, nil); got.BusName != vlc.BusName {
		t.Errorf("nothing playing = %q, want the first player", got.BusName)
	}
	if got := SelectBest(nil, nil); got != (Player{}) {
		t.Errorf("no players select %+v, want none", got)
	}
	// Priority patterns are case-sensitive wildcards.
	if got := SelectBest(players, []string{"*MPV*"}); got.BusName == mpv.BusName {
		t.Error("a case-mismatched pattern matched")
	}
}

// players-ignored takes the glob patterns its documentation shows, as
// player-priority does: "*chromium*" ignores a Chromium instance, and a
// bare word is a whole bus name, not a part of one.
func TestIgnoredTakesGlobPatterns(t *testing.T) {
	chromium := "org.mpris.MediaPlayer2.chromium.instance123"
	if !Ignored(chromium, []string{"*chromium*"}) {
		t.Error("the documented *chromium* did not ignore Chromium")
	}
	if Ignored(chromium, []string{"chromium"}) {
		t.Error("a bare word matched part of a bus name")
	}
	if Ignored("org.mpris.MediaPlayer2.vlc", []string{"*spotify*", "*chrome*"}) {
		t.Error("unrelated patterns ignored vlc")
	}
	if Ignored("org.mpris.MediaPlayer2.vlc", nil) {
		t.Error("no patterns ignored vlc")
	}
}

func TestParsePlayer(t *testing.T) {
	identity := map[string]dbus.Variant{"Identity": dbus.MakeVariant("VLC"), "DesktopEntry": dbus.MakeVariant("vlc")}
	meta := map[string]dbus.Variant{
		"xesam:title":   dbus.MakeVariant("Song"),
		"xesam:artist":  dbus.MakeVariant([]string{"One", "Two"}),
		"xesam:album":   dbus.MakeVariant("Album"),
		"mpris:artUrl":  dbus.MakeVariant("file:///tmp/art.png"),
		"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/track/1")),
		"mpris:length":  dbus.MakeVariant(int64(90_000_000)),
	}
	player := map[string]dbus.Variant{
		"PlaybackStatus": dbus.MakeVariant("Paused"),
		"Metadata":       dbus.MakeVariant(meta),
		"LoopStatus":     dbus.MakeVariant("Track"),
		"CanGoNext":      dbus.MakeVariant(true),
	}
	p := Player{BusName: mpris2.BusNamePrefix + "vlc"}
	replaced := func(of facet, props map[string]dbus.Variant) {
		t.Helper()
		if err := of.replace(&p, props); err != nil {
			t.Error(err)
		}
	}
	replaced(root, identity)
	replaced(playback, player)
	if p.Identity != "VLC" || p.DesktopEntry != "vlc" || p.Title != "Song" || p.Artist != "One, Two" || p.Album != "Album" {
		t.Errorf("text fields = %+v", p)
	}
	if p.Length != 90*time.Second || p.TrackID != "/track/1" || p.ArtURL != "file:///tmp/art.png" {
		t.Errorf("length/track/art = %v %q %q", p.Length, p.TrackID, p.ArtURL)
	}
	if p.State != StatePaused || p.RefusesControl || !p.CanGoNext || p.CanGoPrevious {
		t.Errorf("state/caps = %+v", p)
	}
	if p.Loop != LoopTrack || p.Shuffle != ShuffleUnsupported || p.Volume != 0 {
		t.Errorf("loop %q, shuffle %q, volume %v; want track, unsupported, 0", p.Loop, p.Shuffle, p.Volume)
	}
	player["CanControl"] = dbus.MakeVariant(false)
	player["Shuffle"] = dbus.MakeVariant(true)
	player["Volume"] = dbus.MakeVariant(0.25)
	replaced(playback, player)
	if !p.RefusesControl || p.Shuffle != ShuffleOn || p.Volume != 25 {
		t.Errorf("a changed player = %+v, want it to refuse control, shuffle, at 25%%", p)
	}
	replaced(playback, nil)
	if want := (Player{BusName: mpris2.BusNamePrefix + "vlc", Identity: "VLC", DesktopEntry: "vlc"}); p != want {
		t.Errorf("a player that tells nothing any more = %+v, want %+v", p, want)
	}
}

func TestAVolumeThatIsNoShareIsNone(t *testing.T) {
	for _, volume := range []float64{-0.5, math.NaN(), math.Inf(1)} {
		if got := volumePercent(volume); got != 0 {
			t.Errorf("a volume of %v is %v%%, want 0", volume, got)
		}
	}
}

func startFakePlayer(t *testing.T, bus *dbustest.Bus, name, title, status string, but ...mpristest.Properties) *mpristest.Player {
	t.Helper()
	return mpristest.Start(t, bus.Conn(t), name, append([]mpristest.Properties{{
		"Identity": title + " player", "PlaybackStatus": status, "Position": int64(42_000_000),
		"Metadata": mpristest.Metadata(map[string]any{
			"xesam:title":   title,
			"mpris:trackid": dbus.ObjectPath("/t/1"),
			"mpris:length":  int64(120_000_000),
		}),
	}}, but...)...)
}

func TestServiceFollowsPlayersOnABus(t *testing.T) {
	bus := dbustest.Start(t)
	vlcName := mpris2.BusNamePrefix + "vlc"
	vlc := startFakePlayer(t, bus, vlcName, "First", "Paused")
	startFakePlayer(t, bus, mpris2.BusNamePrefix+"ignored.instance1", "Hidden", "Playing")

	svc, err := New(bus.Conn(t), []string{"*ignored*"}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	feed, _ := svc.Subscribe()

	// Discovery skips the ignored player.
	if got := svc.Players(); len(got) != 1 || got[0].BusName != vlcName {
		t.Fatalf("players = %+v, want only vlc", got)
	}
	active, ok := svc.Active()
	if !ok || active.Title != "First" || active.Identity != "First player" || active.Length != 2*time.Minute {
		t.Fatalf("active = %+v", active)
	}

	// A PropertiesChanged re-reads the snapshot and ticks.
	vlc.Set("PlaybackStatus", "Playing")
	waittest.Until(t, func() bool {
		p, _ := svc.Active()
		return p.State == StatePlaying
	}, "the playing state")
	waittest.For(t, feed, "a tick for the property change")

	// A second player arriving re-selects: the playing one wins.
	mpvName := mpris2.BusNamePrefix + "mpv"
	mpv := startFakePlayer(t, bus, mpvName, "Second", "Paused")
	waittest.Until(t, func() bool { return len(svc.Players()) == 2 }, "the second player to arrive")
	if p, _ := svc.Active(); p.BusName != vlcName {
		t.Errorf("active after mpv joined = %q, want the playing vlc", p.BusName)
	}
	// The picker overrides; unknown names are errors.
	if err := svc.SetActive(mpvName); err != nil {
		t.Fatal(err)
	}
	if p, _ := svc.Active(); p.BusName != mpvName {
		t.Errorf("active after SetActive = %q", p.BusName)
	}
	if err := svc.SetActive(mpris2.BusNamePrefix + "ghost"); err == nil {
		t.Error("SetActive on an unknown player succeeded")
	}

	// Controls reach the player.
	ctx := context.Background()
	for _, fn := range []func(context.Context, string) error{svc.PlayPause, svc.Play, svc.Pause, svc.Next, svc.Previous, svc.Stop} {
		if err := fn(ctx, mpvName); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.SetPosition(ctx, mpvName, 30*time.Second); err != nil {
		t.Fatal(err)
	}
	want := []string{"PlayPause", "Play", "Pause", "Next", "Previous", "Stop", "SetPosition /t/1 30s"}
	if got := mpv.Calls(); len(got) != len(want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
	for i, call := range mpv.Calls() {
		if call != want[i] {
			t.Errorf("call %d = %q, want %q", i, call, want[i])
		}
	}
	if err := svc.ToggleLoop(ctx, mpvName); err != nil {
		t.Fatal(err)
	}
	if err := svc.ToggleShuffle(ctx, mpvName); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool {
		for _, p := range svc.Players() {
			if p.BusName == mpvName {
				return p.Loop == LoopTrack && p.Shuffle == ShuffleOn
			}
		}
		return false
	}, "loop and shuffle")
	if pos, err := svc.Position(ctx, mpvName); err != nil || pos != 30*time.Second {
		t.Errorf("position = %v, %v; want 30s", pos, err)
	}
	if err := svc.PlayPause(ctx, mpris2.BusNamePrefix+"ghost"); err == nil {
		t.Error("a control on an unknown player succeeded")
	}

	// The active player leaving re-selects among the rest.
	if _, err := mpv.Conn.ReleaseName(mpvName); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return len(svc.Players()) == 1 }, "mpv to leave")
	if p, _ := svc.Active(); p.BusName != vlcName {
		t.Errorf("active after mpv left = %q, want vlc", p.BusName)
	}
}

func TestServiceStop(t *testing.T) {
	bus := dbustest.Start(t)
	name := mpris2.BusNamePrefix + "vlc"
	vlc := startFakePlayer(t, bus, name, "First", "Playing")
	svc, err := New(bus.Conn(t), nil, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()

	if err := svc.Stop(ctx, name); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	waittest.Until(t, func() bool {
		p, _ := svc.Active()
		return p.State == StateStopped
	}, "the stopped state")
	if got := vlc.Calls(); len(got) != 1 || got[0] != "Stop" {
		t.Errorf("calls = %v, want [Stop]", got)
	}

	if err := svc.Stop(ctx, mpris2.BusNamePrefix+"ghost"); !errors.Is(err, ErrNoPlayer) {
		t.Errorf("Stop on an unknown player = %v, want ErrNoPlayer", err)
	}

	vlc.Set("CanControl", false)
	waittest.Until(t, func() bool {
		p, _ := svc.Active()
		return p.RefusesControl
	}, "CanControl false in the snapshot")
	for _, control := range []struct {
		name string
		run  func(context.Context, string) error
	}{
		{"Stop", svc.Stop},
		{"PlayPause", svc.PlayPause},
		{"Next", svc.Next},
		{"Previous", svc.Previous},
		{"SetPosition", func(ctx context.Context, name string) error { return svc.SetPosition(ctx, name, time.Second) }},
	} {
		if err := control.run(ctx, name); !errors.Is(err, ErrNotControllable) {
			t.Errorf("%s on a player with CanControl false = %v, want ErrNotControllable", control.name, err)
		}
	}
	if got := vlc.Calls(); len(got) != 1 {
		t.Errorf("calls after the refused controls = %v, want only the first Stop", got)
	}
}

func TestPropertyWritesRefuseAPlayerThatRefusesControl(t *testing.T) {
	bus := dbustest.Start(t)
	lockedName, vlcName := mpris2.BusNamePrefix+"locked", mpris2.BusNamePrefix+"vlc"
	locked := startFakePlayer(t, bus, lockedName, "Locked", "Playing")
	locked.Set("CanControl", false)
	vlc := startFakePlayer(t, bus, vlcName, "First", "Playing")
	svc, err := New(bus.Conn(t), nil, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	waittest.Until(t, func() bool {
		players := svc.Players()
		i := slices.IndexFunc(players, func(p Player) bool { return p.BusName == lockedName })
		return len(players) == 2 && i >= 0 && players[i].RefusesControl
	}, "both players, the locked one refusing control")
	ctx := context.Background()

	writes := []struct {
		name string
		run  func(context.Context, string) error
	}{
		{"ToggleLoop", svc.ToggleLoop},
		{"ToggleShuffle", svc.ToggleShuffle},
		{"SetShuffle", func(ctx context.Context, name string) error { return svc.SetShuffle(ctx, name, true) }},
		{"SetLoop", func(ctx context.Context, name string) error { return svc.SetLoop(ctx, name, LoopPlaylist) }},
	}
	for _, write := range writes {
		if err := write.run(ctx, lockedName); !errors.Is(err, ErrNotControllable) {
			t.Errorf("%s on a player with CanControl false = %v, want ErrNotControllable", write.name, err)
		}
		if err := write.run(ctx, vlcName); err != nil {
			t.Errorf("%s on a controllable player: %v", write.name, err)
		}
	}
	if got := locked.Calls(); len(got) != 0 {
		t.Errorf("writes reached the player refusing control: %v", got)
	}
	want := []string{"Set LoopStatus Track", "Set Shuffle true", "Set Shuffle true", "Set LoopStatus Playlist"}
	if got := vlc.Calls(); !slices.Equal(got, want) {
		t.Errorf("writes on the controllable player = %v, want %v", got, want)
	}
}

func TestStoreReportsOnlyARealChange(t *testing.T) {
	p := Player{BusName: mpris2.BusNamePrefix + ".x", Title: "a"}
	followed := &tracked{Player: p}
	s := &Service{players: []*tracked{followed}}
	if changed, _, _ := s.store(followed, p); changed {
		t.Error("an identical read counted as a change, which would notify every subscriber")
	}
	p.Title = "b"
	if changed, _, _ := s.store(followed, p); !changed {
		t.Error("a new title did not count as a change")
	}
	if changed, _, _ := s.store(&tracked{Player: p}, Player{BusName: p.BusName, Title: "c"}); changed {
		t.Error("a player no longer listed counted as a change")
	}
}

// A value of a type it is not to have is as good as not told, and no more
// than that: the error names it, and the rest of the player reads.
func TestAnOddPropertyLeavesTheRestOfAPlayer(t *testing.T) {
	good := func() map[string]dbus.Variant {
		return map[string]dbus.Variant{
			"PlaybackStatus": dbus.MakeVariant("Playing"), "Volume": dbus.MakeVariant(0.5), "CanSeek": dbus.MakeVariant(true),
			"Metadata": dbus.MakeVariant(map[string]dbus.Variant{"xesam:title": dbus.MakeVariant("Song"), "mpris:length": dbus.MakeVariant(uint64(90_000_000))}),
		}
	}
	whole := Player{BusName: "vlc", State: StatePlaying, Volume: 50, CanSeek: true, Title: "Song", Length: 90 * time.Second}
	for name, c := range map[string]struct {
		key     string
		value   any
		without func(*Player)
	}{
		"a volume in words":        {"Volume", "loud", func(p *Player) { p.Volume = 0 }},
		"a CanSeek that is 1":      {"CanSeek", int32(1), func(p *Player) { p.CanSeek = false }},
		"metadata that is a list":  {"Metadata", []string{"Song"}, func(p *Player) { p.Title, p.Length = "", 0 }},
		"a length that is a share": {"mpris:length", 90.5, func(p *Player) { p.Length = 0 }},
	} {
		t.Run(name, func(t *testing.T) {
			props := good()
			if _, own := props[c.key]; own {
				props[c.key] = dbus.MakeVariant(c.value)
			} else {
				props["Metadata"] = dbus.MakeVariant(map[string]dbus.Variant{"xesam:title": dbus.MakeVariant("Song"), c.key: dbus.MakeVariant(c.value)})
			}
			p, want := Player{BusName: "vlc"}, whole
			c.without(&want)
			err := playback.replace(&p, props)
			if err == nil || !strings.Contains(err.Error(), c.key) || !strings.Contains(err.Error(), "vlc") {
				t.Errorf("the error %v does not name %s of vlc", err, c.key)
			}
			if p != want {
				t.Errorf("the player is %+v, want %+v", p, want)
			}
		})
	}
	p := Player{BusName: "vlc"}
	if err := playback.replace(&p, good()); err != nil || p != whole {
		t.Errorf("without an odd one: %+v, %v", p, err)
	}
}

func TestAPlayerWithAnOddPropertyIsStillTracked(t *testing.T) {
	bus := dbustest.Start(t)
	startFakePlayer(t, bus, mpris2.BusNamePrefix+"odd", "Song", "Playing", mpristest.Properties{"CanSeek": "yes"})
	s := startService(t, bus)
	if players := s.Players(); len(players) != 1 || players[0].Title != "Song" || players[0].CanSeek {
		t.Errorf("the players are %+v, want the odd one without seeking", players)
	}
}
