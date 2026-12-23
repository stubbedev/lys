package dbusx_test

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/dbusx/dbusxtest"
	"github.com/stubbedev/lys/lib/testbuild"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestAReadOfAnOlderPublishedValueIsAnsweredBeforeTheChange(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	on := dbusx.NewPublished(dbusx.Plain[bool]("On"), false)
	wire, held := dbusxtest.ServeHolding(t, bus, conn, dbusx.Service{Name: name, Path: path, Interface: iface, Published: []dbusx.PublishedProperty{on}}, "On", dbusx.Serve)
	wire.RequireReadAnsweredFirst(t, held, iface,
		func() error { on.Set(true); return nil },
		func() bool { return on.Wire() == true },
		false, true)
}

func TestAPublishedValueIsAnnouncedOnlyWhenItChanges(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	list := dbusx.NewPublished(dbusx.Plain[[]string]("List"), []string{"a"})
	any := dbusx.NewPublished(dbusx.Plain[dbus.Variant]("Any"), dbus.MakeVariant([]string{"a"}))
	list.Set([]string{"b"})
	release, err := dbusx.Serve(conn, dbusx.Service{Name: name, Path: path, Interface: iface, Published: []dbusx.PublishedProperty{list, any}})
	if err != nil {
		t.Fatal(err)
	}
	wire := dbusxtest.DialWire(t, bus, conn.Names()[0], path, "List")
	list.Set([]string{"b"})
	any.Set(dbus.MakeVariant([]string{"a"}))
	list.Set([]string{"b", "c"})
	wire.Require(t, `signal ["b", "c"]`)
	list.Set([]string{"b", "c"})
	list.Set([]string{})
	wire.Require(t, `signal ["b", "c"]`, `signal @as []`)
	release()
	list.Set([]string{"unannounced"})
	if err := conn.BusObject().Call("org.freedesktop.DBus.GetId", 0).Err; err != nil {
		t.Fatal(err)
	}
	if release, err = dbusx.Serve(conn, dbusx.Service{Name: name, Path: path, Interface: iface, Published: []dbusx.PublishedProperty{list}}); err != nil {
		t.Fatalf("serve the property again: %v", err)
	}
	defer release()
	list.Set([]string{"again"})
	wire.Require(t, `signal ["b", "c"]`, `signal @as []`, `signal ["again"]`)
}

func TestAPropertyExportedLateIsAnnouncedAsItIs(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	list := dbusx.NewPublished(dbusx.Plain[[]string]("List"), []string{"a"})
	wire := dbusxtest.DialWire(t, bus, conn.Names()[0], path, "List")
	list.Announce()
	release, err := dbusx.Serve(conn, dbusx.Service{Name: name, Path: path, Interface: iface, Published: []dbusx.PublishedProperty{list}})
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	list.Announce()
	wire.Require(t, `signal ["a"]`)
	list.Set([]string{"b"})
	wire.Require(t, `signal ["a"]`, `signal ["b"]`)
}

func TestATrackedPropertyFollowsItsTicksUntilTheyEnd(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	now := dbustest.Var[string]{}
	now.Store("a")
	ticks := make(chan struct{})
	name := dbusx.NewPublished(dbusx.Plain[string]("Name"), "")
	wait := name.Track(ticks, now.Load)
	if _, err := dbusx.Serve(conn, dbusx.Service{Name: "dev.stubbe.lys.Test1", Path: path, Interface: iface, Published: []dbusx.PublishedProperty{name}}); err != nil {
		t.Fatal(err)
	}
	if name.Wire() != "a" {
		t.Errorf("before a tick it is %v, want the value then", name.Wire())
	}
	wire := dbusxtest.DialWire(t, bus, conn.Names()[0], path, "Name")
	now.Store("b")
	ticks <- struct{}{}
	wire.Require(t, `signal "b"`)
	close(ticks)
	wait()
}

func TestAPublishedPropertyIsExportedOnceAndUnderOneName(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	on, spare := dbusx.NewPublished(dbusx.Plain[bool]("On"), false), dbusx.NewPublished(dbusx.Plain[bool]("Spare"), false)
	published := func(p ...dbusx.PublishedProperty) dbusx.Interface {
		return dbusx.Interface{Name: iface, Published: p}
	}
	unexport, err := dbusx.Export(conn, path, published(on))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dbusx.Export(conn, "/dev/stubbe/lys/Elsewhere", published(spare, on)); err == nil || !strings.Contains(err.Error(), iface+".On") {
		t.Errorf("exporting a property twice = %v, want an error naming it", err)
	}
	if _, err := dbusx.Export(conn, "/dev/stubbe/lys/Elsewhere", dbusx.Interface{Name: iface, Properties: dbusx.Getters{"Spare": func() any { return true }}, Published: []dbusx.PublishedProperty{spare}}); err == nil || !strings.Contains(err.Error(), "Spare") {
		t.Errorf("two properties of one name = %v, want an error naming it", err)
	}
	unexport()
	again, err := dbusx.Export(conn, path, published(on, spare))
	if err != nil {
		t.Fatalf("a failed export left a property taken: %v", err)
	}
	again()
}

func exportPaced(t *testing.T, conn *dbus.Conn, pace time.Duration, properties ...dbusx.PublishedProperty) {
	t.Helper()
	unexport, err := dbusx.Export(conn, path, dbusx.Interface{Name: iface, Published: properties, Pace: pace})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unexport)
}

func TestChangesWithinThePaceAreReadAtOnceAndNotAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn, client := bus.Conn(t), bus.Conn(t)
	n := dbusx.NewPublished(dbusx.Plain[int32]("N"), 0)
	exportPaced(t, conn, time.Hour, n)
	signals, _ := dbusxtest.Signals(t, client, 100, dbus.WithMatchObjectPath(path))
	for i := range int32(60) {
		n.Set(i + 1)
	}
	first := waittest.For(t, signals, "the first change announced")
	if changed := first.Body[1].(map[string]dbus.Variant); changed["N"].Value() != int32(1) {
		t.Errorf("announced %v first, want 1", changed)
	}
	if got, err := dbusx.Get[int32](t.Context(), client.Object(conn.Names()[0], path), iface, "N"); err != nil || got != 60 {
		t.Errorf("read %d, %v; want the newest value, 60", got, err)
	}
	if len(signals) > 0 {
		t.Errorf("60 changes within the pace were announced %d times more", len(signals))
	}
}

func TestTheLastOfChangesWithinThePaceIsAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	n := dbusx.NewPublished(dbusx.Plain[int32]("N"), 0)
	exportPaced(t, conn, 20*time.Millisecond, n)
	signals, _ := dbusxtest.Signals(t, bus.Conn(t), 100, dbus.WithMatchObjectPath(path))
	for last := int32(10); last <= 20; last += 10 {
		for i := last - 9; i <= last; i++ {
			n.Set(i)
		}
		for announced := int32(0); announced != last; {
			announced = waittest.For(t, signals, "the last change announced").Body[1].(map[string]dbus.Variant)["N"].Value().(int32)
		}
	}
}

func TestPropertiesPublishedTogetherAreAnnouncedTogether(t *testing.T) {
	for _, pace := range []time.Duration{0, time.Hour} {
		bus := dbustest.Start(t)
		conn := bus.Conn(t)
		a, b, c := dbusx.NewPublished(dbusx.Plain[int32]("A"), 0), dbusx.NewPublished(dbusx.Plain[int32]("B"), 0), dbusx.NewPublished(dbusx.Plain[int32]("C"), 0)
		dbusx.Publish(a.To(1), b.To(1), c.To(1))
		exportPaced(t, conn, pace, a, b, c)
		signals, _ := dbusxtest.Signals(t, bus.Conn(t), 10, dbus.WithMatchObjectPath(path))
		dbusx.Publish(a.To(1), b.To(1), c.To(1))
		dbusx.Publish(a.To(2), b.To(1), c.To(3))
		changed := waittest.For(t, signals, "the change announced").Body[1].(map[string]dbus.Variant)
		if len(changed) != 2 || changed["A"].Value() != int32(2) || changed["C"].Value() != int32(3) {
			t.Errorf("with a pace of %v: announced %v, want A 2 and C 3", pace, changed)
		}
	}
}

type handWritten struct {
	changes *dbusx.PropertyChanges
	mu      sync.Mutex
	value   wireLevel
}

func (s *handWritten) get() any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.value
}

func (s *handWritten) set(l level) {
	wire := levelProperty.Encode(l)
	s.changes.Announce(path, iface, func() map[string]any {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.value == wire {
			return nil
		}
		s.value = wire
		return map[string]any{levelProperty.Name: wire}
	})
}

func allocsPerChange(t *testing.T, serve func(*dbus.Conn) (set func(level))) (unchanged, changed float64) {
	t.Helper()
	bus := dbustest.Start(t)
	set := serve(bus.Conn(t))
	signals, _ := dbusxtest.Signals(t, bus.Conn(t), 1, dbus.WithMatchObjectPath(path))
	n := 0
	unchanged = testing.AllocsPerRun(100, func() { set(at(0)) })
	changed = testing.AllocsPerRun(200, func() {
		n++
		set(at(n % 100))
		<-signals
	})
	return unchanged, changed
}

func TestPublishingAllocatesNoMoreThanAHandWrittenServer(t *testing.T) {
	if !testbuild.AllocBudgetsHold {
		t.Skip("the build's instrumentation allocates")
	}
	byHandUnchanged, byHandChanged := allocsPerChange(t, func(conn *dbus.Conn) func(level) {
		s := &handWritten{changes: dbusx.OrderPropertyChanges(conn, func(err error) { t.Error(err) }), value: levelProperty.Encode(at(0))}
		if _, err := dbusx.Serve(conn, dbusx.Service{Name: name, Path: path, Interface: iface, Properties: dbusx.Getters{levelProperty.Name: s.get}}); err != nil {
			t.Fatal(err)
		}
		return s.set
	})
	unchanged, changed := allocsPerChange(t, func(conn *dbus.Conn) func(level) {
		p := dbusx.NewPublished(levelProperty, at(0))
		if _, err := dbusx.Serve(conn, dbusx.Service{Name: name, Path: path, Interface: iface, Published: []dbusx.PublishedProperty{p}}); err != nil {
			t.Fatal(err)
		}
		return p.Set
	})
	t.Logf("allocations by hand %v unchanged and %v changed, published %v and %v", byHandUnchanged, byHandChanged, unchanged, changed)
	if unchanged > byHandUnchanged || changed > byHandChanged {
		t.Errorf("publishing allocates %v for an unchanged and %v for a changed value, a hand-written server %v and %v", unchanged, changed, byHandUnchanged, byHandChanged)
	}
}
