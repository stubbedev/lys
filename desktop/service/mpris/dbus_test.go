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
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/godbus/prop"
	"github.com/stubbedev/lys/lib/waittest"
)

const (
	vlcID     = BusNamePrefix + "vlc"
	spotifyID = BusNamePrefix + "spotify"
	ghostID   = BusNamePrefix + "ghost"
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

func without(names ...string) func(map[string]*prop.Prop) {
	return func(player map[string]*prop.Prop) {
		for _, name := range names {
			delete(player, name)
		}
	}
}

func with(name string, value any) func(map[string]*prop.Prop) {
	return func(player map[string]*prop.Prop) { player[name].Value = value }
}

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
		fake   *fakePlayer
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
	vlc.props.SetMust(PlayerIface, "Position", int64(9_000_000))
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

func TestAPlayerThatCannotIsUnavailableAndNotAsked(t *testing.T) {
	for _, tc := range []struct {
		name    string
		player  func(map[string]*prop.Prop)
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
			for _, control := range controlsOf(c) {
				before := len(vlc.Calls())
				err := control.run(t.Context(), "")
				asked := len(vlc.Calls()) > before
				if refused := slices.Contains(tc.refused, control.name); refused != errors.Is(err, dbusx.ErrUnavailable) || refused == asked || !refused && err != nil {
					t.Errorf("%s = %v, the player asked: %v; want it refused: %v", control.name, err, asked, refused)
				}
			}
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
	vlc.failWith(dbusx.InvalidArgs("the tape is torn"))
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
	vlc.props.SetMust(PlayerIface, "PlaybackStatus", "Paused")
	if got := next("the pause"); got.All[0].State != StatePaused {
		t.Errorf("the pause is told as %+v", got)
	}
	vlc.props.SetMust(RootIface, "Identity", "Renamed")
	if got := next("the new name"); got.All[0].Identity != "Renamed" || got.All[0].Title != "First" {
		t.Errorf("the new name is told as %+v", got)
	}
	if _, err := vlc.conn.ReleaseName(vlcID); err != nil {
		t.Fatal(err)
	}
	if got := next("the player leaving"); len(got.All) != 0 || got.Active != "" {
		t.Errorf("a player leaving is told as %+v", got)
	}
}

func setTrack(p *fakePlayer, title, id string) {
	p.props.SetMust(PlayerIface, "Metadata", map[string]dbus.Variant{
		"xesam:title":   dbus.MakeVariant(title),
		"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath(id)),
	})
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
		vlc.props.SetMust(PlayerIface, "Position", int64(i)*1_000_000)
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
		vlc.props.SetMust(PlayerIface, "Volume", float64(i)/64)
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

// countedPlayer counts how often each of its interfaces is read.
type countedPlayer struct {
	mu    sync.Mutex
	name  string
	title string
	reads map[string]int
}

func (p *countedPlayer) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reads[iface]++
	if iface == RootIface {
		return map[string]dbus.Variant{"Identity": dbus.MakeVariant(p.name)}, nil
	}
	return map[string]dbus.Variant{"Metadata": dbus.MakeVariant(map[string]dbus.Variant{"xesam:title": dbus.MakeVariant(p.title)})}, nil
}

func (p *countedPlayer) now(name, title string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.name, p.title = name, title
}

func TestAChangeReadsOnlyTheInterfaceItIsOf(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	player := &countedPlayer{name: "One", title: "A", reads: map[string]int{}}
	if err := conn.Export(player, ObjectPath, dbusx.PropertiesInterface); err != nil {
		t.Fatal(err)
	}
	dbusxtest.Own(t, conn, vlcID)
	svc := startService(t, bus)
	announce := func(iface string) {
		emitChanged(t, conn, dbusx.ChangedProperties{Interface: iface, Changed: map[string]dbus.Variant{}, Invalidated: []string{}})
	}
	player.now("One", "B")
	announce(PlayerIface)
	waittest.Until(t, func() bool { p, _ := svc.Active(); return p.Title == "B" && p.Identity == "One" }, "the new title")
	player.now("Two", "B")
	announce(RootIface)
	waittest.Until(t, func() bool { p, _ := svc.Active(); return p.Identity == "Two" && p.Title == "B" }, "the new name")
	player.mu.Lock()
	defer player.mu.Unlock()
	if player.reads[RootIface] != 2 || player.reads[PlayerIface] != 2 {
		t.Errorf("a new title and a new name read %v, want each interface twice: once at first and once for its change", player.reads)
	}
}
