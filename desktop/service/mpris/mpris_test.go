package mpris

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/godbus/prop"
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
	vlc := Player{BusName: BusNamePrefix + "vlc"}
	spotify := Player{BusName: BusNamePrefix + "spotify", State: StatePlaying}
	mpv := Player{BusName: BusNamePrefix + "mpv"}
	players := []Player{vlc, spotify, mpv}

	if got, _ := SelectBest(players, []string{"*mpv*", "*vlc*"}); got.BusName != mpv.BusName {
		t.Errorf("priority = %q, want the first matching pattern's player (mpv)", got.BusName)
	}
	if got, _ := SelectBest(players, []string{"*nope*"}); got.BusName != spotify.BusName {
		t.Errorf("no priority match = %q, want the playing player", got.BusName)
	}
	if got, _ := SelectBest([]Player{vlc, mpv}, nil); got.BusName != vlc.BusName {
		t.Errorf("nothing playing = %q, want the first player", got.BusName)
	}
	if _, ok := SelectBest(nil, nil); ok {
		t.Error("no players must select none")
	}
	// Priority patterns are case-sensitive wildcards.
	if got, _ := SelectBest(players, []string{"*MPV*"}); got.BusName == mpv.BusName {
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
	p := Player{BusName: BusNamePrefix + "vlc"}
	root.replace(&p, identity)
	playback.replace(&p, player)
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
	playback.replace(&p, player)
	if !p.RefusesControl || p.Shuffle != ShuffleOn || p.Volume != 25 {
		t.Errorf("a changed player = %+v, want it to refuse control, shuffle, at 25%%", p)
	}
	playback.replace(&p, nil)
	if want := (Player{BusName: BusNamePrefix + "vlc", Identity: "VLC", DesktopEntry: "vlc"}); p != want {
		t.Errorf("a player that tells nothing any more = %+v, want %+v", p, want)
	}
}

func TestAVolumeThatIsNoShareIsNone(t *testing.T) {
	for _, volume := range []any{-0.5, math.NaN(), math.Inf(1), "loud"} {
		if got := variantPercent(dbus.MakeVariant(volume)); got != 0 {
			t.Errorf("a volume of %v is %v%%, want 0", volume, got)
		}
	}
}

// fakePlayer is an MPRIS player on the private bus, recording the
// transport calls it receives.
type fakePlayer struct {
	mu    sync.Mutex
	calls []string
	fails *dbus.Error
	props *prop.Properties
	conn  *dbus.Conn
}

func (f *fakePlayer) record(call string) *dbus.Error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
	return f.fails
}

func (f *fakePlayer) failWith(failure *dbus.Error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fails = failure
}

func (f *fakePlayer) PlayPause() *dbus.Error { return f.record("PlayPause") }
func (f *fakePlayer) Play() *dbus.Error      { return f.record("Play") }
func (f *fakePlayer) Pause() *dbus.Error     { return f.record("Pause") }
func (f *fakePlayer) Next() *dbus.Error      { return f.record("Next") }
func (f *fakePlayer) Previous() *dbus.Error  { return f.record("Previous") }

func (f *fakePlayer) Stop() *dbus.Error {
	f.props.SetMust(PlayerIface, "PlaybackStatus", "Stopped")
	return f.record("Stop")
}

func (f *fakePlayer) SetPosition(track dbus.ObjectPath, pos int64) *dbus.Error {
	return f.record("SetPosition " + string(track) + " " + time.Duration(pos*1000).String())
}

func (f *fakePlayer) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func startFakePlayer(t *testing.T, bus *dbustest.Bus, name, title string, status string, but ...func(player map[string]*prop.Prop)) *fakePlayer {
	t.Helper()
	conn := bus.Conn(t)
	f := &fakePlayer{conn: conn}
	recordSet := func(c *prop.Change) *dbus.Error { return f.record(fmt.Sprintf("Set %s %v", c.Name, c.Value)) }
	if err := conn.Export(f, ObjectPath, PlayerIface); err != nil {
		t.Fatal(err)
	}
	player := map[string]*prop.Prop{
		"PlaybackStatus": {Value: status, Emit: prop.EmitTrue},
		"LoopStatus":     {Value: "None", Writable: true, Emit: prop.EmitTrue, Callback: recordSet},
		"Shuffle":        {Value: false, Writable: true, Emit: prop.EmitTrue, Callback: recordSet},
		"Position":       {Value: int64(42_000_000), Emit: prop.EmitFalse},
		"Volume":         {Value: 0.5, Emit: prop.EmitTrue},
		"CanControl":     {Value: true, Emit: prop.EmitTrue},
		"CanPlay":        {Value: true, Emit: prop.EmitTrue},
		"CanPause":       {Value: true, Emit: prop.EmitTrue},
		"CanGoNext":      {Value: true, Emit: prop.EmitTrue},
		"CanGoPrevious":  {Value: true, Emit: prop.EmitTrue},
		"CanSeek":        {Value: true, Emit: prop.EmitTrue},
		"Metadata": {Value: map[string]dbus.Variant{
			"xesam:title":   dbus.MakeVariant(title),
			"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/t/1")),
			"mpris:length":  dbus.MakeVariant(int64(120_000_000)),
		}, Emit: prop.EmitTrue},
	}
	for _, change := range but {
		change(player)
	}
	props, err := prop.Export(conn, ObjectPath, prop.Map{
		RootIface: {
			"Identity":     {Value: title + " player", Emit: prop.EmitTrue},
			"DesktopEntry": {Value: "fake", Emit: prop.EmitConst},
		},
		PlayerIface: player,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.props = props
	if reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("request %s: %v %v", name, reply, err)
	}
	return f
}

func TestServiceFollowsPlayersOnABus(t *testing.T) {
	bus := dbustest.Start(t)
	vlcName := BusNamePrefix + "vlc"
	vlc := startFakePlayer(t, bus, vlcName, "First", "Paused")
	startFakePlayer(t, bus, BusNamePrefix+"ignored.instance1", "Hidden", "Playing")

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
	vlc.props.SetMust(PlayerIface, "PlaybackStatus", "Playing")
	waittest.Until(t, func() bool {
		p, _ := svc.Active()
		return p.State == StatePlaying
	}, "the playing state")
	waittest.For(t, feed, "a tick for the property change")

	// A second player arriving re-selects: the playing one wins.
	mpvName := BusNamePrefix + "mpv"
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
	if err := svc.SetActive(BusNamePrefix + "ghost"); err == nil {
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
	if pos, err := svc.Position(ctx, mpvName); err != nil || pos != 42*time.Second {
		t.Errorf("position = %v, %v; want 42s", pos, err)
	}
	if err := svc.PlayPause(ctx, BusNamePrefix+"ghost"); err == nil {
		t.Error("a control on an unknown player succeeded")
	}

	// The active player leaving re-selects among the rest.
	if _, err := mpv.conn.ReleaseName(mpvName); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return len(svc.Players()) == 1 }, "mpv to leave")
	if p, _ := svc.Active(); p.BusName != vlcName {
		t.Errorf("active after mpv left = %q, want vlc", p.BusName)
	}
}

func TestServiceStop(t *testing.T) {
	bus := dbustest.Start(t)
	name := BusNamePrefix + "vlc"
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

	if err := svc.Stop(ctx, BusNamePrefix+"ghost"); !errors.Is(err, ErrNoPlayer) {
		t.Errorf("Stop on an unknown player = %v, want ErrNoPlayer", err)
	}

	vlc.props.SetMust(PlayerIface, "CanControl", false)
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
	lockedName, vlcName := BusNamePrefix+"locked", BusNamePrefix+"vlc"
	locked := startFakePlayer(t, bus, lockedName, "Locked", "Playing")
	locked.props.SetMust(PlayerIface, "CanControl", false)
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
	p := Player{BusName: BusNamePrefix + ".x", Title: "a"}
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
