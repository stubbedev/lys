package mpris

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/mpris2"
	"github.com/stubbedev/lys/lib/mpris2/mpristest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

const (
	vlcID     = mpris2.BusNamePrefix + "vlc"
	spotifyID = mpris2.BusNamePrefix + "spotify"
	ghostID   = mpris2.BusNamePrefix + "ghost"
)

func startService(t *testing.T, bus *dbustest.Bus) *Service {
	t.Helper()
	svc, err := New(bus.Conn(t), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	return svc
}

// serveMedia1 serves svc at a pace and returns a client on a connection of
// its own, with the signals it is sent from now on.
func serveMedia1(t *testing.T, bus *dbustest.Bus, svc *Service, pace time.Duration) (*Client, <-chan *dbus.Signal) {
	t.Helper()
	shellbustest.Serve(t, bus.Conn(t), newDaemon(svc, pace).Export)
	conn := bus.Conn(t)
	signals, _ := dbusxtest.Signals(t, conn, 200, dbus.WithMatchObjectPath(Address.Path))
	return NewClient(conn), signals
}

func playerNamed(t *testing.T, c *Client, id string) PlayerState {
	t.Helper()
	players, err := c.Players(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	p, err := players.Named(id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func without(names ...string) mpristest.Properties {
	missing := make(mpristest.Properties, len(names))
	for _, name := range names {
		missing[name] = nil
	}
	return missing
}

func with(name string, value any) mpristest.Properties { return mpristest.Properties{name: value} }

func TestTheDaemonTellsEachPlayerAndTheActiveOne(t *testing.T) {
	bus := dbustest.Start(t)
	startFakePlayer(t, bus, vlcID, "First", "Playing")
	svc := startService(t, bus)
	startFakePlayer(t, bus, spotifyID, "Second", "Paused", without("Shuffle", "LoopStatus", "Volume", "Metadata"), with("CanControl", false))
	waittest.Until(t, func() bool { return len(svc.Players()) == 2 }, "both players")
	c, _ := serveMedia1(t, bus, svc, announcePace)

	got, err := c.Players(t.Context())
	want := []PlayerState{
		{
			ID: vlcID, Identity: "First player", DesktopEntry: "fake", State: StatePlaying, Title: "First", Length: 2 * time.Minute,
			Loop: LoopNone, Shuffle: ShuffleOff, Volume: 50, CanSeek: true, CanGoNext: true, CanGoPrevious: true,
		},
		{ID: spotifyID, Identity: "Second player", DesktopEntry: "fake", State: StatePaused},
	}
	if err != nil || got.Active != vlcID || !slices.Equal(got.All, want) {
		t.Errorf("got %+v, %v\nwant %+v with %s active", got, err, want, vlcID)
	}
}

func TestWithoutPlayersNoneIsActive(t *testing.T) {
	bus := dbustest.Start(t)
	c, _ := serveMedia1(t, bus, startService(t, bus), announcePace)
	players, err := c.Players(t.Context())
	if err != nil || len(players.All) != 0 || players.Active != "" {
		t.Errorf("got %+v, %v; want no players", players, err)
	}
	if _, err := players.Named(""); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("the active one of no players = %v, want ErrNotFound", err)
	}
}

type control struct {
	name string
	run  func(ctx context.Context, player string) error
}

func controlsOf(c *Client) []control {
	return []control{
		{"Play", c.Play},
		{"Pause", c.Pause},
		{"PlayPause", c.PlayPause},
		{"Stop", c.Stop},
		{"Next", c.Next},
		{"Previous", c.Previous},
		{"SetPosition", func(ctx context.Context, player string) error { return c.SetPosition(ctx, player, 30*time.Second) }},
		{"SetShuffle", func(ctx context.Context, player string) error { return c.SetShuffle(ctx, player, true) }},
		{"ToggleShuffle", c.ToggleShuffle},
		{"SetLoop", func(ctx context.Context, player string) error { return c.SetLoop(ctx, player, LoopPlaylist) }},
	}
}

func TestAControlReachesThePlayerItNames(t *testing.T) {
	bus := dbustest.Start(t)
	vlc := startFakePlayer(t, bus, vlcID, "First", "Playing")
	svc := startService(t, bus)
	spotify := startFakePlayer(t, bus, spotifyID, "Second", "Paused")
	waittest.Until(t, func() bool { return len(svc.Players()) == 2 }, "both players")
	c, _ := serveMedia1(t, bus, svc, announcePace)
	want := []string{
		"Play", "Pause", "PlayPause", "Stop", "Next", "Previous", "SetPosition /t/1 30s",
		"Set Shuffle true", "Set Shuffle false", "Set LoopStatus Playlist",
	}
	for _, target := range []struct {
		player string
		fake   *mpristest.Player
	}{{"", vlc}, {spotifyID, spotify}} {
		for _, control := range controlsOf(c) {
			if err := control.run(t.Context(), target.player); err != nil {
				t.Errorf("%s of %q: %v", control.name, target.player, err)
			}
		}
		if got := target.fake.Calls(); !slices.Equal(got, want) {
			t.Errorf("the controls of %q called %q, want %q", target.player, got, want)
		}
	}
	if err := c.SetPosition(t.Context(), "", -time.Second); err != nil {
		t.Error(err)
	}
	if calls := vlc.Calls(); calls[len(calls)-1] != "SetPosition /t/1 0s" {
		t.Errorf("a position before the start called %q", calls[len(calls)-1])
	}
}

func TestAControlIsToldOnceTheCallReturns(t *testing.T) {
	bus := dbustest.Start(t)
	startFakePlayer(t, bus, vlcID, "First", "Playing")
	c, _ := serveMedia1(t, bus, startService(t, bus), time.Hour)
	ctx := t.Context()
	for _, step := range []struct {
		name string
		do   func() error
		held func(PlayerState) bool
	}{
		{"SetShuffle", func() error { return c.SetShuffle(ctx, "", true) }, func(p PlayerState) bool { return p.Shuffle == ShuffleOn }},
		{"ToggleShuffle", func() error { return c.ToggleShuffle(ctx, "") }, func(p PlayerState) bool { return p.Shuffle == ShuffleOff }},
		{"ToggleShuffle again", func() error { return c.ToggleShuffle(ctx, "") }, func(p PlayerState) bool { return p.Shuffle == ShuffleOn }},
		{"SetLoop", func() error { return c.SetLoop(ctx, "", LoopTrack) }, func(p PlayerState) bool { return p.Loop == LoopTrack }},
		{"Stop", func() error { return c.Stop(ctx, "") }, func(p PlayerState) bool { return p.State == StateStopped }},
	} {
		if err := step.do(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if p := playerNamed(t, c, ""); !step.held(p) {
			t.Errorf("after %s the player is told as %+v", step.name, p)
		}
	}
}

func TestThePositionIsReadWhenAsked(t *testing.T) {
	bus := dbustest.Start(t)
	vlc := startFakePlayer(t, bus, vlcID, "First", "Playing", with("Position", int64(1_234_567)))
	svc := startService(t, bus)
	startFakePlayer(t, bus, spotifyID, "Second", "Paused", without("Position"))
	waittest.Until(t, func() bool { return len(svc.Players()) == 2 }, "both players")
	c, _ := serveMedia1(t, bus, svc, announcePace)
	if at, err := c.Position(t.Context(), ""); err != nil || at != 1234*time.Millisecond {
		t.Errorf("position = %v, %v; want 1.234s", at, err)
	}
	vlc.Set("Position", int64(9_000_000))
	if at, err := c.Position(t.Context(), vlcID); err != nil || at != 9*time.Second {
		t.Errorf("the position later = %v, %v; want 9s", at, err)
	}
	if _, err := c.Position(t.Context(), spotifyID); !errors.Is(err, dbusx.ErrUnavailable) {
		t.Errorf("the position of a player without one = %v, want ErrUnavailable", err)
	}
	if _, err := c.Position(t.Context(), ghostID); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("the position of no player = %v, want ErrNotFound", err)
	}
}

func TestAnActivePlayerIsSet(t *testing.T) {
	bus := dbustest.Start(t)
	startFakePlayer(t, bus, vlcID, "First", "Playing")
	svc := startService(t, bus)
	startFakePlayer(t, bus, spotifyID, "Second", "Paused")
	waittest.Until(t, func() bool { return len(svc.Players()) == 2 }, "both players")
	c, _ := serveMedia1(t, bus, svc, announcePace)
	requireActive := func(want string) {
		t.Helper()
		if got := playerNamed(t, c, "").ID; got != want {
			t.Errorf("%s is active, want %s", got, want)
		}
	}
	for _, player := range []string{spotifyID, ""} {
		if err := c.SetActivePlayer(t.Context(), player); err != nil {
			t.Errorf("SetActivePlayer(%q): %v", player, err)
		}
		requireActive(spotifyID)
	}
	if err := c.SetActivePlayer(t.Context(), ghostID); !errors.Is(err, dbusx.ErrNotFound) {
		t.Errorf("SetActivePlayer of no player = %v, want ErrNotFound", err)
	}
	requireActive(spotifyID)
}

func TestAPlayerThatIsNotThereIsNotFound(t *testing.T) {
	bus := dbustest.Start(t)
	c, _ := serveMedia1(t, bus, startService(t, bus), announcePace)
	controls := append(controlsOf(c),
		control{"SetActivePlayer", c.SetActivePlayer},
		control{"Position", func(ctx context.Context, player string) error {
			_, err := c.Position(ctx, player)
			return err
		}})
	for player, want := range map[string]string{"": "there is no active player", ghostID: ghostID} {
		for _, control := range controls {
			if err := control.run(t.Context(), player); !errors.Is(err, dbusx.ErrNotFound) || !strings.Contains(err.Error(), want) {
				t.Errorf("%s of %q = %v, want ErrNotFound naming %q", control.name, player, err, want)
			}
		}
	}
}

// requireRefused runs the controls of those names, every one for nil, and
// fails unless the refused ones, and no other, are Unavailable without the
// player being asked.
func requireRefused(t *testing.T, c *Client, player *mpristest.Player, names, refused []string) {
	t.Helper()
	for _, control := range controlsOf(c) {
		if names != nil && !slices.Contains(names, control.name) {
			continue
		}
		before := len(player.Calls())
		err := control.run(t.Context(), "")
		asked := len(player.Calls()) > before
		if refuse := slices.Contains(refused, control.name); refuse != errors.Is(err, dbusx.ErrUnavailable) || refuse == asked || !refuse && err != nil {
			t.Errorf("%s = %v, the player asked: %v; want it refused: %v", control.name, err, asked, refuse)
		}
	}
}

func TestAPlayerThatCannotIsUnavailableAndNotAsked(t *testing.T) {
	for _, tc := range []struct {
		name    string
		player  mpristest.Properties
		refused []string
	}{
		{"no control", with("CanControl", false), []string{"Play", "Pause", "PlayPause", "Stop", "Next", "Previous", "SetPosition", "SetShuffle", "ToggleShuffle", "SetLoop"}},
		{"no next track", with("CanGoNext", false), []string{"Next"}},
		{"no previous track", with("CanGoPrevious", false), []string{"Previous"}},
		{"no seeking", with("CanSeek", false), []string{"SetPosition"}},
		{"no shuffle", without("Shuffle"), []string{"SetShuffle", "ToggleShuffle"}},
		{"no loop", without("LoopStatus"), []string{"SetLoop"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bus := dbustest.Start(t)
			vlc := startFakePlayer(t, bus, vlcID, "First", "Playing", tc.player)
			c, _ := serveMedia1(t, bus, startService(t, bus), announcePace)
			requireRefused(t, c, vlc, nil, tc.refused)
		})
	}
}

func TestAnUnknownLoopModeIsMalformed(t *testing.T) {
	bus := dbustest.Start(t)
	vlc := startFakePlayer(t, bus, vlcID, "First", "Playing")
	c, _ := serveMedia1(t, bus, startService(t, bus), announcePace)
	if err := c.SetLoop(t.Context(), "", LoopUnsupported); !errors.Is(err, dbusx.ErrInvalidArgs) {
		t.Errorf("SetLoop of no mode = %v, want ErrInvalidArgs", err)
	}
	if err := c.remote.Call(t.Context(), "SetLoop", nil, "", "Track"); !errors.Is(err, dbusx.ErrInvalidArgs) || !strings.Contains(err.Error(), "none, track, playlist") {
		t.Errorf(`SetLoop of "Track" = %v, want ErrInvalidArgs with the words there are`, err)
	}
	if calls := vlc.Calls(); len(calls) != 0 {
		t.Errorf("the player was asked %q", calls)
	}
}

func TestTheFailureOfAPlayerIsAFailure(t *testing.T) {
	bus := dbustest.Start(t)
	vlc := startFakePlayer(t, bus, vlcID, "First", "Playing")
	c, _ := serveMedia1(t, bus, startService(t, bus), announcePace)
	vlc.FailWith(dbusx.InvalidArgs("the tape is torn"))
	for _, control := range controlsOf(c) {
		if err := control.run(t.Context(), ""); dbusxtest.ErrorName(err) != dbusx.NameFailed || !strings.Contains(err.Error(), "the tape is torn") {
			t.Errorf("%s = %v, want Failed with what the player said", control.name, err)
		}
	}
}

func TestAClientFollowsThePlayersAndTheActiveOneTogether(t *testing.T) {
	bus := dbustest.Start(t)
	svc := startService(t, bus)
	c, _ := serveMedia1(t, bus, svc, 0)
	followed := dbusxtest.Following(t, c.Follow)
	next := func(what string) Players {
		t.Helper()
		players := waittest.For(t, followed, what)
		if _, err := players.Named(""); (err != nil) != (len(players.All) == 0) {
			t.Fatalf("%s: %+v tells an active player that is not listed", what, players)
		}
		return players
	}
	if got := next("the players now"); len(got.All) != 0 {
		t.Errorf("the players now are %+v", got)
	}
	vlc := startFakePlayer(t, bus, vlcID, "First", "Playing")
	if got := next("a new player"); len(got.All) != 1 || got.Active != vlcID {
		t.Errorf("a player arriving is told as %+v", got)
	}
	vlc.Set("PlaybackStatus", "Paused")
	if got := next("the pause"); got.All[0].State != StatePaused {
		t.Errorf("the pause is told as %+v", got)
	}
	vlc.Set("Identity", "Renamed")
	if got := next("the new name"); got.All[0].Identity != "Renamed" || got.All[0].Title != "First" {
		t.Errorf("the new name is told as %+v", got)
	}
	if _, err := vlc.Conn.ReleaseName(vlcID); err != nil {
		t.Fatal(err)
	}
	if got := next("the player leaving"); len(got.All) != 0 || got.Active != "" {
		t.Errorf("a player leaving is told as %+v", got)
	}
}

func setTrack(p *mpristest.Player, title, id string) {
	p.Set("Metadata", mpristest.Metadata(map[string]any{"xesam:title": title, "mpris:trackid": dbus.ObjectPath(id)}))
}

func TestOnlyWhatARowTellsIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	vlc := startFakePlayer(t, bus, vlcID, "First", "Playing")
	svc := startService(t, bus)
	c, signals := serveMedia1(t, bus, svc, 0)
	setTrack(vlc, "Second", "/t/2")
	announced := waittest.For(t, signals, "the new track")
	if changed := announced.Body[1].(map[string]dbus.Variant); len(changed) != 1 || changed[listed.Name].Value() == nil {
		t.Errorf("a new track announced %v, want only the players", changed)
	}
	for i := range 30 {
		vlc.Set("Position", int64(i)*1_000_000)
		setTrack(vlc, "Second", "/t/3")
		setTrack(vlc, "Second", "/t/2")
	}
	setTrack(vlc, "Second", "/t/4")
	waittest.Until(t, func() bool { p, _ := svc.Active(); return p.TrackID == "/t/4" }, "the last track id")
	if err := c.SetPosition(t.Context(), "", time.Second); err != nil {
		t.Fatal(err)
	}
	if err := c.SetShuffle(t.Context(), "", true); err != nil {
		t.Fatal(err)
	}
	announced = waittest.For(t, signals, "the shuffle mode")
	var changed []sentPlayer
	if err := dbus.Store([]any{announced.Body[1].(map[string]dbus.Variant)[listed.Name].Value()}, &changed); err != nil || changed[0].Shuffle != ShuffleOn.String() {
		t.Errorf("what no row tells announced %+v (%v) first, want only the shuffle mode set after it", changed, err)
	}
}

func TestADragOfAPlayersVolumeIsNotASignalForEachFrame(t *testing.T) {
	bus := dbustest.Start(t)
	vlc := startFakePlayer(t, bus, vlcID, "First", "Playing")
	c, signals := serveMedia1(t, bus, startService(t, bus), time.Hour)
	for i := 1; i <= 60; i++ {
		vlc.Set("Volume", float64(i)/64)
	}
	waittest.For(t, signals, "the start of the drag announced")
	waittest.Until(t, func() bool { return playerNamed(t, c, "").Volume == 100*60/64.0 }, "the end of the drag to be read")
	if len(signals) > 0 {
		t.Errorf("60 frames sent %d signals after the first within one pace, want none", len(signals))
	}
}

func TestMedia1IsReadOnlyAndDescribesItself(t *testing.T) {
	bus := dbustest.Start(t)
	serveMedia1(t, bus, startService(t, bus), announcePace)
	obj := bus.Conn(t).Object(Address.Name, Address.Path)
	err := obj.Call(dbusx.PropertiesInterface+".Set", 0, Interface, string(activePlayer), dbus.MakeVariant(vlcID)).Err
	if dbusxtest.ErrorName(err) != dbusx.NamePropertyReadOnly {
		t.Errorf("Set = %v, want PropertyReadOnly", err)
	}
	var xml string
	if err := obj.Call(dbusx.IntrospectableInterface+".Introspect", 0).Store(&xml); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`name="Players" type="a(ssssssssxssdbbb)"`, `name="ActivePlayer" type="s"`, `name="Position"`, `name="SetShuffle"`} {
		if !strings.Contains(xml, want) {
			t.Errorf("introspection lacks %s:\n%s", want, xml)
		}
	}
	for _, gone := range []string{"GetPlayerInfo", "ListPlayers", "GetActivePlayer", "SetLoopStatus", "Seek", "PlayerCount", "Export"} {
		if strings.Contains(xml, `name="`+gone+`"`) {
			t.Errorf("%s is on the bus", gone)
		}
	}
}

func TestWithoutTheShellMedia1IsNotRunning(t *testing.T) {
	c := NewClient(dbustest.Start(t).Conn(t))
	if _, err := c.Players(t.Context()); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("Players = %v, want ErrNotRunning", err)
	}
	if err := c.Next(t.Context(), ""); !errors.Is(err, dbusx.ErrNotRunning) {
		t.Errorf("Next = %v, want ErrNotRunning", err)
	}
}

func TestARowSurvivesTheBusAndAnUnknownWordDoesNot(t *testing.T) {
	for _, state := range []PlaybackState{StateStopped, StatePlaying, StatePaused} {
		for _, loop := range []LoopMode{LoopUnsupported, LoopNone, LoopTrack, LoopPlaylist} {
			for _, shuffle := range []ShuffleMode{ShuffleUnsupported, ShuffleOff, ShuffleOn} {
				p := PlayerState{ID: vlcID, State: state, Loop: loop, Shuffle: shuffle}
				if got, err := p.sent().received(); err != nil || got != p {
					t.Errorf("%+v came back as %+v, %v", p, got, err)
				}
			}
		}
	}
	for field, change := range map[string]func(*sentPlayer){
		"state":   func(p *sentPlayer) { p.State = "" },
		"loop":    func(p *sentPlayer) { p.Loop = "Track" },
		"shuffle": func(p *sentPlayer) { p.Shuffle = "maybe" },
	} {
		sent := PlayerState{ID: vlcID}.sent()
		change(&sent)
		if _, err := sent.received(); err == nil || !strings.Contains(err.Error(), field) || !strings.Contains(err.Error(), vlcID) {
			t.Errorf("an unknown %s = %v, want an error naming it and the player", field, err)
		}
	}
}

// scriptedPlayer answers with what it is told, counting the reads of each
// interface.
type scriptedPlayer struct {
	conn *dbus.Conn
	// answering runs before each answer to a read of the playback, with how
	// many there were.
	answering func(read int)

	mu    sync.Mutex
	props map[string]map[string]dbus.Variant
	reads map[string]int
}

func startScriptedPlayer(t *testing.T, bus *dbustest.Bus, title string, answering func(p *scriptedPlayer, read int)) *scriptedPlayer {
	t.Helper()
	p := &scriptedPlayer{conn: bus.Conn(t), reads: map[string]int{}, props: map[string]map[string]dbus.Variant{
		mpris2.RootInterface: {"Identity": dbus.MakeVariant("One")}, mpris2.PlayerInterface: titled(title),
	}}
	p.answering = func(read int) { answering(p, read) }
	if err := p.conn.Export(p, mpris2.Path, dbusx.PropertiesInterface); err != nil {
		t.Fatal(err)
	}
	dbusxtest.Own(t, p.conn, vlcID)
	return p
}

func silently(*scriptedPlayer, int) {}

func titled(title string) map[string]dbus.Variant {
	return map[string]dbus.Variant{"Metadata": dbus.MakeVariant(map[string]dbus.Variant{"xesam:title": dbus.MakeVariant(title)})}
}

func (p *scriptedPlayer) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	p.mu.Lock()
	p.reads[iface]++
	read, props := p.reads[iface], p.props[iface]
	p.mu.Unlock()
	if iface == mpris2.PlayerInterface {
		p.answering(read)
	}
	return props, nil
}

func (p *scriptedPlayer) set(iface string, props map[string]dbus.Variant) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.props[iface] = props
}

func (p *scriptedPlayer) requireReads(t *testing.T, root, playback int) {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.reads[mpris2.RootInterface] != root || p.reads[mpris2.PlayerInterface] != playback {
		t.Errorf("the player was read %v, want its root %d and its playback %d times", p.reads, root, playback)
	}
}

func (p *scriptedPlayer) announce(t *testing.T, iface string, changed map[string]dbus.Variant, invalidated ...string) {
	t.Helper()
	emitChanged(t, p.conn, dbusx.ChangedProperties{Interface: iface, Changed: changed, Invalidated: append([]string{}, invalidated...)})
}

func untilActive(t *testing.T, svc *Service, what string, is func(Player) bool) {
	t.Helper()
	waittest.Until(t, func() bool { p, ok := svc.Active(); return ok && is(p) }, what)
}

func TestAChangeIsTakenFromItsSignalWithoutARead(t *testing.T) {
	bus := dbustest.Start(t)
	player := startScriptedPlayer(t, bus, "A", silently)
	svc := startService(t, bus)
	for _, title := range []string{"B", "C", "D"} {
		player.announce(t, mpris2.PlayerInterface, titled(title))
	}
	player.announce(t, mpris2.PlayerInterface, map[string]dbus.Variant{"PlaybackStatus": dbus.MakeVariant("Playing")})
	player.announce(t, mpris2.PlayerInterface, map[string]dbus.Variant{"Shuffle": dbus.MakeVariant(true)}, "Rate", "Position")
	player.announce(t, mpris2.RootInterface, map[string]dbus.Variant{"Identity": dbus.MakeVariant("Two")})
	want := Player{BusName: vlcID, Identity: "Two", Title: "D", State: StatePlaying, Shuffle: ShuffleOn}
	untilActive(t, svc, "every change", func(p Player) bool { return p == want })
	player.requireReads(t, 1, 1)
}

func TestAPropertyThatChangedWithoutItsValueIsRead(t *testing.T) {
	bus := dbustest.Start(t)
	player := startScriptedPlayer(t, bus, "A", silently)
	svc := startService(t, bus)
	player.set(mpris2.PlayerInterface, titled("B"))
	player.announce(t, mpris2.PlayerInterface, map[string]dbus.Variant{}, "Metadata")
	untilActive(t, svc, "the new title", func(p Player) bool { return p.Title == "B" })
	player.requireReads(t, 1, 2)
}

func TestAChangeOlderThanAReadDoesNotUndoIt(t *testing.T) {
	bus := dbustest.Start(t)
	player := startScriptedPlayer(t, bus, "new", func(p *scriptedPlayer, read int) {
		if read == 1 {
			p.announce(t, mpris2.PlayerInterface, titled("old"))
		}
	})
	svc := startService(t, bus)
	player.announce(t, mpris2.RootInterface, map[string]dbus.Variant{"Identity": dbus.MakeVariant("Two")})
	untilActive(t, svc, "the change behind the old one", func(p Player) bool { return p.Identity == "Two" })
	if p, _ := svc.Active(); p.Title != "new" {
		t.Errorf("a change sent before the player answered left the title %q, want what it answered", p.Title)
	}
	player.requireReads(t, 1, 2)
}

func TestAControlWhoseChangeIsAlreadyReadCostsOneRead(t *testing.T) {
	bus := dbustest.Start(t)
	player := startScriptedPlayer(t, bus, "A", func(p *scriptedPlayer, read int) {
		if read == 2 {
			p.announce(t, mpris2.PlayerInterface, titled("B"))
		}
	})
	svc := startService(t, bus)
	player.set(mpris2.PlayerInterface, titled("B"))
	svc.reread(vlcID)
	player.announce(t, mpris2.RootInterface, map[string]dbus.Variant{"Identity": dbus.MakeVariant("Two")})
	untilActive(t, svc, "the change behind it", func(p Player) bool { return p.Identity == "Two" && p.Title == "B" })
	player.requireReads(t, 1, 2)
}

func TestTheDescriptorsAPlayerAnswersWithAreClosed(t *testing.T) {
	bus := dbustest.Start(t)
	pipe := dbustest.NewPipe(t)
	player := startScriptedPlayer(t, bus, "A", silently)
	player.set(mpris2.PlayerInterface, map[string]dbus.Variant{"Handle": dbus.MakeVariant(pipe.Write)})
	svc := startService(t, bus)
	if len(svc.Players()) != 1 {
		t.Fatal("the player is not tracked")
	}
	pipe.RequireEveryCopyClosed(t)
}

func TestPlayingAndPausingAskOnlyAPlayerThatCan(t *testing.T) {
	for _, tc := range []struct {
		name, status, cannot string
		refused              []string
	}{
		{"playing, no pause", "Playing", "CanPause", []string{"Pause", "PlayPause"}},
		{"playing, no play", "Playing", "CanPlay", nil},
		{"paused, no play", "Paused", "CanPlay", []string{"Play", "PlayPause"}},
		{"paused, no pause", "Paused", "CanPause", nil},
		{"stopped, no play", "Stopped", "CanPlay", []string{"Play", "PlayPause"}},
		{"stopped, no pause", "Stopped", "CanPause", []string{"Pause"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bus := dbustest.Start(t)
			vlc := startFakePlayer(t, bus, vlcID, "First", tc.status, with(tc.cannot, false))
			c, _ := serveMedia1(t, bus, startService(t, bus), announcePace)
			requireRefused(t, c, vlc, []string{"Play", "Pause", "PlayPause"}, tc.refused)
		})
	}
	t.Run("not told", func(t *testing.T) {
		bus := dbustest.Start(t)
		vlc := startFakePlayer(t, bus, vlcID, "First", "Playing", without("CanPlay", "CanPause"))
		c, _ := serveMedia1(t, bus, startService(t, bus), announcePace)
		requireRefused(t, c, vlc, []string{"Play", "Pause", "PlayPause"}, nil)
	})
}

func TestAPositionPastTheEndIsMalformed(t *testing.T) {
	bus := dbustest.Start(t)
	vlc := startFakePlayer(t, bus, vlcID, "First", "Playing")
	svc := startService(t, bus)
	c, _ := serveMedia1(t, bus, svc, announcePace)
	if err := c.SetPosition(t.Context(), "", 2*time.Minute+time.Millisecond); !errors.Is(err, dbusx.ErrInvalidArgs) || !strings.Contains(err.Error(), "2m0s") {
		t.Errorf("past the end = %v, want ErrInvalidArgs saying how long the track is", err)
	}
	if calls := vlc.Calls(); len(calls) != 0 {
		t.Errorf("the player was asked %q", calls)
	}
	if err := c.SetPosition(t.Context(), "", 2*time.Minute); err != nil {
		t.Errorf("the end itself: %v", err)
	}
	setTrack(vlc, "Live", "/t/2")
	untilActive(t, svc, "a track of unknown length", func(p Player) bool { return p.Title == "Live" })
	if err := c.SetPosition(t.Context(), "", time.Hour); err != nil {
		t.Errorf("in a track of unknown length: %v", err)
	}
}
