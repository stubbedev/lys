package sni

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/statusnotifier"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

const liveness = 10 * time.Second

// frozenProps is the Properties object of a tray application that has
// stopped answering: each GetAll is announced on asked and answered
// with props once thaw is called, at the end of the test at the latest.
type frozenProps struct {
	asked chan struct{}
	thaw  func()
	props map[string]dbus.Variant
}

// freeze replaces the Properties object of an item on conn with one
// that does not answer.
func freeze(t *testing.T, conn *dbus.Conn, props map[string]dbus.Variant) *frozenProps {
	t.Helper()
	thawed := make(chan struct{})
	f := &frozenProps{asked: make(chan struct{}, 16), thaw: sync.OnceFunc(func() { close(thawed) }), props: props}
	t.Cleanup(f.thaw)
	if err := conn.Export(frozenGetAll(func() map[string]dbus.Variant {
		f.asked <- struct{}{}
		<-thawed
		return f.props
	}), statusnotifier.ItemPath, dbusx.PropertiesInterface); err != nil {
		t.Fatal(err)
	}
	return f
}

type frozenGetAll func() map[string]dbus.Variant

func (answer frozenGetAll) GetAll(string) (map[string]dbus.Variant, *dbus.Error) {
	return answer(), nil
}

func (answer frozenGetAll) Get(_, name string) (dbus.Variant, *dbus.Error) {
	v, ok := answer()[name]
	if !ok {
		return dbus.Variant{}, dbus.NewError(dbusx.NameUnknownProperty, []any{name})
	}
	return v, nil
}

// An item that stops answering holds up nothing but its own snapshot:
// while its read is under way the host re-reads the other items, takes
// new ones, forgets the ones that leave, and closes.
func TestAnItemThatNeverAnswersDoesNotStallTheHost(t *testing.T) {
	bus := dbustest.Start(t)
	store := NewStore()
	host, err := NewHostOn(bus.Conn(t), store)
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = host.Close()
		}
	}()
	stuck, lively, leaving := startItem(t, bus, "stuck"), startItem(t, bus, "lively"), startItem(t, bus, "leaving")
	for _, item := range []*fakeItem{stuck, lively, leaving} {
		item.register(t)
	}
	waitItems(t, store, func(i []Item) bool { return len(i) == 3 })

	frozen := freeze(t, stuck.conn, nil)
	if err := stuck.conn.Emit(statusnotifier.ItemPath, statusnotifier.ItemInterface+".NewIcon"); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, frozen.asked, "read of the item that changed its icon")
	for range 3 {
		if err := stuck.conn.Emit(statusnotifier.ItemPath, statusnotifier.ItemInterface+".NewIcon"); err != nil {
			t.Fatal(err)
		}
	}

	lively.props.SetMust(statusnotifier.ItemInterface, "Title", "retitled")
	if err := lively.conn.Emit(statusnotifier.ItemPath, statusnotifier.ItemInterface+".NewTitle"); err != nil {
		t.Fatal(err)
	}
	titleOf := func(items []Item, id string) string {
		for _, it := range items {
			if it.ID == id {
				return it.Title
			}
		}
		return ""
	}
	waitItems(t, store, func(i []Item) bool { return titleOf(i, "lively") == "retitled" })

	startItem(t, bus, "late").register(t)
	waitItems(t, store, func(i []Item) bool { return titleOf(i, "late") == "late title" })

	if err := leaving.conn.Close(); err != nil {
		t.Fatal(err)
	}
	items := waitItems(t, store, func(i []Item) bool { return len(i) == 3 && titleOf(i, "leaving") == "" })
	if got := titleOf(items, "stuck"); got != "stuck title" {
		t.Errorf("the item that stopped answering reads %q, want the snapshot it had", got)
	}

	done := make(chan error, 1)
	go func() { done <- host.Close() }()
	closed = true
	if err := waittest.For(t, done, "end of Close while an item's read is under way"); err != nil {
		t.Errorf("Close: %v", err)
	}
	select {
	case <-frozen.asked:
		t.Error("the item that stopped answering was asked again while its read was under way")
	default:
	}
}

// The host gives an item the item timeout to answer, then says which
// item did not and which call it left unanswered, and keeps the item
// out of the tray.
func TestTheHostReportsTheItemThatNeverAnswers(t *testing.T) {
	bus := dbustest.Start(t)
	store := NewStore()
	failures := make(chan error, 16)
	host, err := newHost(bus.Conn(t), store, 20*time.Millisecond, func(err error) { failures <- err })
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	waittest.For(t, host.Synced(), "the host's first look over the bus")
	stuck := startItem(t, bus, "stuck")
	frozen := freeze(t, stuck.conn, nil)
	stuck.register(t)
	waittest.For(t, frozen.asked, "read of the registered item")

	failure := waittest.For(t, failures, "report of the item that never answered")
	if !errors.Is(failure, context.DeadlineExceeded) {
		t.Errorf("the report is %v, want a deadline that passed", failure)
	}
	address := stuck.conn.Names()[0] + statusnotifier.ItemPath
	for _, part := range []string{address, "the properties of " + statusnotifier.ItemInterface, "20ms"} {
		if !strings.Contains(failure.Error(), part) {
			t.Errorf("the report %q does not name %s", failure, part)
		}
	}
	if items := store.Items(); len(items) != 0 {
		t.Errorf("the item that never answered is in the tray: %+v", items)
	}
	select {
	case again := <-failures:
		t.Errorf("a second report for one read: %v", again)
	case <-frozen.asked:
		t.Error("the host asked the item again by itself")
	default:
	}
}

// blockedWatcher is an external watcher that never answers a host's
// registration.
type blockedWatcher struct{ thaw chan struct{} }

func (w blockedWatcher) RegisterStatusNotifierHost(string) *dbus.Error {
	<-w.thaw
	return nil
}

// A watcher that never answers the host's registration fails the host
// within the timeout, naming the call, and the host leaves the shared
// connection as it found it.
func TestAWatcherThatNeverAnswersFailsTheHost(t *testing.T) {
	bus := dbustest.Start(t)
	watcher := bus.Conn(t)
	thaw := make(chan struct{})
	t.Cleanup(func() { close(thaw) })
	if err := watcher.Export(blockedWatcher{thaw}, statusnotifier.WatcherPath, statusnotifier.WatcherInterface); err != nil {
		t.Fatal(err)
	}
	if reply, err := watcher.RequestName(statusnotifier.WatcherName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own %s: %v %v", statusnotifier.WatcherName, reply, err)
	}
	conn := bus.Conn(t)
	host, err := newHost(conn, NewStore(), 20*time.Millisecond, func(err error) { t.Errorf("reported %v", err) })
	if err == nil {
		_ = host.Close()
		t.Fatal("a host started against a watcher that never answered it")
	}
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "RegisterStatusNotifierHost") {
		t.Errorf("the failure is %v, want the registration's deadline", err)
	}
	if rules := dbustest.MatchRules(t, conn); len(rules) != 0 {
		t.Errorf("the failed host left the match rules %q", rules)
	}
}

// A pixmap size wanted while an item's first read is under way reaches
// that item: the read asked for the sizes wanted before, so the item is
// read once more and keeps the pixmap for the new size. Without the
// size wanted, the same item keeps none.
func TestAPixmapSizeWantedDuringAnItemsFirstReadReachesIt(t *testing.T) {
	for _, want := range []bool{true, false} {
		t.Run(fmt.Sprintf("wanted=%v", want), func(t *testing.T) {
			bus := dbustest.Start(t)
			store := NewStore()
			host, err := NewHostOn(bus.Conn(t), store)
			if err != nil {
				t.Fatal(err)
			}
			defer host.Close()
			waittest.For(t, host.Synced(), "the host's first look over the bus")
			item := startItem(t, bus, "late-size")
			frozen := freeze(t, item.conn, map[string]dbus.Variant{
				"Id":         dbus.MakeVariant("late-size"),
				"IconPixmap": dbus.MakeVariant(wirePixmaps(0xaa, 22)),
			})
			item.register(t)
			waittest.For(t, frozen.asked, "the first read of the item")
			if want {
				defer host.WantPixmapSize(22)()
				waittest.Until(t, func() bool { return len(host.retrack) == 0 }, "the signal loop to take the new size")
			}
			loopDone := make(chan struct{})
			host.onLoop(func() { close(loopDone) })
			waittest.For(t, loopDone, "the signal loop to finish handling the new size")
			frozen.thaw()
			if !want {
				items := waitItems(t, store, func(i []Item) bool { return len(i) == 1 })
				if len(items[0].IconPixmap) != 0 {
					t.Errorf("with no size wanted the item kept the pixmaps %v", pixmapWidths(items[0].IconPixmap))
				}
				return
			}
			waitItems(t, store, func(i []Item) bool {
				return len(i) == 1 && slices.Equal(pixmapWidths(i[0].IconPixmap), []int32{22})
			})
		})
	}
}

// A connection the orphan scan finds serving no item stays no item when a
// pixmap size is wanted while the scan reads it: the scan's read ends, and
// nothing reads the connection again as an item, reports it, or stores it.
func TestAPixmapSizeWantedDuringTheScanReadsNoNonItemAgain(t *testing.T) {
	bus := dbustest.Start(t)
	other := bus.Conn(t)
	frozen := freeze(t, other, map[string]dbus.Variant{})
	store := NewStore()
	failures := make(chan error, 4)
	host, err := newHost(bus.Conn(t), store, liveness, func(err error) { failures <- err })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = host.Close() }()
	waittest.For(t, frozen.asked, "the scan's read of the connection")
	defer host.WantPixmapSize(22)()
	waittest.Until(t, func() bool { return len(host.retrack) == 0 }, "the signal loop to take the new size")
	loopDone := make(chan struct{})
	host.onLoop(func() { close(loopDone) })
	waittest.For(t, loopDone, "the signal loop to finish handling the new size")
	frozen.thaw()
	waittest.For(t, host.Synced(), "the scan to end")
	select {
	case <-frozen.asked:
		t.Error("the connection was read again after the scan found no item on it")
	case err := <-failures:
		t.Errorf("reported %v", err)
	case <-time.After(quietWindow):
	}
	if items := store.Items(); len(items) != 0 {
		t.Errorf("the store holds %v, want no item", items)
	}
}
