package sni

import (
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/statusnotifier"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

type countedProps struct {
	mu    sync.Mutex
	props map[string]dbus.Variant
	reads map[string]int
}

func (c *countedProps) Get(_, name string) (dbus.Variant, *dbus.Error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.props[name]
	if !ok {
		return dbus.Variant{}, dbus.NewError(dbusx.NameUnknownProperty, []any{name})
	}
	c.reads[name]++
	return v, nil
}

func (c *countedProps) GetAll(string) (map[string]dbus.Variant, *dbus.Error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for name := range c.props {
		c.reads[name]++
	}
	return maps.Clone(c.props), nil
}

func (c *countedProps) set(name string, v any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.props[name] = dbus.MakeVariant(v)
}

func (c *countedProps) readsOf(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reads[name]
}

func tooltip(title string) any {
	return struct {
		Icon        string
		Pixmaps     []Pixmap
		Title, Body string
	}{"", []Pixmap{}, title, ""}
}

func pixmapOf(size int32) []Pixmap {
	return []Pixmap{{Width: size, Height: size, Data: make([]byte, size*size*4)}}
}

type countedItem struct {
	conn  *dbus.Conn
	props *countedProps
	store *Store
}

func countedItemProps() *countedProps {
	return &countedProps{reads: map[string]int{}, props: map[string]dbus.Variant{
		"Id":         dbus.MakeVariant("counted"),
		"Title":      dbus.MakeVariant("first title"),
		"Status":     dbus.MakeVariant("Active"),
		"IconName":   dbus.MakeVariant("first-icon"),
		"IconPixmap": dbus.MakeVariant(pixmapOf(64)),
		"ToolTip":    dbus.MakeVariant(tooltip("tip 0")),
	}}
}

func startCountedItem(t *testing.T) *countedItem {
	t.Helper()
	bus := dbustest.Start(t)
	store := NewStore()
	host, err := NewHostOn(bus.Conn(t), store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Close() })
	t.Cleanup(host.WantPixmapSize(64))
	conn := bus.Conn(t)
	props := countedItemProps()
	if err := conn.Export(props, statusnotifier.ItemPath, dbusx.PropertiesInterface); err != nil {
		t.Fatal(err)
	}
	if err := conn.Object(statusnotifier.WatcherName, statusnotifier.WatcherPath).Call(statusnotifier.WatcherInterface+".RegisterStatusNotifierItem", 0, statusnotifier.ItemPath).Err; err != nil {
		t.Fatal(err)
	}
	waitItems(t, store, func(i []Item) bool { return len(i) == 1 && i[0].Tooltip.Title == "tip 0" })
	return &countedItem{conn: conn, props: props, store: store}
}

func (it *countedItem) emit(t *testing.T, member string) {
	t.Helper()
	if err := it.conn.Emit(statusnotifier.ItemPath, statusnotifier.ItemInterface+"."+member); err != nil {
		t.Fatal(err)
	}
}

func (it *countedItem) requireReads(t *testing.T, want map[string]int) {
	t.Helper()
	for name, n := range want {
		if got := it.props.readsOf(name); got != n {
			t.Errorf("%s was read %d times, want %d", name, got, n)
		}
	}
}

func TestTextSignalsReadOnlyTheirProperty(t *testing.T) {
	it := startCountedItem(t)
	const n = 20
	for i := 1; i <= n; i++ {
		it.props.set("ToolTip", tooltip(fmt.Sprint("tip ", i)))
		it.emit(t, "NewToolTip")
	}
	waitItems(t, it.store, func(i []Item) bool { return i[0].Tooltip.Title == fmt.Sprint("tip ", n) })
	it.props.set("Title", "second title")
	it.emit(t, "NewTitle")
	it.props.set("Status", "NeedsAttention")
	it.emit(t, "NewStatus")
	items := waitItems(t, it.store, func(i []Item) bool {
		return i[0].Title == "second title" && i[0].Status == StatusNeedsAttention
	})
	it.requireReads(t, map[string]int{"IconPixmap": 1, "IconName": 1, "Id": 1, "Title": 2, "Status": 2})
	if got := it.props.readsOf("ToolTip"); got < 2 || got > n+1 {
		t.Errorf("ToolTip was read %d times over %d signals, want between 2 and %d", got, n, n+1)
	}
	if items[0].ID != "counted" || len(items[0].IconPixmap) != 1 || items[0].IconName != "first-icon" {
		t.Errorf("a text signal lost the properties it did not read: %+v", items[0])
	}
}

// gatedProps answers like countedProps, once the test opens gate, and
// says on asked that a read of the item reached it.
type gatedProps struct {
	*countedProps
	asked chan struct{}
	gate  chan struct{}
}

func (g gatedProps) Get(iface, name string) (dbus.Variant, *dbus.Error) {
	g.asked <- struct{}{}
	<-g.gate
	return g.countedProps.Get(iface, name)
}

func (g gatedProps) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	g.asked <- struct{}{}
	<-g.gate
	return g.countedProps.GetAll(iface)
}

// An item that registers while the orphan scan reads it is read once:
// the scan's answer is the item's snapshot, and its registration adds no
// read to it.
func TestARegistrationDuringTheScanReadsTheItemNoSecondTime(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	gated := gatedProps{countedProps: countedItemProps(), asked: make(chan struct{}, 8), gate: make(chan struct{})}
	if err := conn.Export(gated, statusnotifier.ItemPath, dbusx.PropertiesInterface); err != nil {
		t.Fatal(err)
	}
	store := NewStore()
	host, err := NewHostOn(bus.Conn(t), store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Close() })
	waittest.For(t, gated.asked, "the orphan scan's read of the item")
	if err := conn.Object(statusnotifier.WatcherName, statusnotifier.WatcherPath).Call(statusnotifier.WatcherInterface+".RegisterStatusNotifierItem", 0, statusnotifier.ItemPath).Err; err != nil {
		t.Fatal(err)
	}
	close(gated.gate)
	waitItems(t, store, func(i []Item) bool { return len(i) == 1 && i[0].ID == "counted" })
	it := &countedItem{conn: conn, props: gated.countedProps, store: store}
	it.requireReads(t, map[string]int{"Id": 1, "Title": 1, "Status": 1, "IconName": 1, "IconPixmap": 1, "ToolTip": 1})
}

func TestAnIconSignalRereadsTheIconAlone(t *testing.T) {
	it := startCountedItem(t)
	it.props.set("IconName", "second-icon")
	it.props.set("IconPixmap", pixmapOf(32))
	it.props.set("Title", "unannounced title")
	it.emit(t, "NewIcon")
	items := waitItems(t, it.store, func(i []Item) bool { return i[0].IconName == "second-icon" })
	if len(items[0].IconPixmap) != 1 || items[0].IconPixmap[0].Width != 32 {
		t.Errorf("NewIcon kept the pixmaps %+v, want the 32 px one", items[0].IconPixmap)
	}
	if items[0].Title != "first title" {
		t.Errorf("NewIcon read the title %q", items[0].Title)
	}
	it.requireReads(t, map[string]int{"IconPixmap": 2, "IconName": 2, "Title": 1, "ToolTip": 1})
}

func TestPropertiesChangedRereadsTheNamedProperties(t *testing.T) {
	it := startCountedItem(t)
	it.props.set("Title", "changed title")
	if err := it.conn.Emit(statusnotifier.ItemPath, dbusx.PropertiesChanged.Name(), statusnotifier.ItemInterface,
		map[string]dbus.Variant{"Title": dbus.MakeVariant("changed title")}, []string{"Unknown"}); err != nil {
		t.Fatal(err)
	}
	waitItems(t, it.store, func(i []Item) bool { return i[0].Title == "changed title" })
	it.requireReads(t, map[string]int{"IconPixmap": 1, "Title": 2, "ToolTip": 1})
}

func TestAnUnknownSignalRereadsTheWholeItem(t *testing.T) {
	it := startCountedItem(t)
	it.props.set("Title", "renamed")
	it.emit(t, "NewSomethingElse")
	waitItems(t, it.store, func(i []Item) bool { return i[0].Title == "renamed" })
	it.requireReads(t, map[string]int{"IconPixmap": 2, "Title": 2, "ToolTip": 2})
}

func TestAPropertyTheItemDropsReadsAsAbsent(t *testing.T) {
	it := startCountedItem(t)
	it.props.mu.Lock()
	delete(it.props.props, "ToolTip")
	it.props.mu.Unlock()
	it.emit(t, "NewToolTip")
	waitItems(t, it.store, func(i []Item) bool { return i[0].Tooltip == Tooltip{} })
}

func TestAFailedPropertyReadIsReportedAndKeepsTheSnapshot(t *testing.T) {
	bus := dbustest.Start(t)
	store := NewStore()
	reported := make(chan error, 4)
	host, err := newHost(bus.Conn(t), store, dbusx.AnswerTimeout, func(err error) { reported <- err })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Close() })
	item := startItem(t, bus, "plain")
	item.register(t)
	waitItems(t, store, func(i []Item) bool { return len(i) == 1 })
	if err := item.conn.Export(failingGet{}, statusnotifier.ItemPath, dbusx.PropertiesInterface); err != nil {
		t.Fatal(err)
	}
	if err := item.conn.Emit(statusnotifier.ItemPath, statusnotifier.ItemInterface+".NewTitle"); err != nil {
		t.Fatal(err)
	}
	got := waittest.For(t, reported, "the failed read of the title")
	if !strings.Contains(got.Error(), "Get Title") {
		t.Errorf("reported %v, want the failed Get of Title", got)
	}
	if items := store.Items(); items[0].Title != "plain title" {
		t.Errorf("a failed read changed the title to %q", items[0].Title)
	}
}

type failingGet struct{}

func (failingGet) Get(string, string) (dbus.Variant, *dbus.Error) {
	return dbus.Variant{}, dbus.MakeFailedError(errors.New("broken item"))
}

// electronProps answers like an Electron app's item: GetAll leaves out
// the properties it does not hold, and a Get of one of them fails with
// org.freedesktop.DBus.Error.Failed, not UnknownProperty.
type electronProps struct{ *countedProps }

func (e electronProps) Get(iface, name string) (dbus.Variant, *dbus.Error) {
	e.mu.Lock()
	_, ok := e.props[name]
	e.mu.Unlock()
	if !ok {
		return dbus.Variant{}, dbus.MakeFailedError(errors.New("error occurred in Get"))
	}
	return e.countedProps.Get(iface, name)
}

func TestAnIconSignalOfAnItemFailingGetForWhatItLacksReadsItWhole(t *testing.T) {
	it := startCountedItem(t)
	it.props.mu.Lock()
	delete(it.props.props, "IconName")
	it.props.mu.Unlock()
	if err := it.conn.Export(electronProps{it.props}, statusnotifier.ItemPath, dbusx.PropertiesInterface); err != nil {
		t.Fatal(err)
	}
	it.props.set("IconPixmap", pixmapOf(32))
	it.emit(t, "NewIcon")
	items := waitItems(t, it.store, func(i []Item) bool {
		return len(i[0].IconPixmap) == 1 && i[0].IconPixmap[0].Width == 32
	})
	if items[0].IconName != "" || items[0].ID != "counted" {
		t.Errorf("the whole read of the item read %+v", items[0])
	}
}

func TestAFailedGetAndAFailedGetAllAreBothReported(t *testing.T) {
	bus := dbustest.Start(t)
	store := NewStore()
	reported := make(chan error, 4)
	host, err := newHost(bus.Conn(t), store, dbusx.AnswerTimeout, func(err error) { reported <- err })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Close() })
	item := startItem(t, bus, "plain")
	item.register(t)
	waitItems(t, store, func(i []Item) bool { return len(i) == 1 })
	if err := item.conn.Export(failingGet{}, statusnotifier.ItemPath, dbusx.PropertiesInterface); err != nil {
		t.Fatal(err)
	}
	if err := item.conn.Emit(statusnotifier.ItemPath, statusnotifier.ItemInterface+".NewIcon"); err != nil {
		t.Fatal(err)
	}
	got := waittest.For(t, reported, "the failed read of the icon")
	for _, part := range []string{"Get IconName", "GetAll"} {
		if !strings.Contains(got.Error(), part) {
			t.Errorf("reported %v, want it to name %s", got, part)
		}
	}
	if items := store.Items(); items[0].IconName != "first-icon" {
		t.Errorf("a failed read changed the icon name to %q", items[0].IconName)
	}
}
