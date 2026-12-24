package lock

import (
	"context"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/lockview"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/mpris2"
	"github.com/stubbedev/lys/lib/mpris2/mpristest"
	"github.com/stubbedev/lys/lib/sockdir"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/upower"
	"github.com/stubbedev/lys/lib/upower/upowertest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/login/internal/fprint"
)

type loopQueue chan func()

func (q loopQueue) Invoke(fn func()) { q <- fn }

func (q loopQueue) next(t *testing.T, what string) {
	t.Helper()
	waittest.For(t, q, what)()
}

func startPlayer(t *testing.T, bus *dbustest.Bus, name, title, status string) *mpristest.Player {
	t.Helper()
	return mpristest.Start(t, bus.Conn(t), name, mpristest.Properties{
		"PlaybackStatus": status,
		"Metadata": mpristest.Metadata(map[string]any{
			"xesam:title":  title,
			"xesam:artist": []string{"Miles Davis"},
			"mpris:artUrl": "file:///covers/kind%20of%20blue.png",
		}),
	})
}

func awaitCalls(t *testing.T, p *mpristest.Player, want []string) {
	t.Helper()
	waittest.Until(t, func() bool { return slices.Equal(p.Calls(), want) }, fmt.Sprintf("the player calls %v", want))
}

type mediaSeen struct {
	np nowPlaying
	ok bool
}

func awaitMedia(t *testing.T, loop loopQueue, seen chan mediaSeen, what string, done func(mediaSeen) bool) {
	t.Helper()
	var last mediaSeen
	for {
		after := fmt.Sprintf("%s after %+v", what, last)
		loop.next(t, after)
		if last = waittest.For(t, seen, after); done(last) {
			return
		}
	}
}

func TestTheSessionsPlayerReachesTheLockAndItsButtons(t *testing.T) {
	bus := dbustest.Session(t)
	name := mpris2.BusNamePrefix + "fake"
	player := startPlayer(t, bus, name, "Blue in Green", "Playing")
	loop := make(loopQueue, 8)
	watches := &busWatches{invoke: loop.Invoke}
	media := newSessionMedia(watches, config.Defaults().Media)
	seen := make(chan mediaSeen, 8)
	stop := media.Watch(func(np nowPlaying, ok bool) { seen <- mediaSeen{np, ok} })
	want := nowPlaying{bus: name, Title: "Blue in Green", Artist: "Miles Davis", ArtPath: "/covers/kind of blue.png", Playing: true, CanPlayPause: true, CanNext: true}
	awaitMedia(t, loop, seen, "the playing track", func(s mediaSeen) bool { return s.ok && s.np == want })
	media.PlayPause(name)
	media.Next(name)
	awaitCalls(t, player, []string{"PlayPause", "Next"})
	player.Set("PlaybackStatus", "Paused")
	awaitMedia(t, loop, seen, "the paused track", func(s mediaSeen) bool { return s.ok && !s.np.Playing })
	player.Set("CanPlay", false)
	awaitMedia(t, loop, seen, "a track that cannot be resumed", func(s mediaSeen) bool { return s.ok && !s.np.CanPlayPause })
	stop()
	watches.wait()
}

func TestNoPlayerShowsNoMediaRow(t *testing.T) {
	dbustest.Session(t)
	loop := make(loopQueue, 8)
	watches := &busWatches{invoke: loop.Invoke}
	media := newSessionMedia(watches, config.Defaults().Media)
	seen := make(chan mediaSeen, 8)
	stop := media.Watch(func(np nowPlaying, ok bool) { seen <- mediaSeen{np, ok} })
	loop.next(t, "first snapshot")
	if got := <-seen; got.ok {
		t.Errorf("no player on the bus shows %+v", got.np)
	}
	stop()
	watches.wait()
}

func TestAStoppedWatchPostsNothing(t *testing.T) {
	bus := dbustest.Session(t)
	startPlayer(t, bus, mpris2.BusNamePrefix+"fake", "Blue in Green", "Playing")
	loop := make(loopQueue, 8)
	watches := &busWatches{invoke: loop.Invoke}
	media := newSessionMedia(watches, config.Defaults().Media)
	stop := media.Watch(func(nowPlaying, bool) { t.Error("a stopped watch reached the lock") })
	stop()
	watches.wait()
	for len(loop) > 0 {
		(<-loop)()
	}
}

type batterySeen struct {
	level lockview.BatteryLevel
	ok    bool
}

func watchBattery(t *testing.T, dial busDial) (chan batterySeen, loopQueue, func()) {
	t.Helper()
	loop := make(loopQueue, 8)
	watches := &busWatches{invoke: loop.Invoke}
	seen := make(chan batterySeen, 8)
	stop := watches.battery(dial)(func(l lockview.BatteryLevel, ok bool) { seen <- batterySeen{l, ok} })
	return seen, loop, func() { stop(); watches.wait() }
}

// dialThe starts a private bus, which the lock dials as its system bus:
// the lock reads UPower with nothing but a bus, no session service of its
// own.
func dialThe(bus *dbustest.Bus) busDial {
	return func(context.Context) (*dbus.Conn, error) { return dbus.Connect(bus.Address) }
}

func TestTheBatteryFollowsUPowersBattery(t *testing.T) {
	bus := dbustest.Start(t)
	fake := upowertest.Serve(t, bus.Conn(t))
	fake.Add(t, upowertest.BatteryPath, upowertest.Battery(57.4, upower.StateDischarging))
	seen, loop, stop := watchBattery(t, dialThe(bus))
	defer stop()
	loop.next(t, "the first reading")
	if got := <-seen; !got.ok || got.level != (lockview.BatteryLevel{Percent: 57}) {
		t.Fatalf("first reading %+v %v", got.level, got.ok)
	}
	fake.Set(t, upowertest.BatteryPath, map[string]any{"Percentage": 58.0, "State": uint32(upower.StateCharging)})
	loop.next(t, "the charging reading")
	if got := <-seen; !got.ok || got.level != (lockview.BatteryLevel{Percent: 58, Charging: true}) {
		t.Fatalf("charging reading %+v %v", got.level, got.ok)
	}
}

func TestADesktopWithoutABatteryShowsNone(t *testing.T) {
	bus := dbustest.Start(t)
	fake := upowertest.Serve(t, bus.Conn(t))
	fake.Add(t, upowertest.LinePowerPath, upowertest.LinePower(true))
	seen, loop, stop := watchBattery(t, dialThe(bus))
	defer stop()
	loop.next(t, "the first reading")
	if got := <-seen; got.ok {
		t.Errorf("no battery shows %+v", got.level)
	}
}

// TestABusWithoutUPowerShowsNoBattery is the other half: a machine whose
// battery UPower cannot report shows none, not a level of its own.
func TestABusWithoutUPowerShowsNoBattery(t *testing.T) {
	bus := dbustest.Start(t)
	seen, loop, stop := watchBattery(t, dialThe(bus))
	defer stop()
	loop.next(t, "the first reading")
	if got := <-seen; got.ok {
		t.Errorf("a bus without UPower shows %+v", got.level)
	}
}

func TestWithoutFprintdNoResultReachesTheLock(t *testing.T) {
	bus := dbustest.Start(t)
	bus.UseAsSystemBus(t)
	loop := make(loopQueue, 8)
	watches := &busWatches{invoke: loop.Invoke}
	watches.fingerprint("ada")(func(r fprint.Result) { t.Errorf("result %v without fprintd", r) })
	watches.wait()
	if len(loop) != 0 {
		t.Error("a bus without fprintd posted to the lock")
	}
}

func TestStoppingAWatchEndsItsDialOfASilentBus(t *testing.T) {
	sock := filepath.Join(sockdir.Dir(t), "silent")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	t.Setenv(dbusx.SystemBusEnv, "unix:path="+sock)
	t.Setenv(dbusx.SessionBusEnv, "unix:path="+sock)
	watches := &busWatches{invoke: func(func()) { t.Error("a silent bus posted to the lock") }}
	stopFingerprint := watches.fingerprint("ada")(func(fprint.Result) {})
	stopMedia := newSessionMedia(watches, config.MediaConfig{}).Watch(func(nowPlaying, bool) {})
	stopFingerprint()
	stopMedia()
	ended := make(chan struct{})
	go func() {
		watches.wait()
		close(ended)
	}()
	waittest.For(t, ended, "the stopped watches to stop dialling a silent bus")
}
