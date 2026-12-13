package sni

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// D-Bus names for the SNI protocol.
const (
	WatcherName  = "org.kde.StatusNotifierWatcher"
	WatcherPath  = "/StatusNotifierWatcher"
	WatcherIface = "org.kde.StatusNotifierWatcher"
	HostIface    = "org.kde.StatusNotifierHost"
	ItemIface    = "org.kde.StatusNotifierItem"
	// ProtocolVersion is the watcher's advertised protocol version.
	ProtocolVersion = int32(0)
)

// Discovery cadences.
var (
	// probeTimeout is how long a name on the bus has to answer the
	// orphan scan's read of it.
	probeTimeout = 500 * time.Millisecond
	// menuDebounce coalesces a burst of DBusMenu change signals into
	// one refetch.
	menuDebounce = 100 * time.Millisecond
)

const (
	busIface          = "org.freedesktop.DBus"
	errNameHasNoOwner = busIface + ".Error.NameHasNoOwner"
)

// answerTimeout is how long a peer, a tray item or an external watcher,
// has to answer a call of the host's: the D-Bus default.
const answerTimeout = 25 * time.Second

// Host plays the host role against a watcher (ours or an existing
// one), tracks items and their property changes, and hands out the
// item controls.
type Host struct {
	conn  *dbus.Conn
	store *Store

	// unserve drops the watcher's name and object, nil unless the
	// watcher role is ours.
	unserve func()
	watcher *watcher // non-nil: we serve the watcher role ourselves
	// externalAsOf sequences the bus's answer naming the watcher
	// another process serves, which the signal loop follows when
	// watcher is nil: only an owner change announced after it is news.
	externalAsOf dbus.Sequence
	// ctx ends with Close, and with it every call under way and
	// everything the host started, which work counts.
	ctx    context.Context
	cancel context.CancelFunc
	work   sync.WaitGroup
	// synced closes once the host's first look at the bus is over: the
	// orphan scan of a host serving the watcher, or the read of another
	// watcher's registrations.
	synced chan struct{}
	// timeout is how long a peer has to answer, and failed is told what
	// could not be read of an item or of an external watcher, on the
	// goroutine that found out.
	timeout time.Duration
	failed  func(error)
	// names follows the bus names that lose their owner, each handed to
	// the signal loop through vanished; external follows whichever
	// connection owns the watcher name, and hands the signal loop what
	// it says through events.
	names    *dbusx.Watch
	vanished chan nameLoss
	external *dbusx.Watch
	events   chan func()
	// tracks hands the signal loop the items to read from the goroutines
	// that find them, and results what was read of each: items are
	// tracked and forgotten on the signal loop alone. discovers hands it
	// the names the orphan scan has not heard of.
	tracks    chan string
	discovers chan discovery
	results   chan reading
	// reads are the reads under way, by item key, owners maps each
	// tracked item's key to its connection's unique name, so a lost
	// name resolves to the items it brought, and follows are the watches
	// of the items' signals, by item key. All are the signal loop's own.
	reads   map[string]*read
	owners  map[string]string
	follows map[string]*itemFollow

	mu sync.Mutex
	// menus are the open menus' change feeds, by item key.
	menus map[string][]chan struct{}
	// pixmapSizes counts the consumers wanting each pixmap size, in
	// device pixels; retrack asks the signal loop to re-read every item
	// when the set of sizes changes.
	pixmapSizes map[int]int
	retrack     chan struct{}
}

// Synced closes once the host has first looked over the bus for the
// items already on it, or has stopped.
func (h *Host) Synced() <-chan struct{} { return h.synced }

// NewHostOn runs the host on conn, which stays the caller's, and claims
// the roles: when no watcher is running, this process becomes the
// watcher and hosts against itself.
func NewHostOn(conn *dbus.Conn, store *Store) (*Host, error) {
	return newHost(conn, store, answerTimeout, logutil.Logged("sni"))
}

func newHost(conn *dbus.Conn, store *Store, timeout time.Duration, failed func(error)) (*Host, error) {
	h := idleHost(conn, store, timeout, failed)
	if err := h.claim(); err != nil {
		h.cancel()
		return nil, errors.Join(err, h.release())
	}
	h.work.Go(h.run)
	sync := h.orphanScan
	if h.watcher == nil {
		sync = h.resync
	}
	h.work.Go(func() {
		defer close(h.synced)
		sync()
	})
	return h, nil
}

// idleHost is a host that has claimed no role and runs no signal loop
// yet.
func idleHost(conn *dbus.Conn, store *Store, timeout time.Duration, failed func(error)) *Host {
	ctx, cancel := context.WithCancel(context.Background())
	return &Host{
		conn:        conn,
		store:       store,
		ctx:         ctx,
		cancel:      cancel,
		timeout:     timeout,
		failed:      failed,
		vanished:    make(chan nameLoss),
		events:      make(chan func()),
		tracks:      make(chan string),
		discovers:   make(chan discovery),
		results:     make(chan reading),
		reads:       make(map[string]*read),
		owners:      make(map[string]string),
		follows:     make(map[string]*itemFollow),
		menus:       make(map[string][]chan struct{}),
		pixmapSizes: make(map[int]int),
		retrack:     make(chan struct{}, 1),
		synced:      make(chan struct{}),
	}
}

// answer is the context of the calls of one exchange with a peer: it
// ends with the host, and once the peer has had the timeout to answer.
func (h *Host) answer() (context.Context, context.CancelFunc) {
	return context.WithTimeout(h.ctx, h.timeout)
}

func (h *Host) claim() error {
	if err := h.subscribe(); err != nil {
		return err
	}
	if err := h.claimWatcher(); err != nil {
		return err
	}
	if h.watcher == nil {
		return h.registerHost()
	}
	return nil
}

// Actions returns the item controls on the host's connection.
func (h *Host) Actions() *Actions { return &Actions{conn: h.conn} }

// claimWatcher exports the watcher object and requests its name when
// nobody owns it; h.watcher stays nil when a watcher already runs.
func (h *Host) claimWatcher() error {
	var owner string
	call := h.conn.BusObject().Call("org.freedesktop.DBus.GetNameOwner", 0, WatcherName)
	if err := call.Store(&owner); err == nil && owner != "" {
		h.externalAsOf = call.ResponseSequence
		return nil
	}
	w := newWatcher(h)
	release, err := dbusx.Serve(h.conn, dbusx.Service{Name: WatcherName, Path: WatcherPath, Interface: WatcherIface, Methods: w, Properties: w.properties()})
	if errors.Is(err, dbusx.ErrNameTaken) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("sni: serve the watcher: %w", err)
	}
	h.unserve = release
	h.watcher = w
	return nil
}

// registerHost announces the host to an external watcher.
func (h *Host) registerHost() error {
	ctx, cancel := h.answer()
	defer cancel()
	const method = WatcherIface + ".RegisterStatusNotifierHost"
	if err := h.conn.Object(WatcherName, WatcherPath).CallWithContext(ctx, method, 0, h.conn.Names()[0]).Err; err != nil {
		return fmt.Errorf("sni: %s within %s: %w", method, h.timeout, err)
	}
	return nil
}

// subscribe watches the bus names that lose their owner (for the
// watcher role and item exits), and the watcher name's owner, before
// the host asks who that is.
func (h *Host) subscribe() error {
	names, err := dbusx.WatchSignals(context.Background(), h.conn, dbusx.FromBus(),
		logutil.Logged("sni"),
		dbusx.OnNameLost(func(name string, announced dbus.Sequence) error {
			select {
			case h.vanished <- nameLoss{name: name, announced: announced}:
			case <-h.ctx.Done():
			}
			return nil
		}))
	if err != nil {
		return fmt.Errorf("sni: %w", err)
	}
	h.names = names
	external, err := dbusx.WatchSignals(context.Background(), h.conn, dbusx.FromOwner(WatcherName), h.failed, h.externalRoutes()...)
	if err != nil {
		return fmt.Errorf("sni: %w", err)
	}
	h.external = external
	return nil
}

// stopWatch stops w, reporting what stopping it met but the connection
// having closed.
func stopWatch(w *dbusx.Watch) error {
	if err := w.Stop(); err != nil && !errors.Is(err, dbusx.ErrDisconnected) {
		return fmt.Errorf("sni: %w", err)
	}
	return nil
}

func (h *Host) release() error {
	var errs []error
	for _, w := range []**dbusx.Watch{&h.names, &h.external} {
		if *w != nil {
			errs = append(errs, stopWatch(*w))
			*w = nil
		}
	}
	for key, f := range h.follows {
		errs = append(errs, f.stop())
		delete(h.follows, key)
	}
	if h.unserve != nil {
		h.unserve()
		h.unserve = nil
	}
	return errors.Join(errs...)
}

// run is the signal loop: it consumes what the watches hand it, the
// vanished names, the items to read and what was read of them until
// Close or the end of the connection, which ends the host's other work
// with it.
func (h *Host) run() {
	defer h.cancel()
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-h.names.Done():
			return
		case event := <-h.events:
			event()
		case loss := <-h.vanished:
			h.nameLost(loss)
		case reg := <-h.tracks:
			h.registered(reg)
		case d := <-h.discovers:
			h.discover(d)
		case res := <-h.results:
			h.finish(res)
		case <-h.retrack:
			h.retrackAll()
		}
	}
}

// retrackAll reads every item again for the pixmap sizes wanted now:
// the stored ones, and the ones whose first read is under way, which
// asked for the sizes wanted before.
func (h *Host) retrackAll() {
	for _, r := range h.reads {
		r.again |= everyProperty
	}
	for _, it := range h.store.Items() {
		h.track(it.Key(), everyProperty)
	}
}

// onLoop has the signal loop run event, from a watch's goroutine.
func (h *Host) onLoop(event func()) {
	select {
	case h.events <- event:
	case <-h.ctx.Done():
	}
}

// WantPixmapSize asks the host to keep, of every pixmap property, the
// pixmap BestPixmap picks for px device pixels, until release. Items
// are read again whenever the set of wanted sizes changes, so a new
// size is served at once and a dropped one frees its pixmaps. It
// panics on a non-positive size, a programming error.
func (h *Host) WantPixmapSize(px int) (release func()) {
	if px <= 0 {
		panic(fmt.Sprintf("sni: invalid pixmap size %d", px))
	}
	h.mu.Lock()
	h.pixmapSizes[px]++
	added := h.pixmapSizes[px] == 1
	h.mu.Unlock()
	if added {
		h.requestRetrack()
	}
	return sync.OnceFunc(func() {
		h.mu.Lock()
		h.pixmapSizes[px]--
		removed := h.pixmapSizes[px] == 0
		if removed {
			delete(h.pixmapSizes, px)
		}
		h.mu.Unlock()
		if removed {
			h.requestRetrack()
		}
	})
}

func (h *Host) requestRetrack() {
	select {
	case h.retrack <- struct{}{}:
	default:
	}
}

// wantedPixmapSizes lists the wanted sizes, ascending.
func (h *Host) wantedPixmapSizes() []int {
	h.mu.Lock()
	defer h.mu.Unlock()
	sizes := make([]int, 0, len(h.pixmapSizes))
	for px := range h.pixmapSizes {
		sizes = append(sizes, px)
	}
	slices.Sort(sizes)
	return sizes
}

// externalRoutes hand the signal loop an external watcher's
// registrations, and its name passing from one owner to the next: a
// watcher that takes the name over is told of the host and asked for
// its items. Our own watcher tracks directly, so the loop drops what
// they say while the host serves the watcher role.
func (h *Host) externalRoutes() []dbusx.Route {
	return []dbusx.Route{
		dbusx.OnOthers(WatcherIface, WatcherPath, func(sig *dbus.Signal) error {
			reg, _ := firstString(sig.Body)
			name := sig.Name
			h.onLoop(func() {
				if h.watcher != nil {
					return
				}
				switch name {
				case WatcherIface + ".StatusNotifierItemRegistered":
					h.registered(reg)
				case WatcherIface + ".StatusNotifierItemUnregistered":
					bus, path := ParseAddress(reg)
					h.forget(bus, path)
				}
			})
			return sig.CloseFDs()
		}),
		dbusx.OnOwnerChange(WatcherName, func(_, owner string, announced dbus.Sequence) error {
			h.onLoop(func() {
				if h.watcher != nil || announced <= h.externalAsOf || owner == "" {
					return
				}
				h.work.Go(h.rejoin)
			})
			return nil
		}),
	}
}

// rejoin announces the host to a watcher that took the name over and
// reads the items registered with it.
func (h *Host) rejoin() {
	if err := h.registerHost(); err != nil {
		if h.ctx.Err() == nil {
			h.failed(err)
		}
		return
	}
	h.resync()
}

// itemFollow is the watch of one item's signals, from whichever
// connection owns its bus name: the item's own, at its path, and its
// menu's, from any of its objects.
type itemFollow struct {
	watch *dbusx.Watch
}

// menuLayoutUpdated and menuItemsUpdated are the DBusMenu changes an
// open menu refetches for.
var (
	menuLayoutUpdated = dbusx.NewSignal[struct{}](MenuIface, "LayoutUpdated")
	menuItemsUpdated  = dbusx.NewSignal[struct{}](MenuIface, "ItemsPropertiesUpdated")
)

// followItem watches the signals of the item at path on bus: any of
// the item's has the signal loop read again, while f is still its
// follow, the properties it announces (signalProperties, and those
// PropertiesChanged names), and a change
// of its menu ticks the menu's open feeds.
func (h *Host) followItem(bus, path string) (*itemFollow, error) {
	key := bus + path
	f := &itemFollow{}
	changed := func(want properties) {
		if want == 0 {
			return
		}
		h.onLoop(func() {
			if h.follows[key] == f {
				h.track(key, want)
			}
		})
	}
	menuChanged := func(menu dbus.ObjectPath, _ struct{}, _ dbus.Sequence) error {
		if it, ok := h.store.Get(key); ok && it.MenuPath == string(menu) {
			h.notifyMenu(key)
		}
		return nil
	}
	watch, err := dbusx.WatchSignals(h.ctx, h.conn, dbusx.FromOwner(bus), h.failed,
		dbusx.OnOthers(ItemIface, dbus.ObjectPath(path), func(sig *dbus.Signal) error {
			changed(signalProperties(strings.TrimPrefix(sig.Name, ItemIface+".")))
			return sig.CloseFDs()
		}),
		dbusx.On(dbusx.PropertiesChanged, dbus.ObjectPath(path), func(c dbusx.ChangedProperties, _ dbus.Sequence) error {
			changed(changedProperties(c))
			return nil
		}).WithArg0(ItemIface),
		dbusx.OnUnder(menuLayoutUpdated, "/", menuChanged),
		dbusx.OnUnder(menuItemsUpdated, "/", menuChanged),
	)
	if err != nil {
		return nil, fmt.Errorf("follow item %s: %w", key, err)
	}
	f.watch = watch
	return f, nil
}

func (f *itemFollow) stop() error { return stopWatch(f.watch) }

// unfollow stops f off the signal loop: its handlers may be waiting on
// the loop.
func (h *Host) unfollow(f *itemFollow) {
	if f == nil {
		return
	}
	h.work.Go(func() {
		if err := f.stop(); err != nil {
			h.failed(err)
		}
	})
}

// nameLoss is the bus announcing that a name lost its owner, and the
// announcement's sequence on the host's connection.
type nameLoss struct {
	name      string
	announced dbus.Sequence
}

// nameLost drops what a connection that left the bus registered, and
// has each read under way know of the loss: the item it brings may
// have answered before its name was lost.
func (h *Host) nameLost(loss nameLoss) {
	for _, r := range h.reads {
		r.lost = append(r.lost, loss)
	}
	if h.watcher != nil {
		h.watcher.nameVanished(loss)
		return
	}
	h.forgetName(loss.name)
}

// firstString is a one-string signal body.
func firstString(body []any) (string, bool) {
	if len(body) != 1 {
		return "", false
	}
	s, ok := body[0].(string)
	return s, ok
}

// resync reads an external watcher's RegisteredStatusNotifierItems.
func (h *Host) resync() {
	ctx, cancel := h.answer()
	defer cancel()
	regs, err := registrations(ctx, h.conn)
	if err != nil {
		if h.ctx.Err() == nil {
			h.failed(fmt.Errorf("within %s: %w", h.timeout, err))
		}
		return
	}
	for _, reg := range regs {
		h.requestTrack(reg)
	}
}

// orphanScan reads every other unique name once for a
// StatusNotifierItem and registers the ones that answer: items that
// registered with a watcher that has since gone away (a shell restart)
// do not re-register on their own, while items that start later
// register with this watcher, or re-register as its name appears. The
// scan is over once every name it listed has answered or is read
// already.
func (h *Host) orphanScan() {
	var names []string
	if err := h.conn.BusObject().CallWithContext(h.ctx, "org.freedesktop.DBus.ListNames", 0).Store(&names); err != nil {
		if h.ctx.Err() == nil {
			h.failed(fmt.Errorf("listing the bus names to scan for items: %w", err))
		}
		return
	}
	own := h.conn.Names()[0]
	var scanned []chan struct{}
	for _, name := range names {
		if !strings.HasPrefix(name, ":") || name == own || h.watcher.registered(name) {
			continue
		}
		scanned = append(scanned, h.requestDiscovery(name))
	}
	for _, done := range scanned {
		select {
		case <-done:
		case <-h.ctx.Done():
			return
		}
	}
}

// discovery is a name on the bus the orphan scan has not heard of, and
// done closes once the host's look at it is over.
type discovery struct {
	name string
	done chan struct{}
}

// requestDiscovery has the signal loop look at a name the orphan scan
// has not heard of, from any other goroutine, and returns the channel
// its look closes.
func (h *Host) requestDiscovery(name string) chan struct{} {
	d := discovery{name: name, done: make(chan struct{})}
	select {
	case h.discovers <- d:
	case <-h.ctx.Done():
		close(d.done)
	}
	return d.done
}

// discover reads the name at the default path for an item, into the
// store and the watcher both when it answers: a name the host already
// reads or tracks is no orphan, and its look is over at once, so a
// registration racing the scan shares the read the scan started rather
// than adding one to the item.
func (h *Host) discover(d discovery) {
	bus, path := ParseAddress(d.name)
	key := bus + path
	if r := h.reads[key]; r != nil {
		r.done = append(r.done, d.done)
		return
	}
	if _, tracked := h.owners[key]; tracked {
		close(d.done)
		return
	}
	h.start(&read{reg: d.name, want: everyProperty, timeout: probeTimeout, discovery: true, done: []chan struct{}{d.done}})
}

// read is one read of an item under way. again are the properties to
// read once more, asked for meanwhile: what this read brings may
// predate that.
// lost are the names that lost their owner meanwhile.
// discovery marks the read the orphan scan started of a name nothing
// has heard of, which no item has to answer, and done are what waits
// for the read to end.
type read struct {
	reg       string
	want      properties
	timeout   time.Duration
	discovery bool
	again     properties
	lost      []nameLoss
	done      []chan struct{}
}

// settle closes what waits for the read to end.
func (r *read) settle() {
	for _, done := range r.done {
		close(done)
	}
	r.done = nil
}

// lostSince reports whether one of names lost its owner after the
// message sequenced answered: a sequence orders what the host's
// connection read, replies and announcements alike.
func (r *read) lostSince(answered dbus.Sequence, names ...string) bool {
	return slices.ContainsFunc(r.lost, func(loss nameLoss) bool {
		return loss.announced > answered && slices.Contains(names, loss.name)
	})
}

// reading is what a read brought back: the item, the sequence of its
// answer and the unique name of the connection serving it, or why it
// could not be read, and the follow of its signals the read set up.
type reading struct {
	of        *read
	bus, path string
	follow    *itemFollow
	item      *Item
	answered  dbus.Sequence
	owner     string
	err       error
}

// requestTrack has the signal loop track an item, from any other
// goroutine.
func (h *Host) requestTrack(reg string) {
	select {
	case h.tracks <- reg:
	case <-h.ctx.Done():
	}
}

// track starts reading the wanted properties of one item.
func (h *Host) track(reg string, want properties) {
	h.start(&read{reg: reg, want: want, timeout: h.timeout})
}

// registered reads an item a watcher has registered, unless the host
// reads or tracks it already: what a read under way brings, and what
// the signals of a tracked item keep current, is not read a second
// time.
func (h *Host) registered(reg string) {
	bus, path := ParseAddress(reg)
	key := bus + path
	if _, reading := h.reads[key]; reading {
		return
	}
	if _, tracked := h.owners[key]; tracked {
		return
	}
	h.track(reg, everyProperty)
}

// start starts the read of one item, off the signal loop, which finish
// hears from; an item not stored yet is read whole. An item has one
// read under way at most: asked for again meanwhile, it is read once
// more when that one ends, for every property asked for since. The
// read of an item whose signals nothing follows yet follows them
// first, so no change after its answer goes unheard.
func (h *Host) start(r *read) {
	bus, path := ParseAddress(r.reg)
	key := bus + path
	if under, reading := h.reads[key]; reading {
		if !r.discovery {
			under.again |= r.want
		}
		under.done = append(under.done, r.done...)
		return
	}
	h.reads[key] = r
	reader := itemReader{conn: h.conn, sizes: h.wantedPixmapSizes()}
	fetch := h.read
	if h.follows[key] == nil {
		fetch = h.followAndRead
	}
	base, known := h.store.Get(key)
	if !known {
		base, r.want = Item{Bus: bus, Path: path}, everyProperty
	}
	h.work.Go(func() {
		res := fetch(r, base, reader)
		select {
		case h.results <- res:
		case <-h.ctx.Done():
			r.settle()
			if res.follow == nil {
				return
			}
			if err := res.follow.stop(); err != nil {
				h.failed(err)
			}
		}
	})
}

// followAndRead follows the item's signals, then reads it.
func (h *Host) followAndRead(r *read, base Item, reader itemReader) reading {
	follow, err := h.followItem(base.Bus, base.Path)
	if err != nil {
		return reading{of: r, bus: base.Bus, path: base.Path, owner: base.Bus, err: err}
	}
	res := h.read(r, base, reader)
	res.follow = follow
	return res
}

// read fetches what the read asks for of the item over base and the
// owner of its bus name, which have the read's timeout to answer.
func (h *Host) read(r *read, base Item, reader itemReader) reading {
	bus, path := base.Bus, base.Path
	res := reading{of: r, bus: bus, path: path, owner: bus}
	ctx, cancel := context.WithTimeout(h.ctx, r.timeout)
	defer cancel()
	if r.discovery {
		res.item, res.answered, res.err = reader.servedItem(ctx, bus, path)
	} else {
		res.item, res.answered, res.err = reader.properties(ctx, base, r.want)
	}
	if res.err == nil && !strings.HasPrefix(bus, ":") {
		res.owner, res.err = dbusx.NameOwner(ctx, h.conn, bus)
	}
	if res.err != nil {
		res.err = fmt.Errorf("read item %s%s within %s: %w", bus, path, r.timeout, res.err)
	}
	return res
}

// finish stores what a read brought back and remembers the item's
// owner, unless the item was forgotten while it was read, or its bus
// name or its owner left the bus after it answered: that loss is
// handled, and nothing would forget the item again. A read that failed
// is reported and leaves the item as it was, save for the orphan
// scan's, which no name has to answer. An item the scan found joins the
// watcher's list. An item left untracked, and not to be read again, is
// no longer followed.
func (h *Host) finish(res reading) {
	key := res.bus + res.path
	if h.reads[key] != res.of {
		h.unfollow(res.follow)
		res.of.settle()
		return
	}
	delete(h.reads, key)
	if res.follow != nil {
		h.follows[key] = res.follow
	}
	switch {
	case res.err != nil:
		if !res.of.discovery {
			h.failed(res.err)
		}
	case !res.of.lostSince(res.answered, res.bus, res.owner):
		h.owners[key] = res.owner
		h.store.Put(res.item)
		if res.of.discovery && h.watcher != nil {
			h.watcher.found(res.of.reg)
		}
	}
	if res.of.again != 0 {
		h.track(key, res.of.again)
	}
	if _, tracked := h.owners[key]; !tracked {
		h.unfollow(h.follows[key])
		delete(h.follows, key)
	}
	res.of.settle()
}

// forget drops one item, the follow of its signals, and what a read of
// it under way brings.
func (h *Host) forget(bus, path string) {
	key := bus + path
	delete(h.owners, key)
	delete(h.reads, key)
	h.unfollow(h.follows[key])
	delete(h.follows, key)
	h.store.Remove(bus, path)
}

// forgetName drops every item a vanished connection owned (an external
// watcher normally unregisters them, but a crashed item may not be).
func (h *Host) forgetName(name string) {
	for _, it := range h.store.Items() {
		if h.owners[it.Key()] == name || it.Bus == name {
			h.forget(it.Bus, it.Path)
		}
	}
}

// WatchMenu returns a feed that ticks (debounced) whenever the item's
// menu layout or properties change, for as long as a menu is open;
// stop releases it and closes the feed, once however often it is
// called.
func (h *Host) WatchMenu(key string) (<-chan struct{}, func()) {
	raw := make(chan struct{}, 1)
	out := make(chan struct{}, 1)
	h.mu.Lock()
	h.menus[key] = append(h.menus[key], raw)
	h.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(out)
		var timer <-chan time.Time
		for {
			select {
			case <-done:
				return
			case <-raw:
				timer = time.After(menuDebounce)
			case <-timer:
				timer = nil
				select {
				case out <- struct{}{}:
				default:
				}
			}
		}
	}()
	stop := sync.OnceFunc(func() {
		h.mu.Lock()
		feeds := h.menus[key]
		for i, ch := range feeds {
			if ch == raw {
				h.menus[key] = append(feeds[:i], feeds[i+1:]...)
				break
			}
		}
		h.mu.Unlock()
		close(done)
	})
	return out, stop
}

// notifyMenu ticks an item's open menu feeds.
func (h *Host) notifyMenu(key string) {
	h.mu.Lock()
	feeds := append([]chan struct{}(nil), h.menus[key]...)
	h.mu.Unlock()
	for _, ch := range feeds {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Close ends the calls under way, waits for the loop and everything
// else the host started, and takes back the matches, the watch on bus
// names, the watcher object and its name; the connection stays open.
func (h *Host) Close() error {
	h.cancel()
	h.work.Wait()
	return h.release()
}

// watcher is the exported StatusNotifierWatcher.
// A registration asks the bus whether its name still has an owner
// before the item is recorded: checking counts the registrations of a
// name under way, and lost is when the bus announced, during one, that
// the name lost its owner.
type watcher struct {
	host    *Host
	ownerOf func(name string) (answered dbus.Sequence, err error)

	mu       sync.Mutex
	items    []string
	hosts    []string
	checking map[string]int
	lost     map[string]dbus.Sequence
}

func newWatcher(h *Host) *watcher {
	w := &watcher{host: h, hosts: []string{h.conn.Names()[0]}, checking: map[string]int{}, lost: map[string]dbus.Sequence{}}
	w.ownerOf = w.askOwner
	return w
}

func (w *watcher) askOwner(name string) (dbus.Sequence, error) {
	ctx, cancel := w.host.answer()
	defer cancel()
	var owner string
	call := w.host.conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, name)
	return call.ResponseSequence, call.Store(&owner)
}

// RegisterStatusNotifierItem accepts an item. A bare object path is
// the sender's own (sender + path), as the spec allows; anything else
// is a bus name.
func (w *watcher) RegisterStatusNotifierItem(sender dbus.Sender, service string) *dbus.Error {
	if strings.HasPrefix(service, "/") {
		service = string(sender) + service
	}
	w.register(service)
	return nil
}

// register records an item, announces it, and tracks it, unless its
// bus name has no owner by the time the bus answers whether it has, or
// the bus announced its loss after that answer while the name was
// checked: that loss has been handled, and nothing would drop the item
// again. A bus name alone and that name at the default path are one
// item: the orphan scan registers the bare name while the item itself
// may register name/StatusNotifierItem, and either order must leave
// one entry.
func (w *watcher) register(service string) {
	bus, path := ParseAddress(service)
	w.mu.Lock()
	if w.knowsLocked(bus, path) {
		w.mu.Unlock()
		return
	}
	w.checking[bus]++
	w.mu.Unlock()
	answered, err := w.ownerOf(bus)
	w.mu.Lock()
	lost, wasLost := w.lost[bus]
	if w.checking[bus]--; w.checking[bus] == 0 {
		delete(w.checking, bus)
		delete(w.lost, bus)
	}
	if err != nil || wasLost && lost > answered || w.knowsLocked(bus, path) {
		w.mu.Unlock()
		if derr, ok := errors.AsType[dbus.Error](err); err != nil && (!ok || derr.Name != errNameHasNoOwner) {
			w.host.failed(fmt.Errorf("register %s: the owner of %s: %w", service, bus, err))
		}
		return
	}
	w.items = append(w.items, service)
	w.mu.Unlock()
	w.announce("StatusNotifierItemRegistered", service)
	w.host.requestTrack(service)
}

// found records the item the orphan scan read, announcing it: the scan
// is a registration as much as the item's own, and the two leave one
// entry between them.
func (w *watcher) found(service string) {
	bus, path := ParseAddress(service)
	w.mu.Lock()
	if w.knowsLocked(bus, path) {
		w.mu.Unlock()
		return
	}
	w.items = append(w.items, service)
	w.mu.Unlock()
	w.announce("StatusNotifierItemRegistered", service)
}

func (w *watcher) knowsLocked(bus, path string) bool {
	return slices.ContainsFunc(w.items, func(s string) bool {
		b, p := ParseAddress(s)
		return b == bus && p == path
	})
}

// registered reports whether a bus name has any item registered.
func (w *watcher) registered(name string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, s := range w.items {
		if s == name || strings.HasPrefix(s, name+"/") {
			return true
		}
	}
	return false
}

// nameVanished unregisters the items and hosts of a connection that
// left the bus.
func (w *watcher) nameVanished(loss nameLoss) {
	name := loss.name
	w.mu.Lock()
	if w.checking[name] > 0 {
		w.lost[name] = max(w.lost[name], loss.announced)
	}
	var removed []string
	kept := w.items[:0]
	for _, s := range w.items {
		if s == name || strings.HasPrefix(s, name+"/") {
			removed = append(removed, s)
			continue
		}
		kept = append(kept, s)
	}
	w.items = kept
	hostGone, emptied := false, false
	for i, h := range w.hosts {
		if h == name {
			w.hosts = append(w.hosts[:i], w.hosts[i+1:]...)
			hostGone, emptied = true, len(w.hosts) == 0
			break
		}
	}
	w.mu.Unlock()
	for _, s := range removed {
		w.announce("StatusNotifierItemUnregistered", s)
		bus, path := ParseAddress(s)
		w.host.forget(bus, path)
	}
	if hostGone && emptied {
		w.announce("StatusNotifierHostUnregistered")
	}
}

// RegisterStatusNotifierHost accepts a host; the first one beyond our
// own announces itself.
func (w *watcher) RegisterStatusNotifierHost(service string) *dbus.Error {
	w.mu.Lock()
	if slices.Contains(w.hosts, service) {
		w.mu.Unlock()
		return nil
	}
	w.hosts = append(w.hosts, service)
	w.mu.Unlock()
	w.announce("StatusNotifierHostRegistered")
	return nil
}

// announce emits the watcher's signal member, about service when it
// names one, reporting a signal that could not be sent.
func (w *watcher) announce(member string, service ...string) {
	args := make([]any, len(service))
	for i, s := range service {
		args[i] = s
	}
	if err := w.host.conn.Emit(WatcherPath, WatcherIface+"."+member, args...); err != nil {
		w.host.failed(fmt.Errorf("announce %s: %w", strings.Join(append([]string{member}, service...), " "), err))
	}
}

// properties are the watcher's three read-only properties.
func (w *watcher) properties() dbusx.Getters {
	locked := func(read func() any) func() any {
		return func() any {
			w.mu.Lock()
			defer w.mu.Unlock()
			return read()
		}
	}
	return dbusx.Getters{
		"RegisteredStatusNotifierItems":  locked(func() any { return slices.Clone(w.items) }),
		"IsStatusNotifierHostRegistered": locked(func() any { return len(w.hosts) > 0 }),
		"ProtocolVersion":                func() any { return ProtocolVersion },
	}
}

// Actions drives one item (the bar's click handlers).
type Actions struct {
	conn *dbus.Conn
}

// Activate sends the primary activation at the given coordinates.
func (a *Actions) Activate(ctx context.Context, it Item, x, y int32) error {
	return a.conn.Object(it.Bus, dbus.ObjectPath(it.Path)).CallWithContext(ctx, ItemIface+".Activate", 0, x, y).Err
}

// SecondaryActivate sends the middle-click activation.
func (a *Actions) SecondaryActivate(ctx context.Context, it Item, x, y int32) error {
	return a.conn.Object(it.Bus, dbus.ObjectPath(it.Path)).CallWithContext(ctx, ItemIface+".SecondaryActivate", 0, x, y).Err
}

// ContextMenu asks the item to show its own menu.
func (a *Actions) ContextMenu(ctx context.Context, it Item, x, y int32) error {
	return a.conn.Object(it.Bus, dbus.ObjectPath(it.Path)).CallWithContext(ctx, ItemIface+".ContextMenu", 0, x, y).Err
}

// Scroll sends a scroll delta along orientation.
func (a *Actions) Scroll(ctx context.Context, it Item, delta int32, orientation ScrollOrientation) error {
	return a.conn.Object(it.Bus, dbus.ObjectPath(it.Path)).CallWithContext(ctx, ItemIface+".Scroll", 0, delta, string(orientation)).Err
}

// IsWatcher reports whether this process serves the watcher role.
func (h *Host) IsWatcher() bool { return h.watcher != nil }
