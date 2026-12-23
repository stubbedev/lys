package dbusx_test

import (
	"context"
	"log"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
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
	if n := first.Body[1].(map[string]dbus.Variant)["N"].Value().(int32); n < 1 || n > 60 {
		t.Errorf("announced %d first, want one of the values set", n)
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

func TestAChangeCostsOneMessageAndAnUnchangedValueNothing(t *testing.T) {
	bus := dbustest.Start(t)
	var sent atomic.Int64
	conn, err := dbus.Connect(bus.Address, dbus.WithOutgoingInterceptor(func(*dbus.Message) { sent.Add(1) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	p := dbusx.NewPublished(levelProperty, at(0))
	exportPaced(t, conn, 0, p)
	signals, _ := dbusxtest.Signals(t, bus.Conn(t), 1, dbus.WithMatchObjectPath(path))
	const changes = 50
	before := sent.Load()
	for i := range changes {
		p.Set(at(i + 1))
		waittest.For(t, signals, "the change announced")
		p.Set(at(i + 1))
	}
	if got := sent.Load() - before; got != changes {
		t.Errorf("%d changes cost %d messages, want one each", changes, got)
	}
	if !testbuild.AllocBudgetsHold {
		return
	}
	if unchanged := testing.AllocsPerRun(100, func() { p.Set(at(changes)) }); unchanged != 0 {
		t.Errorf("setting the value it has allocates %v times", unchanged)
	}
}

const secondIface = "dev.stubbe.lys.Second1"

func exportHeld(t *testing.T, bus *dbustest.Bus, conn *dbus.Conn, on dbusx.PublishedProperty, others ...dbusx.Interface) (*dbusxtest.Wire, *dbusxtest.Held) {
	t.Helper()
	return dbusxtest.ExportHolding(t, bus, conn, path, dbusx.Interface{Name: iface, Published: []dbusx.PublishedProperty{on}}, "On", func(conn *dbus.Conn, served dbusx.Interface) (func(), error) {
		return dbusx.Export(conn, path, append(others, served)...)
	})
}

func TestChangesReturnWhileAReadIsHeldAndGoOutAfterItInOrder(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	on, second := dbusx.NewPublished(dbusx.Plain[bool]("On"), false), dbusx.NewPublished(dbusx.Plain[string]("On"), "")
	wire, held := exportHeld(t, bus, conn, on, dbusx.Interface{Name: secondIface, Published: []dbusx.PublishedProperty{second}})
	read := wire.ReadHeld(t, held, iface)
	for i := range 1000 {
		on.Set(i%2 == 0)
	}
	on.Set(true)
	second.Set("second")
	on.Set(false)
	on.Set(true)
	held.Release()
	if done := waittest.For(t, read.Done, "the read's reply"); done.Err != nil {
		t.Fatalf("read: %v", done.Err)
	}
	wire.Require(t, "reply false", "signal true", `signal "second"`)
}

func TestAValueThatCameBackBeforePeersSawAnotherIsNotAnnounced(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	on := dbusx.NewPublished(dbusx.Plain[bool]("On"), false)
	wire, held := exportHeld(t, bus, conn, on)
	read := wire.ReadHeld(t, held, iface)
	on.Set(true)
	on.Set(false)
	held.Release()
	waittest.For(t, read.Done, "the read's reply")
	wire.Require(t, "reply false")
	on.Set(true)
	wire.Require(t, "reply false", "signal true")
}

// holdSignals has conn's PropertiesChanged signals wait, from the first one
// on, until release; sending is told of the first.
func holdSignals(t *testing.T, bus *dbustest.Bus) (conn *dbus.Conn, sending <-chan struct{}, release func()) {
	t.Helper()
	began, gate := make(chan struct{}), make(chan struct{})
	var first, open sync.Once
	conn, err := dbus.Connect(bus.Address, dbus.WithOutgoingInterceptor(func(msg *dbus.Message) {
		if member, _ := msg.Headers[dbus.FieldMember].Value().(string); msg.Type == dbus.TypeSignal && member == "PropertiesChanged" {
			first.Do(func() { close(began) })
			<-gate
		}
	}))
	if err != nil {
		t.Fatal(err)
	}
	release = func() { open.Do(func() { close(gate) }) }
	t.Cleanup(func() {
		release()
		_ = conn.Close()
	})
	return conn, began, release
}

// requireNeverOlder waits for value last and fails unless what was seen up to it
// never goes back.
func requireNeverOlder(t *testing.T, followed <-chan int32, last int32) {
	t.Helper()
	var seen []int32
	for len(seen) == 0 || seen[len(seen)-1] != last {
		seen = append(seen, waittest.For(t, followed, "the newest value"))
	}
	if !slices.IsSorted(seen) {
		t.Errorf("a follower was handed %v, an older value after a newer one", seen)
	}
}

// A follower joins while the announcement of 1 is held back and the value is
// 2 already.
func TestAFollowerThatJoinsBetweenAChangeAndItsAnnouncementGetsNoOlderValue(t *testing.T) {
	for _, pace := range []time.Duration{0, time.Millisecond} {
		bus := dbustest.Start(t)
		conn, sending, release := holdSignals(t, bus)
		n := dbusx.NewPublished(dbusx.Plain[int32]("N"), 0)
		exportPaced(t, conn, pace, n)
		n.Set(1)
		waittest.For(t, sending, "the announcement of 1 to be held")
		n.Set(2)

		client := bus.Conn(t)
		remote := dbusx.NewRemote(client, dbusx.Address{Name: conn.Names()[0], Path: path, Interface: iface})
		followed := make(chan int32, 8)
		following := make(chan error, 1)
		go func() {
			_, err := dbusx.Follow(t.Context(), remote, dbusx.Plain[int32]("N"), func(v int32) { followed <- v }, func(err error) { t.Errorf("following: %v", err) })
			following <- err
		}()
		reader := bus.Conn(t).Object(conn.Names()[0], path)
		read := reader.Go(dbusx.PropertiesInterface+".Get", 0, make(chan *dbus.Call, 1), iface, "N")
		if err := reader.Call("org.freedesktop.DBus.Peer.Ping", 0).Err; err != nil {
			t.Fatal(err)
		}
		select {
		case <-read.Done:
			t.Error("a newer value was read before the older one was announced")
		default:
		}
		release()
		if err := waittest.For(t, following, "the follow to start"); err != nil {
			t.Fatal(err)
		}
		requireNeverOlder(t, followed, 2)
	}
}

func TestAReadWithinThePaceIsNotFollowedByAnOlderAnnouncement(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	n := dbusx.NewPublished(dbusx.Plain[int32]("N"), 0)
	exportPaced(t, conn, time.Millisecond, n)
	followed := dbusxtest.Following(t, func(ctx context.Context, handle func(int32), failed func(error)) (*dbusx.Watch, error) {
		return dbusx.Follow(ctx, dbusx.NewRemote(bus.Conn(t), dbusx.Address{Name: conn.Names()[0], Path: path, Interface: iface}), dbusx.Plain[int32]("N"), handle, failed)
	})
	const last = 60
	go func() {
		for i := range int32(last) {
			n.Set(i + 1)
		}
	}()
	requireNeverOlder(t, followed, last)
}

func TestOneReadGetsAllOfWhatWasPublishedTogetherOrNone(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	a, b := dbusx.NewPublished(dbusx.Plain[int32]("A"), 0), dbusx.NewPublished(dbusx.Plain[int32]("B"), 0)
	exportPaced(t, conn, 0, a, b)
	const last = 2000
	go func() {
		for i := range int32(last) {
			dbusx.Publish(a.To(i+1), b.To(i+1))
		}
	}()
	obj := bus.Conn(t).Object(conn.Names()[0], path)
	for newest := int32(0); newest != last; {
		all, _, err := dbusx.GetAllAsOf(t.Context(), obj, iface)
		if err != nil {
			t.Fatal(err)
		}
		if all["A"].Value() != all["B"].Value() {
			t.Fatalf("read A %v with B %v, published as one", all["A"], all["B"])
		}
		newest = all["A"].Value().(int32)
	}
}

func TestAReadAfterASetHasTheNewValue(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	n := dbusx.NewPublished(dbusx.Plain[int32]("N"), 0)
	exportPaced(t, conn, 0, n)
	obj := bus.Conn(t).Object(conn.Names()[0], path)
	for i := range int32(20) {
		n.Set(i + 1)
		if got, err := dbusx.Get[int32](t.Context(), obj, iface, "N"); err != nil || got != i+1 {
			t.Fatalf("read %d, %v after setting %d", got, err, i+1)
		}
	}
}

func TestAChangeOnAClosedConnectionIsReported(t *testing.T) {
	var logged strings.Builder
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	conn := dbustest.Start(t).Conn(t)
	n := dbusx.NewPublished(dbusx.Plain[int32]("N"), 0)
	exportPaced(t, conn, 0, n)
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	n.Set(1)
	if got := logged.String(); !strings.Contains(got, iface) || !strings.Contains(got, string(path)) || !strings.Contains(got, dbus.ErrClosed.Error()) {
		t.Errorf("logged %q, want the interface, its path and why", got)
	}
	if n.Wire() != 1 {
		t.Errorf("the value is %d, want 1", n.Wire())
	}
}
