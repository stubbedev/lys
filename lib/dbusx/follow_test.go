package dbusx_test

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

type level struct {
	Percent int
	Until   time.Time
}

type wireLevel struct {
	Percent byte
	Until   int64
}

var errTooHigh = errors.New("a level is at most 100")

var levelProperty = dbusx.Property[level, wireLevel]{
	Name:   "Level",
	Encode: func(l level) wireLevel { return wireLevel{Percent: byte(l.Percent), Until: l.Until.Unix()} },
	Decode: func(w wireLevel) (level, error) {
		if w.Percent > 100 {
			return level{}, errTooHigh
		}
		return level{Percent: int(w.Percent), Until: time.Unix(w.Until, 0)}, nil
	},
}

func at(percent int) level { return level{Percent: percent, Until: time.Unix(60, 0)} }

type levels struct {
	level *dbusx.Published[level, wireLevel]
	on    *dbusx.Published[bool, bool]
	stop  func()
}

func serveLevels(t *testing.T, conn *dbus.Conn, initial level) *levels {
	t.Helper()
	l := &levels{level: dbusx.NewPublished(levelProperty, initial), on: dbusx.NewPublished(dbusx.Plain[bool]("On"), false)}
	release, err := dbusx.Serve(conn, dbusx.Service{Name: name, Path: path, Interface: iface, Published: []dbusx.PublishedProperty{l.level, l.on}})
	if err != nil {
		t.Fatal(err)
	}
	l.stop = release
	return l
}

type told struct {
	t      *testing.T
	events chan string
}

func (f told) level(l level) { f.events <- fmt.Sprintf("level %d until %d", l.Percent, l.Until.Unix()) }

func (f told) on(on bool) { f.events <- fmt.Sprintf("on %v", on) }

func (f told) failed(err error) {
	if errors.Is(err, dbusx.ErrNotRunning) {
		f.events <- "not running"
		return
	}
	f.events <- "failed: " + err.Error()
}

func (f told) require(want ...string) {
	f.t.Helper()
	var got []string
	for range want {
		got = append(got, waittest.For(f.t, f.events, "the next of "+strings.Join(want, ", ")))
	}
	if !slices.Equal(got, want) {
		f.t.Fatalf("the follower was told %q, want %q", got, want)
	}
}

func (f told) requireNothing(what string) {
	f.t.Helper()
	select {
	case event := <-f.events:
		f.t.Fatalf("%s: the follower was told %q", what, event)
	default:
	}
}

func followLevel(t *testing.T, conn *dbus.Conn) told {
	t.Helper()
	f := told{t: t, events: make(chan string, 64)}
	watch, err := dbusx.Follow(t.Context(), dbusx.NewRemote(conn, testAddress), levelProperty, f.level, f.failed)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := watch.Stop(); err != nil && !errors.Is(err, dbusx.ErrDisconnected) {
			t.Error(err)
		}
	})
	return f
}

func TestReadIsThePublishedValue(t *testing.T) {
	bus := dbustest.Start(t)
	l := serveLevels(t, bus.Conn(t), at(20))
	remote := dbusx.NewRemote(bus.Conn(t), testAddress)
	if got, err := dbusx.Read(t.Context(), remote, levelProperty); err != nil || got != at(20) {
		t.Fatalf("Level = %v, %v", got, err)
	}
	l.level.Set(at(120))
	if _, err := dbusx.Read(t.Context(), remote, levelProperty); !errors.Is(err, errTooHigh) || !strings.Contains(err.Error(), iface+".Level") {
		t.Errorf("a level out of range = %v, want an error naming the property", err)
	}
	if _, err := dbusx.Read(t.Context(), remote, dbusx.Plain[string]("Level")); err == nil {
		t.Error("a level was read as a string")
	}
}

func TestAFollowerIsToldTheValueAndEachChangeOnce(t *testing.T) {
	bus := dbustest.Start(t)
	l := serveLevels(t, bus.Conn(t), at(20))
	f := followLevel(t, bus.Conn(t))
	f.require("level 20 until 60")
	l.level.Set(at(20))
	l.on.Set(true)
	l.level.Set(at(30))
	f.require("level 30 until 60")
	l.level.Set(at(30))
	l.level.Set(at(40))
	f.require("level 40 until 60")
	f.requireNothing("after the last change")
}

func TestAFollowerReadsAgainWhenTheServiceReturns(t *testing.T) {
	bus := dbustest.Start(t)
	f := followLevel(t, bus.Conn(t))
	f.require("not running")
	first := serveLevels(t, bus.Conn(t), at(20))
	f.require("level 20 until 60")
	first.stop()
	f.require("not running")
	second := serveLevels(t, bus.Conn(t), at(20))
	f.require("level 20 until 60")
	second.level.Set(at(50))
	f.require("level 50 until 60")
	f.requireNothing("after the service returned")
}

// A follower busy while the service leaves and comes back twice reads what the
// last one has as the first is announced, and is not then told that the first
// left.
func TestAServiceThatLeftBeforeTheValueReadIsNotToldAsGone(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	l := serveLevels(t, conn, at(20))
	f := told{t: t, events: make(chan string, 64)}
	busy, handled := make(chan struct{}), make(chan struct{})
	first := true
	watch, err := dbusx.Follow(t.Context(), dbusx.NewRemote(bus.Conn(t), testAddress), levelProperty, func(v level) {
		if first {
			first = false
			close(busy)
			<-handled
		}
		f.level(v)
	}, f.failed)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := watch.Stop(); err != nil && !errors.Is(err, dbusx.ErrDisconnected) {
			t.Error(err)
		}
	})
	waittest.For(t, busy, "the first value")
	for _, percent := range []int{30, 40} {
		l.stop()
		l = serveLevels(t, conn, at(percent))
	}
	close(handled)
	f.require("level 20 until 60", "not running", "level 40 until 60")
	l.level.Set(at(50))
	f.require("level 50 until 60")
}

func TestAFollowerIsToldWhatItCannotUnderstandAndKeepsFollowing(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	l := serveLevels(t, conn, at(20))
	f := followLevel(t, bus.Conn(t))
	f.require("level 20 until 60")
	l.level.Set(at(120))
	if event := waittest.For(t, f.events, "the level out of range"); !strings.HasPrefix(event, "failed: ") || !strings.Contains(event, iface+".Level: "+errTooHigh.Error()) {
		t.Errorf("a level out of range was told as %q", event)
	}
	for what, body := range map[string][]any{
		"another type":    {iface, map[string]dbus.Variant{"Level": dbus.MakeVariant("high")}, []string{}},
		"no changed map":  {iface, "changed", []string{}},
		"no value at all": {iface},
	} {
		if err := conn.Emit(path, dbusx.PropertiesChanged.Name(), body...); err != nil {
			t.Fatal(err)
		}
		if event := waittest.For(t, f.events, what); !strings.HasPrefix(event, "failed: ") || !strings.Contains(event, "PropertiesChanged") {
			t.Errorf("%s was told as %q", what, event)
		}
	}
	l.level.Set(at(30))
	f.require("level 30 until 60")
}

func TestAFollowedPropertyTheServiceLacksIsAFailure(t *testing.T) {
	bus := dbustest.Start(t)
	serveLevels(t, bus.Conn(t), at(20))
	f := told{t: t, events: make(chan string, 8)}
	watch, err := dbusx.Follow(t.Context(), dbusx.NewRemote(bus.Conn(t), testAddress), dbusx.Plain[bool]("Missing"), f.on, f.failed)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = watch.Stop() }()
	if event := waittest.For(t, f.events, "the failure"); !strings.HasPrefix(event, "failed: ") || !strings.Contains(event, iface+".Missing") {
		t.Errorf("a missing property was told as %q", event)
	}
}

func TestOnlyTheFollowedPropertyIsHandled(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	l := serveLevels(t, conn, at(20))
	f := followLevel(t, bus.Conn(t))
	f.require("level 20 until 60")
	changed := map[string]dbus.Variant{"Level": dbus.MakeVariant(wireLevel{99, 60})}
	for _, other := range []struct {
		path   dbus.ObjectPath
		signal string
		body   []any
	}{
		{path, dbusx.PropertiesChanged.Name(), []any{iface, map[string]dbus.Variant{"On": dbus.MakeVariant(true)}, []string{}}},
		{path, dbusx.PropertiesChanged.Name(), []any{"org.example.Other", changed, []string{}}},
		{"/org/example/Other", dbusx.PropertiesChanged.Name(), []any{iface, changed, []string{}}},
		{path, iface + ".Changed", []any{iface, changed, []string{}}},
	} {
		if err := conn.Emit(other.path, other.signal, other.body...); err != nil {
			t.Fatal(err)
		}
	}
	l.level.Set(at(30))
	f.require("level 30 until 60")
}

func TestAPropertyOfAnyTypeIsFollowedAsAVariant(t *testing.T) {
	bus := dbustest.Start(t)
	property := dbusx.Plain[dbus.Variant]("Any")
	published := dbusx.NewPublished(property, dbus.MakeVariant("a"))
	release, err := dbusx.Serve(bus.Conn(t), dbusx.Service{Name: name, Path: path, Interface: iface, Published: []dbusx.PublishedProperty{published}})
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	values := dbusxtest.Following(t, func(ctx context.Context, handle func(dbus.Variant), failed func(error)) (*dbusx.Watch, error) {
		return dbusx.Follow(ctx, dbusx.NewRemote(bus.Conn(t), testAddress), property, handle, failed)
	})
	if got := waittest.For(t, values, "the value now"); got.Value() != "a" {
		t.Errorf("following starts with %v, want a", got)
	}
	published.Set(dbus.MakeVariant(uint32(2)))
	if got := waittest.For(t, values, "the value announced"); got.Value() != uint32(2) {
		t.Errorf("announced %v, want 2", got)
	}
}

func TestAnotherPeersAnnouncementIsNotFollowed(t *testing.T) {
	bus := dbustest.Start(t)
	l := serveLevels(t, bus.Conn(t), at(20))
	f := followLevel(t, bus.Conn(t))
	f.require("level 20 until 60")
	forged := dbusx.ChangedProperties{Interface: iface, Changed: map[string]dbus.Variant{"Level": dbus.MakeVariant(wireLevel{99, 60})}, Invalidated: []string{}}
	stranger := bus.Conn(t)
	if err := dbusxtest.EmitPropertiesChanged(stranger, path, forged); err != nil {
		t.Fatal(err)
	}
	if err := dbustest.RoundTrip(stranger); err != nil {
		t.Fatal(err)
	}
	l.level.Set(at(30))
	f.require("level 30 until 60")
}

func TestNoValueOlderThanTheOneReadIsHandled(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	var percent atomic.Uint32
	percent.Store(20)
	held := dbusxtest.Hold(func() any { return wireLevel{byte(percent.Load()), 60} })
	percent.Store(30)
	release, err := dbusx.Serve(conn, dbusx.Service{Name: name, Path: path, Interface: iface, Properties: dbusx.Getters{"Level": held.Get}})
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	announce := func(percent byte) {
		t.Helper()
		if err := dbusxtest.EmitPropertiesChanged(conn, path, dbusx.ChangedProperties{Interface: iface, Changed: map[string]dbus.Variant{"Level": dbus.MakeVariant(wireLevel{percent, 60})}, Invalidated: []string{}}); err != nil {
			t.Fatal(err)
		}
	}
	f := followLevel(t, bus.Conn(t))
	held.AwaitRead(t)
	announce(10)
	held.Release()
	f.require("level 30 until 60")
	announce(40)
	f.require("level 40 until 60")
}

func TestStoppingAFollowerDoesNotWaitForItsRead(t *testing.T) {
	bus := dbustest.Start(t)
	held := dbusxtest.Hold(func() any { return wireLevel{} })
	release, err := dbusx.Serve(bus.Conn(t), dbusx.Service{Name: name, Path: path, Interface: iface, Properties: dbusx.Getters{"Level": held.Get}})
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	defer held.Release()
	f := told{t: t, events: make(chan string, 8)}
	watch, err := dbusx.Follow(t.Context(), dbusx.NewRemote(bus.Conn(t), testAddress), levelProperty, f.level, f.failed)
	if err != nil {
		t.Fatal(err)
	}
	held.AwaitRead(t)
	stopped := make(chan error, 1)
	go func() { stopped <- watch.Stop() }()
	if err := waittest.For(t, stopped, "the follower to stop while its read is held"); err != nil {
		t.Error(err)
	}
	f.requireNothing("a stopped follower")
}

func TestTheDescriptorsOfAnAnnouncementAreClosed(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	serveLevels(t, conn, at(20))
	f := followLevel(t, bus.Conn(t))
	f.require("level 20 until 60")
	pipe := dbustest.NewPipe(t)
	if err := dbusxtest.EmitPropertiesChanged(conn, path, dbusx.ChangedProperties{Interface: iface, Changed: map[string]dbus.Variant{
		"Level": dbus.MakeVariant(wireLevel{30, 60}), "Handle": dbus.MakeVariant(pipe.Write),
	}, Invalidated: []string{}}); err != nil {
		t.Fatal(err)
	}
	f.require("level 30 until 60")
	pipe.RequireEveryCopyClosed(t)
}

// A follower replaces a watch of the service's PropertiesChanged and of
// its name's owner on one goroutine: two match rules, and nothing sent
// or run while nothing changes.
func TestWhatFollowingCosts(t *testing.T) {
	for properties, follow := range map[string]func(*testing.T, dbusx.Remote, told) (*dbusx.Watch, error){
		"one property": func(t *testing.T, r dbusx.Remote, f told) (*dbusx.Watch, error) {
			return dbusx.Follow(t.Context(), r, levelProperty, f.level, f.failed)
		},
		"two properties": func(t *testing.T, r dbusx.Remote, f told) (*dbusx.Watch, error) {
			return dbusx.FollowAll(t.Context(), r, f.failed, dbusx.OnProperty(levelProperty, f.level), dbusx.OnProperty(dbusx.Plain[bool]("On"), func(bool) {}))
		},
	} {
		t.Run(properties, func(t *testing.T) {
			bus := dbustest.Start(t)
			l := serveLevels(t, bus.Conn(t), at(0))
			var sent, received atomic.Int64
			conn, err := dbus.Connect(bus.Address,
				dbus.WithOutgoingInterceptor(func(*dbus.Message) { sent.Add(1) }),
				dbus.WithIncomingInterceptor(func(m *dbus.Message) {
					if m.Type == dbus.TypeSignal && m.Headers[dbus.FieldInterface].Value() == dbusx.PropertiesInterface {
						received.Add(1)
					}
				}))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			sent.Store(0)
			received.Store(0)
			before := runtime.NumGoroutine()
			f := told{t: t, events: make(chan string, 64)}
			watch, err := follow(t, dbusx.NewRemote(conn, testAddress), f)
			if err != nil {
				t.Fatal(err)
			}
			f.require("level 0 until 60")
			if n := sent.Load(); n != 4 {
				t.Errorf("starting to follow sent %d messages, want 4: two match rules, the owner and the value", n)
			}
			waittest.Until(t, func() bool { return runtime.NumGoroutine() <= before+1 }, "the follower to run on one goroutine")
			if rules := dbustest.MatchRules(t, conn); len(rules) != 2 {
				t.Errorf("a follower holds the match rules %q, want 2", rules)
			}
			sent.Store(0)
			const changes = 20
			for i := 1; i <= changes; i++ {
				l.level.Set(at(i))
				l.level.Set(at(i))
				f.require(fmt.Sprintf("level %d until 60", i))
			}
			if s, r := sent.Load(), received.Load(); s != 0 || r != changes {
				t.Errorf("%d changes, each set twice, sent %d messages and brought %d signals, want none sent and one signal each", changes, s, r)
			}
			if err := watch.Stop(); err != nil {
				t.Error(err)
			}
			if rules := dbustest.MatchRules(t, conn); len(rules) != 0 {
				t.Errorf("a stopped follower left the match rules %q", rules)
			}
			waittest.Until(t, func() bool { return runtime.NumGoroutine() <= before }, "the follower's goroutine to end")
		})
	}
}

func TestReadAllReadsSeveralPropertiesAtOnce(t *testing.T) {
	bus := dbustest.Start(t)
	served := serveLevels(t, bus.Conn(t), at(40))
	t.Cleanup(served.stop)
	remote := dbusx.NewRemote(bus.Conn(t), testAddress)
	var read level
	on := true
	if err := dbusx.ReadAll(t.Context(), remote,
		dbusx.OnProperty(levelProperty, func(l level) { read = l }),
		dbusx.OnProperty(dbusx.Plain[bool]("On"), func(v bool) { on = v }),
	); err != nil || read != at(40) || on {
		t.Fatalf("ReadAll = %v with level %+v, on %v", err, read, on)
	}
	served.level.Set(at(101))
	err := dbusx.ReadAll(t.Context(), remote,
		dbusx.OnProperty(levelProperty, func(level) { t.Error("a value that does not decode was delivered") }),
		dbusx.OnProperty(dbusx.Plain[bool]("Missing"), func(bool) { t.Error("a property nothing serves was delivered") }),
	)
	if !errors.Is(err, errTooHigh) || !strings.Contains(err.Error(), "Missing") {
		t.Errorf("ReadAll = %v, want it to name the bad level and the missing property", err)
	}
}

func TestReadAllNeverStartsTheService(t *testing.T) {
	bus, started := activated(t)
	activatable := testAddress
	activatable.Activatable = true
	err := dbusx.ReadAll(t.Context(), dbusx.NewRemote(bus.Conn(t), activatable), dbusx.OnProperty(levelProperty, func(level) {}))
	requireOnly(t, err, dbusx.ErrNotRunning)
	if started() {
		t.Error("ReadAll started the service")
	}
}

type levelled struct {
	level level
	on    bool
}

var levelledRecord = dbusx.Record[levelled](func(l *levelled) []dbusx.Followed {
	return []dbusx.Followed{
		dbusx.OnProperty(levelProperty, func(v level) { l.level = v }),
		dbusx.OnProperty(dbusx.Plain[bool]("On"), func(on bool) { l.on = on }),
	}
})

func TestARecordIsReadAndFollowedWhole(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	served := serveLevels(t, conn, at(1))
	remote := dbusx.NewRemote(bus.Conn(t), dbusx.Address{Name: name, Path: path, Interface: iface})
	if got, err := levelledRecord.Read(t.Context(), remote); err != nil || got != (levelled{level: at(1)}) {
		t.Errorf("read %+v, %v", got, err)
	}
	f := told{t: t, events: make(chan string, 8)}
	watch, err := levelledRecord.Follow(t.Context(), remote, func(l levelled) { f.events <- fmt.Sprintf("%d %v", l.level.Percent, l.on) }, f.failed)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = watch.Stop() })
	f.require("1 false")
	dbusx.Publish(served.level.To(at(2)), served.on.To(true))
	f.require("2 true")
	dbusx.Publish(served.level.To(at(2)), served.on.To(true))
	dbusx.Publish(served.level.To(at(101)), served.on.To(false))
	if told := waittest.For(t, f.events, "the level refused"); !strings.Contains(told, errTooHigh.Error()) {
		t.Errorf("a level too high told %q", told)
	}
	dbusx.Publish(served.level.To(at(3)), served.on.To(false))
	f.require("3 false")
	served.stop()
	f.require("not running")
	if got, err := levelledRecord.Read(t.Context(), remote); !errors.Is(err, dbusx.ErrNotRunning) || got != (levelled{}) {
		t.Errorf("read %+v, %v from a stopped service", got, err)
	}
}
