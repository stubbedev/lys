package sni

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/statusnotifier"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/godbus/prop"
	"github.com/stubbedev/lys/lib/waittest"
)

// fakeMenu is a DBusMenu with one check row, a submenu, and a
// separator; it records AboutToShow and Event calls. With stall set, an
// AboutToShow is recorded and then never answered until stall closes.
type fakeMenu struct {
	mu      sync.Mutex
	shown   []int32
	clicked []int32
	stall   chan struct{}
}

func node(id int32, props map[string]dbus.Variant, children ...dbus.Variant) dbus.Variant {
	if children == nil {
		children = []dbus.Variant{}
	}
	return dbus.MakeVariant(struct {
		ID       int32
		Props    map[string]dbus.Variant
		Children []dbus.Variant
	}{id, props, children})
}

func (m *fakeMenu) GetLayout(parent, depth int32, props []string) (uint32, struct {
	ID       int32
	Props    map[string]dbus.Variant
	Children []dbus.Variant
}, *dbus.Error,
) {
	root := struct {
		ID       int32
		Props    map[string]dbus.Variant
		Children []dbus.Variant
	}{0, map[string]dbus.Variant{"children-display": dbus.MakeVariant("submenu")}, []dbus.Variant{
		node(1, map[string]dbus.Variant{"label": dbus.MakeVariant("_Mute"), "toggle-type": dbus.MakeVariant("checkmark"), "toggle-state": dbus.MakeVariant(int32(1))}),
		node(2, map[string]dbus.Variant{"type": dbus.MakeVariant("separator")}),
		node(3, map[string]dbus.Variant{"label": dbus.MakeVariant("More"), "children-display": dbus.MakeVariant("submenu")},
			node(4, map[string]dbus.Variant{"label": dbus.MakeVariant("Quit"), "shortcut": dbus.MakeVariant([][]string{{"Control", "q"}}), "enabled": dbus.MakeVariant(false)})),
		node(5, map[string]dbus.Variant{"label": dbus.MakeVariant("Hidden"), "visible": dbus.MakeVariant(false)}),
	}}
	return 7, root, nil
}

func (m *fakeMenu) AboutToShow(id int32) (bool, *dbus.Error) {
	m.mu.Lock()
	m.shown = append(m.shown, id)
	stall := m.stall
	m.mu.Unlock()
	if stall != nil {
		<-stall
	}
	return false, nil
}

func (m *fakeMenu) Event(id int32, event string, _ dbus.Variant, _ uint32) *dbus.Error {
	if event == "clicked" {
		m.mu.Lock()
		m.clicked = append(m.clicked, id)
		m.mu.Unlock()
	}
	return nil
}

// fakeItem is one tray item: the SNI properties plus its menu.
type fakeItem struct {
	conn  *dbus.Conn
	props *prop.Properties
	menu  *fakeMenu
}

func startItem(t *testing.T, bus *dbustest.Bus, id string) *fakeItem {
	t.Helper()
	conn := bus.Conn(t)
	it := &fakeItem{conn: conn, menu: &fakeMenu{}}
	props, err := prop.Export(conn, statusnotifier.ItemPath, prop.Map{statusnotifier.ItemInterface: {
		"Id":         {Value: id, Emit: prop.EmitConst},
		"Title":      {Value: id + " title", Emit: prop.EmitTrue},
		"Status":     {Value: "Active", Emit: prop.EmitTrue},
		"IconName":   {Value: "first-icon", Emit: prop.EmitFalse},
		"ItemIsMenu": {Value: false, Emit: prop.EmitConst},
		"Menu":       {Value: dbus.ObjectPath("/MenuBar"), Emit: prop.EmitConst},
		"IconPixmap": {Value: []struct {
			W, H int32
			Data []byte
		}{{1, 1, []byte{0xff, 0xff, 0, 0}}}, Emit: prop.EmitFalse},
	}})
	if err != nil {
		t.Fatal(err)
	}
	it.props = props
	if err := conn.Export(it.menu, "/MenuBar", MenuIface); err != nil {
		t.Fatal(err)
	}
	return it
}

func (it *fakeItem) register(t *testing.T) {
	t.Helper()
	if err := it.conn.Object(statusnotifier.WatcherName, statusnotifier.WatcherPath).Call(statusnotifier.WatcherInterface+".RegisterStatusNotifierItem", 0, statusnotifier.ItemPath).Err; err != nil {
		t.Fatalf("register: %v", err)
	}
}

// quietWindow is how long a test watches for a change that must not come.
const quietWindow = 150 * time.Millisecond

func waitItems(t *testing.T, s *Store, cond func([]Item) bool) []Item {
	t.Helper()
	var items []Item
	waittest.Until(t, func() bool {
		items = s.Items()
		return cond(items)
	}, "the tray items to match")
	return items
}

func TestHostAsWatcherTracksItemsAndMenus(t *testing.T) {
	bus := dbustest.Start(t)
	store := NewStore()
	host, err := NewHostOn(bus.Conn(t), store)
	if err != nil {
		t.Fatalf("NewHostOn: %v", err)
	}
	defer host.Close()
	if host.watcher == nil {
		t.Fatal("no watcher on the bus: the host must take the role")
	}
	defer host.WantPixmapSize(24)()

	item := startItem(t, bus, "app")
	item.register(t)
	items := waitItems(t, store, func(i []Item) bool { return len(i) == 1 })
	got := items[0]
	if got.ID != "app" || got.Bus != item.conn.Names()[0] || got.Path != statusnotifier.ItemPath || got.MenuPath != "/MenuBar" {
		t.Fatalf("tracked = %+v", got)
	}
	if len(got.IconPixmap) != 1 || got.IconPixmap[0].Width != 1 {
		t.Errorf("pixmaps = %+v", got.IconPixmap)
	}
	// The watcher answers the property clients read.
	var regs []string
	if err := item.conn.Object(statusnotifier.WatcherName, statusnotifier.WatcherPath).Call(dbusx.MethodGet, 0, statusnotifier.WatcherInterface, "RegisteredStatusNotifierItems").Store(&regs); err != nil || len(regs) != 1 {
		t.Errorf("RegisteredStatusNotifierItems = %v, %v", regs, err)
	}

	// NewIcon re-reads the snapshot.
	item.props.SetMust(statusnotifier.ItemInterface, "IconName", "second-icon")
	if err := item.conn.Emit(statusnotifier.ItemPath, statusnotifier.ItemInterface+".NewIcon"); err != nil {
		t.Fatal(err)
	}
	waitItems(t, store, func(i []Item) bool { return len(i) == 1 && i[0].IconName == "second-icon" })

	// The menu: AboutToShow for the root, then the parsed layout.
	actions := host.Actions()
	if err := actions.MenuOpening(context.Background(), got); err != nil {
		t.Fatalf("MenuOpening: %v", err)
	}
	menu, err := actions.MenuLayout(context.Background(), got)
	if err != nil {
		t.Fatalf("MenuLayout: %v", err)
	}
	waitShown(t, item.menu, []int32{0})
	// A re-read is the layout alone: AboutToShow is for showing.
	relaid, err := actions.MenuLayout(context.Background(), got)
	if err != nil {
		t.Fatalf("MenuLayout: %v", err)
	}
	if len(relaid.Children) != 4 || len(item.menu.shownCalls()) != 1 {
		t.Errorf("MenuLayout: %d children, AboutToShow calls %v; want the layout and no AboutToShow", len(relaid.Children), item.menu.shownCalls())
	}
	if len(menu.Children) != 4 {
		t.Fatalf("root children = %d, want 4", len(menu.Children))
	}
	mute, sep, more, hidden := menu.Children[0], menu.Children[1], menu.Children[2], menu.Children[3]
	if mute.Label != "_Mute" || mute.Toggle != ToggleCheckmark || mute.ToggleState != ToggleChecked || !mute.Enabled {
		t.Errorf("mute = %+v", mute)
	}
	if !sep.Separator || hidden.Visible {
		t.Errorf("separator %+v / hidden %+v", sep, hidden)
	}
	if len(more.Children) != 1 || more.Children[0].Label != "Quit" || more.Children[0].Enabled || len(more.Children[0].Shortcut) != 1 {
		t.Errorf("submenu = %+v", more.Children)
	}
	if err := actions.MenuClicked(context.Background(), got, 1); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return len(item.menu.clickedCalls()) == 1 }, "the clicked event")

	// A LayoutUpdated reaches an open menu's feed, debounced.
	feed, stop := host.WatchMenu(got.Key())
	for range 3 {
		_ = item.conn.Emit("/MenuBar", MenuIface+".LayoutUpdated", uint32(8), int32(0))
	}
	waittest.For(t, feed, "a menu tick for LayoutUpdated")
	stop()
	stop()
	open := true
	waittest.Until(t, func() bool {
		select {
		case _, open = <-feed:
			return true
		default:
			return false
		}
	}, "stop to close the menu feed")
	if open {
		t.Error("a tick after stop")
	}

	// The item's connection leaving unregisters it.
	_ = item.conn.Close()
	waitItems(t, store, func(i []Item) bool { return len(i) == 0 })
}

// An item without a menu has none to open, read or click: each call
// says so instead of calling an empty object path.
func TestMenuCallsWithoutAMenuFail(t *testing.T) {
	bus := dbustest.Start(t)
	host, err := NewHostOn(bus.Conn(t), NewStore())
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	actions := host.Actions()
	bare := Item{Bus: ":1.1", Path: statusnotifier.ItemPath}
	if err := actions.MenuOpening(context.Background(), bare); err == nil {
		t.Error("MenuOpening on an item without a menu succeeded")
	}
	if _, err := actions.MenuLayout(context.Background(), bare); err == nil {
		t.Error("MenuLayout on an item without a menu succeeded")
	}
	if err := actions.MenuClicked(context.Background(), bare, 1); err == nil {
		t.Error("MenuClicked on an item without a menu succeeded")
	}
}

// MenuOpening hands AboutToShow to the app without waiting for its
// answer: an app that never answers holds back neither the call nor the
// layout read after it, and the app still receives the AboutToShow.
func TestMenuOpeningDoesNotWaitForTheAnswer(t *testing.T) {
	bus := dbustest.Start(t)
	store := NewStore()
	host, err := NewHostOn(bus.Conn(t), store)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	item := startItem(t, bus, "slow")
	stall := make(chan struct{})
	defer close(stall)
	item.menu.mu.Lock()
	item.menu.stall = stall
	item.menu.mu.Unlock()
	item.register(t)
	got := waitItems(t, store, func(i []Item) bool { return len(i) == 1 })[0]
	actions := host.Actions()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := actions.MenuOpening(ctx, got); err != nil {
		t.Fatalf("MenuOpening on an app that never answers: %v", err)
	}
	menu, err := actions.MenuLayout(ctx, got)
	if err != nil {
		t.Fatalf("the layout behind an unanswered AboutToShow: %v", err)
	}
	if len(menu.Children) != 4 {
		t.Errorf("root children = %d, want 4", len(menu.Children))
	}
	waitShown(t, item.menu, []int32{0})
}

func waitShown(t *testing.T, m *fakeMenu, want []int32) {
	t.Helper()
	waittest.Until(t, func() bool { return slices.Equal(m.shownCalls(), want) }, fmt.Sprintf("the AboutToShow calls %v", want))
}

func TestHostRecoversOrphanedItems(t *testing.T) {
	bus := dbustest.Start(t)
	// An item already on the bus from an earlier watcher's era.
	item := startItem(t, bus, "orphan")
	store := NewStore()
	host, err := NewHostOn(bus.Conn(t), store)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	items := waitItems(t, store, func(i []Item) bool { return len(i) == 1 })
	if items[0].ID != "orphan" || items[0].Bus != item.conn.Names()[0] {
		t.Errorf("recovered = %+v", items[0])
	}
}

type readCounter struct{ n atomic.Int32 }

func (c *readCounter) GetAll(string) (map[string]dbus.Variant, *dbus.Error) {
	c.n.Add(1)
	return nil, dbus.MakeFailedError(errors.New("not a tray item"))
}

func TestHostScansForOrphanedItemsOnce(t *testing.T) {
	bus := dbustest.Start(t)
	reads := &readCounter{}
	if err := bus.Conn(t).Export(reads, statusnotifier.ItemPath, dbusx.PropertiesInterface); err != nil {
		t.Fatal(err)
	}
	host, err := NewHostOn(bus.Conn(t), NewStore())
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	waittest.For(t, host.Synced(), "the end of the orphan scan")
	if n := reads.n.Load(); n != 1 {
		t.Errorf("a connection serving no item was read %d times, want once", n)
	}
}

func TestAHostAgainstAnExternalWatcherIsSyncedOnceItAnswered(t *testing.T) {
	bus := dbustest.Start(t)
	w := serveWatcher(t, &fakeWatcher{conn: bus.Conn(t), hosts: make(chan string, 4), answer: make(chan struct{})})
	host, err := NewHostOn(bus.Conn(t), NewStore())
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	waittest.For(t, w.hosts, "the host to register with the watcher")
	select {
	case <-host.Synced():
		t.Fatal("synced before the watcher listed its items")
	default:
	}
	close(w.answer)
	waittest.For(t, host.Synced(), "the host to sync with the watcher")
}

func TestHostAgainstAnExternalWatcher(t *testing.T) {
	bus := dbustest.Start(t)
	// The first host owns the watcher; a second one hosts against it.
	first, err := NewHostOn(bus.Conn(t), NewStore())
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	store := NewStore()
	second, err := NewHostOn(bus.Conn(t), store)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if second.watcher != nil {
		t.Fatal("the second host took the watcher role from the first")
	}
	item := startItem(t, bus, "shared")
	item.register(t)
	waitItems(t, store, func(i []Item) bool { return len(i) == 1 && i[0].ID == "shared" })
}

// A bare bus name and that name at the default path are one item: the
// orphan scan's bare registration racing the item's own path-form one
// must not list it twice, in either order.
func TestWatcherRegistersTheDefaultPathOnce(t *testing.T) {
	bus := dbustest.Start(t)
	store := NewStore()
	host, err := NewHostOn(bus.Conn(t), store)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	a := startItem(t, bus, "a")
	a.register(t) // name/StatusNotifierItem
	waitItems(t, store, func(i []Item) bool { return len(i) == 1 })
	host.watcher.register(a.conn.Names()[0]) // the scan's bare name
	b := startItem(t, bus, "b")
	host.watcher.register(b.conn.Names()[0]) // bare first
	b.register(t)                            // then the path form
	waitItems(t, store, func(i []Item) bool { return len(i) == 2 })
	var regs []string
	if err := a.conn.Object(statusnotifier.WatcherName, statusnotifier.WatcherPath).Call(dbusx.MethodGet, 0, statusnotifier.WatcherInterface, "RegisteredStatusNotifierItems").Store(&regs); err != nil || len(regs) != 2 {
		t.Errorf("registered = %v, %v; want one entry per item", regs, err)
	}
	// A different path on the same name is a second item.
	host.watcher.register(a.conn.Names()[0] + "/Other")
	host.watcher.mu.Lock()
	n := len(host.watcher.items)
	host.watcher.mu.Unlock()
	if n != 3 {
		t.Errorf("items = %d, want a third for the other path", n)
	}
}

// wirePixmap is a(iiay)'s element.
type wirePixmap struct {
	W, H int32
	Data []byte
}

// wirePixmaps publishes one size x size pixmap per size, each filled
// with fill, after a 20 x 20 one whose data is too short to draw.
func wirePixmaps(fill byte, sizes ...int32) []wirePixmap {
	out := []wirePixmap{{20, 20, []byte{1, 2, 3, 4}}}
	for _, s := range sizes {
		data := make([]byte, s*s*4)
		for i := range data {
			data[i] = fill
		}
		out = append(out, wirePixmap{s, s, data})
	}
	return out
}

var pixmapProps = []string{"IconPixmap", "AttentionIconPixmap", "OverlayIconPixmap"}

func itemPixmaps(it Item) map[string][]Pixmap {
	return map[string][]Pixmap{
		"IconPixmap":          it.IconPixmap,
		"AttentionIconPixmap": it.AttentionIconPixmap,
		"OverlayIconPixmap":   it.OverlayIconPixmap,
	}
}

// pixmapsAre reports whether every pixmap property of the one item
// holds exactly widths, each pixmap filled with fill.
func pixmapsAre(items []Item, fill byte, widths ...int32) bool {
	if len(items) != 1 {
		return false
	}
	for _, ps := range itemPixmaps(items[0]) {
		if !slices.Equal(pixmapWidths(ps), widths) {
			return false
		}
		for _, p := range ps {
			if p.Data[0] != fill {
				return false
			}
		}
	}
	return true
}

// The host keeps, of IconPixmap, AttentionIconPixmap and
// OverlayIconPixmap alike, only the pixmaps BestPixmap picks for the
// wanted sizes: none while nothing is wanted, one per distinct pick
// while several are, re-read as soon as the wanted set changes and on
// NewIcon. A pixmap too short to draw is never kept, though it is the
// closest.
func TestHostKeepsOnlyTheWantedPixmaps(t *testing.T) {
	bus := dbustest.Start(t)
	store := NewStore()
	host, err := NewHostOn(bus.Conn(t), store)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	conn := bus.Conn(t)
	all := wirePixmaps(0xaa, 16, 22, 24, 32, 48, 64)
	pm := prop.Map{statusnotifier.ItemInterface: {"Id": {Value: "app", Emit: prop.EmitConst}}}
	for _, name := range pixmapProps {
		pm[statusnotifier.ItemInterface][name] = &prop.Prop{Value: all, Emit: prop.EmitFalse}
	}
	props, err := prop.Export(conn, statusnotifier.ItemPath, pm)
	if err != nil {
		t.Fatal(err)
	}
	item := &fakeItem{conn: conn, props: props}
	item.register(t)
	waitItems(t, store, func(i []Item) bool { return len(i) == 1 })
	waitPixmaps := func(fill byte, widths ...int32) {
		t.Helper()
		waittest.Until(t, func() bool { return pixmapsAre(store.Items(), fill, widths...) }, fmt.Sprintf("the pixmaps %v filled with %#x", widths, fill))
	}
	waitPixmaps(0xaa)

	release20 := host.WantPixmapSize(20)
	waitPixmaps(0xaa, 22)
	release40 := host.WantPixmapSize(40)
	waitPixmaps(0xaa, 22, 32)
	release40()
	waitPixmaps(0xaa, 22)

	for _, name := range pixmapProps {
		props.SetMust(statusnotifier.ItemInterface, name, wirePixmaps(0xbb, 16, 20, 64))
	}
	for _, member := range []string{"NewIcon", "NewAttentionIcon", "NewOverlayIcon"} {
		if err := conn.Emit(statusnotifier.ItemPath, statusnotifier.ItemInterface+"."+member); err != nil {
			t.Fatal(err)
		}
	}
	waitPixmaps(0xbb, 20)

	release20()
	waitPixmaps(0xbb)
}

func TestWantPixmapSizeRejectsNonPositive(t *testing.T) {
	h := &Host{pixmapSizes: make(map[int]int), retrack: make(chan struct{}, 1)}
	for _, px := range []int{0, -24} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("WantPixmapSize(%d) did not panic", px)
				}
			}()
			h.WantPixmapSize(px)
		}()
	}
	if len(h.pixmapSizes) != 0 {
		t.Errorf("sizes = %v after rejected wants", h.pixmapSizes)
	}
}

// shownCalls and clickedCalls read the menu's call log under its lock:
// the bus handlers write it on another goroutine.
func (m *fakeMenu) shownCalls() []int32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.shown)
}

func (m *fakeMenu) clickedCalls() []int32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.clicked)
}

// quietWatcher is an external watcher that lists what it is told and
// never says an item left: a host hosting against it learns of an
// item's exit from the bus alone.
type quietWatcher struct{}

func (quietWatcher) RegisterStatusNotifierHost(string) *dbus.Error { return nil }

func startQuietWatcher(t *testing.T, bus *dbustest.Bus) *dbus.Conn {
	t.Helper()
	conn := bus.Conn(t)
	if err := conn.Export(quietWatcher{}, statusnotifier.WatcherPath, statusnotifier.WatcherInterface); err != nil {
		t.Fatal(err)
	}
	if _, err := prop.Export(conn, statusnotifier.WatcherPath, prop.Map{statusnotifier.WatcherInterface: {
		"RegisteredStatusNotifierItems": {Value: []string{}, Emit: prop.EmitFalse},
	}}); err != nil {
		t.Fatal(err)
	}
	if reply, err := conn.RequestName(statusnotifier.WatcherName, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("own %s: %v %v", statusnotifier.WatcherName, reply, err)
	}
	return conn
}

func TestAWatcherSignalThatNamesNoItemIsReported(t *testing.T) {
	bus := dbustest.Start(t)
	watcher := startQuietWatcher(t, bus)
	store := NewStore()
	refused := make(chan error, 8)
	host, err := newHost(bus.Conn(t), store, dbusx.AnswerTimeout, func(err error) { refused <- err })
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	emit := func(member string, args ...any) {
		t.Helper()
		if err := watcher.Emit(statusnotifier.WatcherPath, statusnotifier.WatcherInterface+"."+member, args...); err != nil {
			t.Fatal(err)
		}
	}
	emit("StatusNotifierHostRegistered")
	emit("StatusNotifierItemRegistered", int32(7))
	if err := waittest.For(t, refused, "the malformed signal to be reported"); !strings.Contains(err.Error(), "StatusNotifierItemRegistered carries [7]") {
		t.Errorf("reported %v, want the registration without an item", err)
	}
	item := startItem(t, bus, "app")
	emit("StatusNotifierItemRegistered", item.conn.Names()[0]+statusnotifier.ItemPath)
	waitItems(t, store, func(i []Item) bool { return len(i) == 1 })
	select {
	case err := <-refused:
		t.Errorf("also reported %v", err)
	default:
	}
}

// Against an external watcher the host drops the items of a connection
// that leaves the bus, whether or not the watcher unregisters them, and
// keeps those of the connections still there.
func TestHostForgetsTheItemsOfAConnectionThatLeft(t *testing.T) {
	bus := dbustest.Start(t)
	watcher := startQuietWatcher(t, bus)
	store := NewStore()
	host, err := NewHostOn(bus.Conn(t), store)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	if host.watcher != nil {
		t.Fatal("the host took the watcher role from the watcher on the bus")
	}
	leaving, staying := startItem(t, bus, "leaving"), startItem(t, bus, "staying")
	for _, item := range []*fakeItem{leaving, staying} {
		if err := watcher.Emit(statusnotifier.WatcherPath, statusnotifier.WatcherInterface+".StatusNotifierItemRegistered", item.conn.Names()[0]+statusnotifier.ItemPath); err != nil {
			t.Fatal(err)
		}
	}
	waitItems(t, store, func(i []Item) bool { return len(i) == 2 })
	if err := leaving.conn.Close(); err != nil {
		t.Fatal(err)
	}
	items := waitItems(t, store, func(i []Item) bool { return len(i) == 1 })
	if items[0].ID != "staying" {
		t.Fatalf("the host kept %+v, want the item whose connection stayed", items[0])
	}
}

// The host reads every signal of a tracked item, from the item and
// from its menu, and takes over none of the descriptors one carries:
// each is closed once the signal is handled.
func TestHostClosesTheDescriptorsOfTheSignalsItReads(t *testing.T) {
	bus := dbustest.Start(t)
	store := NewStore()
	host, err := NewHostOn(bus.Conn(t), store)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	item := startItem(t, bus, "handing")
	item.register(t)
	waitItems(t, store, func(i []Item) bool { return len(i) == 1 })
	pipe := dbustest.NewPipe(t)
	for _, emit := range []func() error{
		func() error {
			return item.conn.Emit(statusnotifier.ItemPath, statusnotifier.ItemInterface+".NewIcon", pipe.Write)
		},
		func() error {
			return item.conn.Emit(statusnotifier.ItemPath, dbusx.PropertiesChanged.Name(), statusnotifier.ItemInterface, map[string]dbus.Variant{"Handed": dbus.MakeVariant(pipe.Write)}, []string{})
		},
		func() error {
			return item.conn.Emit("/MenuBar", MenuIface+".LayoutUpdated", uint32(9), int32(0), pipe.Write)
		},
	} {
		if err := emit(); err != nil {
			t.Fatal(err)
		}
	}
	pipe.RequireEveryCopyClosed(t)
}

// The host hears an item's signals from the item alone, and only while
// it tracks the item: another connection's word at the item's path
// reads nothing, and an item that left takes the host's follow of its
// signals with it.
func TestHostFollowsTheSignalsOfTheItemsItTracksAlone(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	store := NewStore()
	host, err := NewHostOn(conn, store)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	untracked := dbustest.MatchRules(t, conn)
	item := startItem(t, bus, "app")
	item.register(t)
	waitItems(t, store, func(i []Item) bool { return len(i) == 1 })

	item.props.SetMust(statusnotifier.ItemInterface, "IconName", "second-icon")
	if err := bus.Conn(t).Emit(statusnotifier.ItemPath, statusnotifier.ItemInterface+".NewIcon"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(quietWindow)
	if items := store.Items(); len(items) != 1 || items[0].IconName != "first-icon" {
		t.Fatalf("items = %+v after another connection's NewIcon, want the first icon", items)
	}
	if err := item.conn.Emit(statusnotifier.ItemPath, statusnotifier.ItemInterface+".NewIcon"); err != nil {
		t.Fatal(err)
	}
	waitItems(t, store, func(i []Item) bool { return len(i) == 1 && i[0].IconName == "second-icon" })

	if err := item.conn.Close(); err != nil {
		t.Fatal(err)
	}
	waitItems(t, store, func(i []Item) bool { return len(i) == 0 })
	waittest.Until(t, func() bool { return slices.Equal(dbustest.MatchRules(t, conn), untracked) }, "the host to drop the item's match rules")
}

// fakeWatcher is a watcher another process serves: it lists items and
// tells hosts registering of each.
type fakeWatcher struct {
	conn   *dbus.Conn
	items  []string
	hosts  chan string
	answer chan struct{}
}

func (w *fakeWatcher) RegisterStatusNotifierHost(service string) *dbus.Error {
	w.hosts <- service
	return nil
}

func (w *fakeWatcher) Get(_, _ string) (dbus.Variant, *dbus.Error) {
	if w.answer != nil {
		<-w.answer
	}
	return dbus.MakeVariant(w.items), nil
}

func startExternalWatcher(t *testing.T, bus *dbustest.Bus, items ...string) *fakeWatcher {
	t.Helper()
	return serveWatcher(t, &fakeWatcher{conn: bus.Conn(t), items: append([]string{}, items...), hosts: make(chan string, 4)})
}

func serveWatcher(t *testing.T, w *fakeWatcher) *fakeWatcher {
	t.Helper()
	for _, iface := range []string{statusnotifier.WatcherInterface, dbusx.PropertiesInterface} {
		if err := w.conn.Export(w, statusnotifier.WatcherPath, iface); err != nil {
			t.Fatal(err)
		}
	}
	ownName(t, w.conn, statusnotifier.WatcherName, dbus.NameFlagDoNotQueue, dbus.RequestNameReplyPrimaryOwner)
	return w
}

// A host against another process's watcher hears the registrations of
// whichever connection owns the watcher name, closing the descriptors
// they carry, and joins a watcher that takes the name over.
func TestHostFollowsTheExternalWatcherFromOwnerToOwner(t *testing.T) {
	bus := dbustest.Start(t)
	first := startExternalWatcher(t, bus)
	store := NewStore()
	host, err := NewHostOn(bus.Conn(t), store)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	if host.watcher != nil {
		t.Fatal("the host took the watcher role from the running watcher")
	}
	waittest.For(t, first.hosts, "the host registering with the first watcher")
	one := startItem(t, bus, "one")
	pipe := dbustest.NewPipe(t)
	if err := first.conn.Emit(statusnotifier.WatcherPath, statusnotifier.WatcherInterface+".StatusNotifierHostRegistered", pipe.Write); err != nil {
		t.Fatal(err)
	}
	pipe.RequireEveryCopyClosed(t)
	if err := first.conn.Emit(statusnotifier.WatcherPath, statusnotifier.WatcherInterface+".StatusNotifierItemRegistered", one.conn.Names()[0]+statusnotifier.ItemPath); err != nil {
		t.Fatal(err)
	}
	waitItems(t, store, func(i []Item) bool { return len(i) == 1 && i[0].ID == "one" })

	if err := first.conn.Close(); err != nil {
		t.Fatal(err)
	}
	two := startItem(t, bus, "two")
	next := startExternalWatcher(t, bus, two.conn.Names()[0]+statusnotifier.ItemPath)
	if got := waittest.For(t, next.hosts, "the host registering with the next watcher"); got != host.conn.Names()[0] {
		t.Errorf("the next watcher was told of host %q, want %q", got, host.conn.Names()[0])
	}
	waitItems(t, store, func(i []Item) bool {
		return slices.ContainsFunc(i, func(it Item) bool { return it.ID == "two" })
	})
}

// scrollRecorder is an item's Scroll method, recording each call.
type scrollRecorder struct {
	calls dbustest.Var[[]string]
}

func (r *scrollRecorder) Scroll(delta int32, orientation string) *dbus.Error {
	r.calls.Update(func(c []string) []string {
		return append(slices.Clone(c), strconv.Itoa(int(delta))+" "+orientation)
	})
	return nil
}

// Scroll reaches the item with the delta and the spec's name of the
// orientation.
func TestActionsScrollSendsTheDeltaAndOrientation(t *testing.T) {
	bus := dbustest.Start(t)
	store := NewStore()
	host, err := NewHostOn(bus.Conn(t), store)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	item := startItem(t, bus, "wheel")
	rec := &scrollRecorder{}
	if err := item.conn.Export(rec, statusnotifier.ItemPath, statusnotifier.ItemInterface); err != nil {
		t.Fatal(err)
	}
	item.register(t)
	got := waitItems(t, store, func(i []Item) bool { return len(i) == 1 })[0]
	actions := host.Actions()
	if err := actions.Scroll(context.Background(), got, 120, ScrollVertical); err != nil {
		t.Fatalf("Scroll vertical: %v", err)
	}
	if err := actions.Scroll(context.Background(), got, -240, ScrollHorizontal); err != nil {
		t.Fatalf("Scroll horizontal: %v", err)
	}
	if calls := rec.calls.Load(); !slices.Equal(calls, []string{"120 vertical", "-240 horizontal"}) {
		t.Errorf("Scroll calls = %q, want the deltas with their orientations", calls)
	}
}
