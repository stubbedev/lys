// Package atspi is the in-process AT-SPI bridge (#65): it serves the
// widget tree's accessibility semantics (widget.Describe and the
// semantic roles, the plain-Go model of widget/a11y.go) over D-Bus in
// the AT-SPI2 shape, so screen readers and tools like accerciser can
// walk a lys-ui application. It ships in every build; the application
// starts it when the desktop asks for assistive technologies
// (org.a11y.Status, status.go), so without one it costs nothing.
//
// The bridge is snapshot-driven and nothing it does on the loop waits on
// a bus. Serve runs off the loop. The bridge's one goroutine sleeps until
// the scene marks a change (Scene.WatchA11y), waits for the frame the
// change owes, and has a sampling pass run on the application's loop
// goroutine (Scene.Invoke), describing every widget again into a tree of
// widget.A11yState snapshots keyed by stable widget identity, which
// shares every node that stands as it was with the tree before it. It
// publishes the tree and turns the nodes it added, replaced and dropped into
// the AT-SPI events it sends: focus (and state-changed focused), state-changed
// (checked, pressed, selected, expandable, expanded, enabled, sensitive,
// editable), window activate and deactivate (and state-changed active),
// text-changed, text-selection-changed, text-caret-moved,
// property-change (name, value), bounds-changed, children-changed for
// tree updates, and the Cache's add/remove. Handlers answer D-Bus method calls from the published
// snapshot only, never touching widgets off the loop goroutine.
package atspi

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/ui/internal/atspi/proto"
	"github.com/stubbedev/lys/ui/widget"
)

// AT-SPI2 role enum values (atspi-constants.h AtspiRole) for the roles
// the semantic model carries; everything else maps to FILLER, the
// container role AT-SPI uses for unlabeled layout widgets.
const (
	roleInvalid      uint32 = 0
	roleApplication  uint32 = 75
	roleCalendar     uint32 = 5
	roleCheckBox     uint32 = 7
	roleCheckItem    uint32 = 8
	roleColorChooser uint32 = 9
	roleComboBox     uint32 = 11
	roleEntry        uint32 = 79
	roleFiller       uint32 = 20
	roleImage        uint32 = 27
	roleLabel        uint32 = 29
	roleLevelBar     uint32 = 103
	roleList         uint32 = 31
	roleListItem     uint32 = 32
	roleParagraph    uint32 = 73
	rolePasswordText uint32 = 40
	roleTerminal     uint32 = 60
	roleFrame        uint32 = 23
	roleHeading      uint32 = 83
	roleDocumentText uint32 = 94
	roleMenu         uint32 = 33
	roleMenuItem     uint32 = 35
	roleNotification uint32 = 101
	roleChart        uint32 = 80
	roleProgressBar  uint32 = 42
	rolePushButton   uint32 = 43
	roleRadioButton  uint32 = 44
	roleRadioItem    uint32 = 45
	roleScrollBar    uint32 = 48
	roleScrollPane   uint32 = 49
	roleSeparator    uint32 = 50
	roleSlider       uint32 = 51
	roleSplitPane    uint32 = 53
	rolePageTabList  uint32 = 38
	roleSwitch       uint32 = 130
	roleToggleButton uint32 = 62
	roleTextArea     uint32 = 60 // terminal; multi-line text in lys-ui
)

// AT-SPI2 state enum values (atspi-constants.h AtspiStateType).
const (
	stateActive            = proto.StateActive
	stateChecked    uint32 = 4
	stateEditable   uint32 = 7
	stateEnabled    uint32 = 8
	stateExpandable uint32 = 9
	stateExpanded   uint32 = 10
	stateFocusable  uint32 = 11
	stateFocused    uint32 = 12
	stateMultiLine  uint32 = 17
	statePressed    uint32 = 20
	stateSelectable uint32 = 22
	stateSelected          = proto.StateSelected
	stateSensitive  uint32 = 24
	stateShowing    uint32 = 25
	stateSingleLine uint32 = 26
	stateVisible    uint32 = 30
)

// atspiRoleInfo is a role's AT-SPI enum value and D-Bus name
// (GetRoleName), the enum's lowercase spelling.
type atspiRoleInfo struct {
	id   uint32
	name string
}

// atspiRoles maps each semantic role to its AT-SPI role, so the enum
// value and the name never disagree; RoleNone's zero entry is FILLER.
var atspiRoles = [...]atspiRoleInfo{
	widget.RoleButton:        {rolePushButton, "push button"},
	widget.RoleLabel:         {roleLabel, "label"},
	widget.RoleEntry:         {roleEntry, "entry"},
	widget.RoleTextArea:      {roleTextArea, "text frame"},
	widget.RoleSlider:        {roleSlider, "slider"},
	widget.RoleSwitch:        {roleSwitch, "switch"},
	widget.RoleCheckBox:      {roleCheckBox, "check box"},
	widget.RoleProgressBar:   {roleProgressBar, "progress bar"},
	widget.RoleLevelBar:      {roleLevelBar, "level bar"},
	widget.RoleScrollArea:    {roleScrollPane, "scroll pane"},
	widget.RoleList:          {roleList, "list"},
	widget.RoleMenu:          {roleMenu, "menu"},
	widget.RoleTabList:       {rolePageTabList, "page tab list"},
	widget.RoleComboBox:      {roleComboBox, "combo box"},
	widget.RoleSplitter:      {roleSplitPane, "split pane"},
	widget.RoleCalendar:      {roleCalendar, "calendar"},
	widget.RoleColorChooser:  {roleColorChooser, "color chooser"},
	widget.RoleScrollBar:     {roleScrollBar, "scroll bar"},
	widget.RoleToggleButton:  {roleToggleButton, "toggle button"},
	widget.RoleAlert:         {roleNotification, "notification"},
	widget.RoleChart:         {roleChart, "chart"},
	widget.RoleRadio:         {roleRadioButton, "radio button"},
	widget.RoleImage:         {roleImage, "image"},
	widget.RoleDocument:      {roleDocumentText, "document text"},
	widget.RoleHeading:       {roleHeading, "heading"},
	widget.RoleParagraph:     {roleParagraph, "paragraph"},
	widget.RoleListItem:      {roleListItem, "list item"},
	widget.RoleOption:        {roleListItem, "list item"},
	widget.RoleMenuItem:      {roleMenuItem, "menu item"},
	widget.RoleCheckMenuItem: {roleCheckItem, "check menu item"},
	widget.RoleRadioMenuItem: {roleRadioItem, "radio menu item"},
	widget.RoleSeparator:     {roleSeparator, "separator"},
	widget.RolePasswordText:  {rolePasswordText, "password text"},
	widget.RoleTerminal:      {roleTerminal, "terminal"},
	widget.RoleFrame:         {roleFrame, "frame"},
}

// atspiRoleOf is r's AT-SPI role: its table entry, FILLER for RoleNone.
func atspiRoleOf(r widget.Role) atspiRoleInfo {
	if int(r) < len(atspiRoles) && atspiRoles[r].id != roleInvalid {
		return atspiRoles[r]
	}
	return atspiRoleInfo{roleFiller, "filler"}
}

// atspiRole maps a semantic role to its AT-SPI enum value.
func atspiRole(r widget.Role) uint32 { return atspiRoleOf(r).id }

// atspiRoleName is the role's D-Bus name (GetRoleName).
func atspiRoleName(r widget.Role) string { return atspiRoleOf(r).name }

// Root is the widget tree of one surface of a scene.
type Root struct {
	Widget widget.Widget
	// Parent is the root this one opened over: a popover's window, or
	// the popover it is nested in. Nil for a window, which the bridge's
	// synthetic application node parents. A root whose Parent is not
	// among the scene's is not served.
	Parent widget.Widget
	// Origin is where the surface sits in its window's coordinates.
	Origin widget.Point
}

// Scene is what the bridge serves: the accessible roots (one per window
// and open popover) and their focus, plus the loop bridge.
// app.Application implements it (app/atspi.go); AppendRoots, Focused and
// Active are only ever called inside Invoke — on the loop goroutine, where
// the widget tree and its routers are consistent.
type Scene interface {
	// AccessibleName is what the user calls the application, which tells it
	// from the others that run. Serve asks for it once, off the loop.
	AccessibleName() string
	// AppendRoots appends the roots to buf, windows in window order and
	// the popovers over a root oldest first.
	AppendRoots(buf []Root) []Root
	// Focused returns the widget the keyboard acts on, nil when nothing
	// holds focus.
	Focused() widget.Widget
	// Active is the root of the window that has the keyboard, itself or
	// through a popover over it, nil while none of the scene's has.
	Active() widget.Widget
	// Invoke runs fn on the application's loop goroutine, asynchronously.
	Invoke(fn func())
	// WatchA11y returns a channel that holds a value once anything the
	// scene serves may have changed since it was last received from,
	// until stop (widget.WatchA11y).
	WatchA11y() (changed <-chan struct{}, stop func())
	// SetFocus moves keyboard focus to w through its surface's router
	// (AT-driven focus), failing as widget.Router.SetFocus does; called
	// on the loop goroutine.
	SetFocus(w widget.Widget) error
}

// Options tune Serve. The zero value is the production default.
type Options struct {
	// Address is the accessibility bus address; empty discovers it
	// through org.a11y.Bus.GetAddress on the session bus (which
	// dbus-activates at-spi-bus-launcher on a real desktop).
	Address string
	// Name is the bus name to claim; empty picks
	// org.a11y.atspi.lysui.p<pid> (a bus element may not lead with a
	// digit).
	Name string
	// Interval is the least time between two sampling passes. Zero means
	// the default (100ms); negative means no pass but the first runs by
	// itself — the embedder drives Refresh.
	Interval time.Duration

	emit func(ev event) error
}

// DefaultInterval is the least time between two sampling passes, and so
// the longest a change waits for its own: a widget that changes every
// frame is announced ten times a second, with what it then reads.
const DefaultInterval = 100 * time.Millisecond

// settleTime is how long a change after a quiet interval waits for its
// pass: the frame it owes is laid out by then, so the change and the
// bounds it moves are one round of events.
const settleTime = 20 * time.Millisecond

const (
	busTimeout  = 5 * time.Second
	stopTimeout = 3 * time.Second
)

// Bridge is a served scene. Serve starts it; Stop tears it down.
// Every method is safe from any goroutine; snapshots are immutable and
// swapped under the bridge mutex.
type Bridge struct {
	conn     *dbus.Conn
	name     string
	scene    Scene
	interval time.Duration

	mu     sync.Mutex
	ids    map[widget.Widget]int32
	nextID int32
	cur    *tree

	// last is the tree the loop's last pass built, which the next pass
	// reuses every unchanged node of; roots are the scene's while a pass
	// walks them, kids and kidIDs its walk stacks. All four belong to the
	// loop.
	last   *tree
	roots  []Root
	kids   []widget.Widget
	kidIDs []int32

	// appID is the Id the registry set on the Application interface
	// (its Embed handshake); zero until then.
	appID int32
	// app is what the application root says of itself: its name.
	app widget.A11yState
	// desktop is the registry's desktop as its Embed answered, the parent
	// ATs walk up to from the application root.
	desktop objRef

	// changed is the scene's watch, which unwatch ends.
	changed <-chan struct{}
	unwatch func()

	stop   chan struct{}
	closed sync.Once
	emit   func(ev event) error

	// taken is the announcements a pass drained, reused across passes.
	taken []widget.Announcement

	// spare is a retired tree the next pass builds into. The bridge's
	// goroutine hands it to the loop with the pass and takes it back
	// with the pass's tree.
	spare *tree
	// sampled is when the last pass's tree was built, builds how many
	// were.
	sampled time.Time
	builds  atomic.Uint64

	// calls is work for the bridge's goroutine, between its passes.
	calls chan func()
	done  chan struct{}
}

// tree is one sampling pass: the synthetic application root, every
// snapshot keyed by its stable id, and the ids of the focused node and of
// the active window's (nowhere when none).
// Immutable once built, until it retires. A node the pass found
// unchanged is the previous tree's own, shared until a pass replaces
// it. fresh, changed and gone are the ids, ascending, whose nodes the
// pass added, replaced and dropped against the tree before it.
type tree struct {
	root  *anode
	nodes map[int32]*anode
	focus int32
	// active is the window with the keyboard.
	active int32
	free   []*anode

	fresh, changed, gone []int32
	// announce are the announcements this pass speaks, on the objects
	// they come from.
	announce []event
}

// spot is where a node sits: its parent's id (noParent for the
// application root) and its index there, and where its surface sits in
// the window's coordinates.
type spot struct {
	parent int32
	index  int
	origin widget.Point
	// heads marks the root of a surface, which may reach outside its
	// parent's bounds.
	heads bool
}

// anode is one accessible object: the stable id (its object path),
// where it sits, the snapshot it serves, the interfaces it carries, and
// its children's ids. Nodes refer to each other by id so that a tree
// can share every node a pass left unchanged.
type anode struct {
	spot
	id int32
	// st is the widget's own reading, its Bounds in its surface's
	// coordinates (extents has the window's).
	st widget.A11yState
	w  widget.Widget
	// ifaces are the AT-SPI subinterfaces the node serves beyond
	// Accessible (Component is always served — every arranged widget
	// has bounds).
	ifaces   ifaceSet
	children []int32
}

// extents is the node's rect in its window's coordinates.
func (n *anode) extents() render.Rect { return n.st.Bounds.Shifted(n.origin.X, n.origin.Y) }

// noParent is the application root's parent.
const noParent int32 = -1

// nowhere is the id of no node: a tree's focus and active window when it has
// none.
const nowhere int32 = -1

// rootSpot is where the application root sits.
var rootSpot = spot{parent: noParent, index: -1}

// Serve connects to the accessibility bus, exports the scene, embeds
// with the registry, and starts sampling. It waits on the bus, so call
// it off the loop goroutine. The returned error is fatal for the
// bridge; a registry without a Socket.Embed (older at-spi2 watches for
// new bus names instead) is not — it logs and idles.
func Serve(scene Scene, opts Options) (*Bridge, error) {
	ctx, cancel := context.WithTimeout(context.Background(), busTimeout)
	defer cancel()
	address := opts.Address
	if address == "" {
		discovered, err := discoverBus(ctx)
		if err != nil {
			return nil, err
		}
		address = discovered
	}
	conn, err := dbus.Connect(address)
	if err != nil {
		return nil, fmt.Errorf("atspi: connect: %w", err)
	}
	name := opts.Name
	if name == "" {
		// A bus name element may not start with a digit, so the pid is
		// prefixed; the registry tracks apps by unique name anyway.
		name = fmt.Sprintf("org.a11y.atspi.lysui.p%d", os.Getpid())
	}
	var reply uint32
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.RequestName", 0, name, uint32(dbus.NameFlagDoNotQueue)).Store(&reply); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("atspi: request name %s: %w", name, err)
	}
	b := newBridge(scene, opts)
	b.conn, b.name = conn, name
	if b.emit == nil {
		b.emit = func(ev event) error { return conn.Emit(ev.path, ev.name, ev.args...) }
	}
	// The application node serves its tables from the start; children
	// gain theirs as sampling first sees them.
	b.exportNode(0, ifApplication)
	b.exportCache()
	// Announcements are heard from now on; the toggle runs on the loop,
	// which owns the queue.
	scene.Invoke(func() { widget.SetAnnouncementsHeard(true) })
	// The first sample queues through Invoke — before Run it drains
	// once the loop starts, which is fine: the registry probes the
	// root asynchronously after the Embed below, and ATs enumerate
	// after that.
	go b.run()

	// Embed with the registry; an absent or older registry is not an
	// error (it watches for names and probes the root itself). The
	// socket lives at the desktop root path, where at-spi2-core's
	// registryd and GTK's bridge both speak it.
	registry := conn.Object(proto.RegistryName, proto.RootPath)
	var socket objRef
	if err := registry.CallWithContext(ctx, "org.a11y.atspi.Socket.Embed", 0,
		objRef{Name: name, Path: proto.RootPath}).Store(&socket); err != nil {
		debug.Log("a11y", "registry embed: %v (older registry probes roots itself)", err)
	} else {
		b.mu.Lock()
		b.desktop = socket
		b.mu.Unlock()
	}
	return b, nil
}

// newBridge is the bridge over scene before it has a bus, watching the
// scene already so that no change between a pass and the next is missed.
func newBridge(scene Scene, opts Options) *Bridge {
	app := widget.A11yState{Name: scene.AccessibleName()}
	b := &Bridge{
		scene:    scene,
		interval: opts.Interval,
		ids:      make(map[widget.Widget]int32),
		app:      app,
		cur:      &tree{root: &anode{spot: rootSpot, st: app}, nodes: map[int32]*anode{}, focus: nowhere, active: nowhere},
		desktop:  desktopRef,
		stop:     make(chan struct{}),
		calls:    make(chan func()),
		done:     make(chan struct{}),
		emit:     opts.emit,
	}
	if b.interval == 0 {
		b.interval = DefaultInterval
	}
	b.cur.nodes[0] = b.cur.root
	b.last = b.cur
	b.changed, b.unwatch = scene.WatchA11y()
	return b
}

// discoverBus asks the session bus for the accessibility bus address —
// org.a11y.Bus.GetAddress, which dbus-activates at-spi-bus-launcher on
// a real desktop.
func discoverBus(ctx context.Context) (string, error) {
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return "", fmt.Errorf("atspi: session bus: %w", err)
	}
	defer func() { _ = bus.Close() }()
	obj := bus.Object(proto.BusName, proto.BusPath)
	var address string
	if err := obj.CallWithContext(ctx, proto.BusName+".GetAddress", 0).Store(&address); err != nil {
		return "", fmt.Errorf("atspi: org.a11y.Bus.GetAddress: %w", err)
	}
	return address, nil
}

// run is the bridge's goroutine: a pass at once, then one for every
// change the scene marks until Stop, blocked while there is none.
func (b *Bridge) run() {
	defer close(b.done)
	b.pass()
	changed := b.changed
	if b.interval < 0 {
		changed = nil
	}
	for {
		select {
		case <-b.stop:
			return
		case call := <-b.calls:
			call()
		case <-changed:
			if b.rest(max(settleTime, time.Until(b.sampled.Add(b.interval)))) {
				b.pass()
			}
		}
	}
}

// rest waits d, and reports false when the bridge stopped meanwhile.
func (b *Bridge) rest(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-b.stop:
		return false
	}
}

// pass has the loop sample the scene, then publishes the tree and sends
// its events. The next pass waits for this one's events to be taken, so
// a stuck bus or a stalled loop holds up the bridge's goroutine alone.
func (b *Bridge) pass() {
	sampled := make(chan *tree, 1)
	b.scene.Invoke(func() {
		if !b.stopped() {
			sampled <- b.sample()
		}
	})
	select {
	case nt := <-sampled:
		b.sampled = time.Now()
		b.apply(nt)
	case <-b.stop:
	}
}

func (b *Bridge) stopped() bool {
	select {
	case <-b.stop:
		return true
	default:
		return false
	}
}

// Stop tears the bridge down: its goroutine stops, and the bus
// connection closes. A goroutine stuck in a write to a bus that stopped
// reading stays until the write fails. Safe to call twice; Serve's error
// path never returns a bridge.
func (b *Bridge) Stop() {
	b.closed.Do(func() {
		b.unwatch()
		b.scene.Invoke(func() { widget.SetAnnouncementsHeard(false) })
		close(b.stop)
		t := time.NewTimer(stopTimeout)
		defer t.Stop()
		select {
		case <-b.done:
			_ = b.conn.Close()
		case <-t.C:
			debug.Log("a11y", "the bridge is stuck on the bus; closing without it")
			go func() { _ = b.conn.Close() }()
		}
	})
}

// Refresh runs one sampling pass whatever changed and returns once its
// tree is published and its events sent: for embedders that drive
// sampling themselves (Options.Interval < 0) and for tests. The pass
// queues through the scene's Invoke, so Refresh must not run on the loop
// goroutine.
func (b *Bridge) Refresh() { b.call(b.pass) }

// call runs fn on the bridge's goroutine between two passes and waits
// for it, or for Stop.
func (b *Bridge) call(fn func()) {
	ran := make(chan struct{})
	select {
	case b.calls <- func() { fn(); close(ran) }:
	case <-b.stop:
		return
	}
	select {
	case <-ran:
	case <-b.stop:
	}
}

// sample rebuilds the snapshot tree. Runs inside scene.Invoke — the loop
// goroutine — where reads of the widget tree are consistent. A change
// marked before it is in the tree, so it takes the mark first: one
// marked from here on is the next pass's.
func (b *Bridge) sample() *tree {
	select {
	case <-b.changed:
	default:
	}
	nt := b.build()
	b.announcements(nt)
	b.builds.Add(1)
	return nt
}

func (b *Bridge) apply(nt *tree) {
	b.mu.Lock()
	old := b.cur
	b.cur = nt
	export := exportJobs(nt)
	cache := b.cacheEvents(nt)
	b.mu.Unlock()
	for _, ex := range export {
		b.exportNode(ex.id, ex.ifaces)
	}
	for _, ev := range cache {
		b.send(ev)
	}
	for _, ev := range diff(old, nt, b.name) {
		b.send(ev)
	}
	for _, ev := range nt.announce {
		b.send(ev)
	}
	for _, id := range nt.gone {
		b.unexportNode(id)
	}
	b.retire(old, nt)
}

// retire recycles the nodes of old that its successor nt does not
// share, and keeps old as the spare a later pass builds into.
func (b *Bridge) retire(old, nt *tree) {
	clear(old.announce)
	old.announce = old.announce[:0]
	old.fresh, old.changed, old.gone = old.fresh[:0], old.changed[:0], old.gone[:0]
	for id, n := range old.nodes {
		if nt.nodes[id] == n {
			continue
		}
		kids := n.children
		clear(kids)
		*n = anode{children: kids[:0]}
		old.free = append(old.free, n)
	}
	clear(old.nodes)
	old.root = nil
	b.spare = old
}

func (tr *tree) newNode() *anode {
	last := len(tr.free) - 1
	if last < 0 {
		return new(anode)
	}
	n := tr.free[last]
	tr.free[last] = nil
	tr.free = tr.free[:last]
	return n
}

// exportJob describes a node the pass saw for the first time.
type exportJob struct {
	id     int32
	ifaces ifaceSet
}

// build snapshots the scene into a tree against the last pass's,
// assigning stable ids to first-seen widgets. Every widget is described
// again, since its snapshot reads more than its own state (its
// ancestors' sensitivity, its label's text, bounds a scroll moved
// without touching it), but a node whose snapshot, place and children
// all stand as they were is the last tree's own.
func (b *Bridge) build() *tree {
	tr := b.spare
	b.spare = nil
	if tr == nil {
		tr = &tree{nodes: map[int32]*anode{}}
	}
	mark := len(b.kidIDs)
	b.roots = b.scene.AppendRoots(b.roots)
	b.buildOver(nil, spot{}, tr)
	clear(b.roots)
	b.roots = b.roots[:0]
	tr.root = b.place(tr, nil, 0, rootSpot, b.app, mark)
	tr.focus, tr.active = b.idOf(b.scene.Focused()), b.idOf(b.scene.Active())
	if len(b.last.nodes)+len(tr.fresh) != len(tr.nodes) {
		for id, n := range b.last.nodes {
			if _, live := tr.nodes[id]; !live {
				tr.gone = append(tr.gone, id)
				delete(b.ids, n.w)
			}
		}
	}
	slices.Sort(tr.fresh)
	slices.Sort(tr.changed)
	slices.Sort(tr.gone)
	b.last = tr
	return tr
}

// idOf is the node of w, nowhere for one the pass did not see.
func (b *Bridge) idOf(w widget.Widget) int32 {
	if id, ok := b.ids[w]; ok {
		return id
	}
	return nowhere
}

// buildOver snapshots the roots opened over over, the windows' for nil,
// from the spot next on, stacking their ids.
func (b *Bridge) buildOver(over widget.Widget, next spot, tr *tree) {
	next.heads = true
	for _, r := range b.roots {
		if r.Parent != over {
			continue
		}
		next.origin = r.Origin
		b.kidIDs = append(b.kidIDs, b.buildFrom(r.Widget, next, tr))
		next.index++
	}
}

// buildFrom snapshots one widget at its spot, its descendants in paint
// order and, for a surface's root, the popovers over it, and returns its
// id.
func (b *Bridge) buildFrom(w widget.Widget, at spot, tr *tree) int32 {
	id, seen := b.ids[w]
	if !seen {
		b.nextID++
		id = b.nextID
		b.ids[w] = id
	}
	st := widget.Describe(w)
	mark, start := len(b.kidIDs), len(b.kids)
	b.kids = widget.AppendAccessibleChildren(w, b.kids)
	end := len(b.kids)
	for i := start; i < end; i++ {
		b.kidIDs = append(b.kidIDs, b.buildFrom(b.kids[i], spot{parent: id, index: i - start, origin: at.origin}, tr))
	}
	clear(b.kids[start:end])
	b.kids = b.kids[:start]
	if at.heads {
		b.buildOver(w, spot{parent: id, index: end - start}, tr)
	}
	b.place(tr, w, id, at, st, mark)
	return id
}

// place puts the node id into tr with the children whose ids the walk
// stacked from mark on, popping them: the last tree's node when nothing
// of it changed, else a node built anew and listed as fresh or changed.
func (b *Bridge) place(tr *tree, w widget.Widget, id int32, at spot, st widget.A11yState, mark int) *anode {
	kids := b.kidIDs[mark:]
	defer func() { b.kidIDs = b.kidIDs[:mark] }()
	old := b.last.nodes[id]
	if old != nil && old.spot == at && old.st == st && slices.Equal(old.children, kids) {
		tr.nodes[id] = old
		return old
	}
	if old == nil {
		tr.fresh = append(tr.fresh, id)
	} else {
		tr.changed = append(tr.changed, id)
	}
	n := tr.newNode()
	n.id, n.spot, n.st, n.w = id, at, st, w
	n.ifaces = ifacesForRole(st.Role)
	if _, acts := w.(widget.AccessibleActivator); acts {
		n.ifaces |= ifAction
	}
	n.children = append(n.children, kids...)
	tr.nodes[id] = n
	return n
}

// ifacesForRole is the subinterfaces a widget of role serves.
func ifacesForRole(role widget.Role) ifaceSet {
	switch role {
	case widget.RoleLabel, widget.RoleEntry, widget.RolePasswordText, widget.RoleTextArea, widget.RoleHeading, widget.RoleParagraph:
		return ifText
	case widget.RoleButton, widget.RoleToggleButton, widget.RoleSwitch, widget.RoleCheckBox, widget.RoleRadio,
		widget.RoleMenuItem, widget.RoleCheckMenuItem, widget.RoleRadioMenuItem, widget.RoleOption, widget.RoleComboBox:
		return ifAction
	case widget.RoleSlider, widget.RoleProgressBar:
		return ifValue
	}
	return 0
}

// exportJobs lists the nodes of nt that have no tables yet: the
// widgets its pass saw first.
func exportJobs(nt *tree) []exportJob {
	var out []exportJob
	for _, id := range nt.fresh {
		if id == 0 {
			continue
		}
		n := nt.nodes[id]
		out = append(out, exportJob{id: id, ifaces: n.ifaces})
	}
	return out
}

// widgetPath is a widget node's object path: the root plus its stable
// id.
func widgetPath(id int32) dbus.ObjectPath {
	return dbus.ObjectPath(string(proto.RootPath) + "/" + strconv.FormatInt(int64(id), 10))
}

// pathOf returns n's object path.
func pathOf(n *anode) dbus.ObjectPath { return pathOfID(n.id) }

// pathOfID returns the object path of the node id (the application
// node's is proto.RootPath).
func pathOfID(id int32) dbus.ObjectPath {
	if id == 0 {
		return proto.RootPath
	}
	return widgetPath(id)
}

// event is one queued AT-SPI signal: the emitting object's path, the
// full signal name (interface + member), and the argument tuple —
// always (string, int32, int32, variant, dict), the historical AT-SPI
// event shape. The minimal set lives in Event.Object, but for what happens
// to a window, in Event.Window, and Focus,
// which the spec keeps in its own Event.Focus interface (deprecated
// in favor of StateChanged focused, still emitted for older
// listeners).
type event struct {
	path dbus.ObjectPath
	name string // full signal name: interface + "." + member
	args []any
}

// diff derives the events between two passes, keyed by the stable ids,
// from the nodes cur replaced. Order: the active window first, as what a
// reader takes the focus to be in, then the focus, then per-node state
// (stable ascending id), then tree changes — a deterministic sequence tests can pin. busName is
// the bridge's own name, carried in child references.
func diff(old, cur *tree, busName string) []event {
	if old == cur {
		return nil
	}
	var out []event

	if old.active != cur.active {
		if n, ok := old.nodes[old.active]; ok {
			out = append(out, windowEvent(n, "Deactivate"), stateEvent(n, "active", false))
		}
		if n, ok := cur.nodes[cur.active]; ok {
			out = append(out, windowEvent(n, "Activate"), stateEvent(n, "active", true))
		}
	}

	// Focus: the previous holder loses it, the new one gains it, and
	// the deprecated Focus event rides along for older listeners.
	if old.focus != cur.focus {
		if on, ok := old.nodes[old.focus]; ok {
			out = append(out, stateEvent(on, "focused", false))
		}
		if on, ok := cur.nodes[cur.focus]; ok {
			out = append(out, stateEvent(on, "focused", true),
				event{path: pathOf(on), name: "org.a11y.atspi.Event.Focus.Focus", args: plainArgs()})
		}
	}

	for _, id := range cur.changed {
		now, before := cur.nodes[id], old.nodes[id]
		if now.st.Checked != before.st.Checked {
			out = append(out, stateEvent(now, "checked", now.st.Checked))
		}
		if now.st.Pressed != before.st.Pressed {
			out = append(out, stateEvent(now, "pressed", now.st.Pressed))
		}
		if now.st.Selected != before.st.Selected {
			out = append(out, stateEvent(now, "selected", now.st.Selected))
		}
		if expandable(now.st) != expandable(before.st) {
			out = append(out, stateEvent(now, "expandable", expandable(now.st)))
		}
		if expanded(now.st) != expanded(before.st) {
			out = append(out, stateEvent(now, "expanded", expanded(now.st)))
		}
		if now.st.Enabled != before.st.Enabled {
			// AT-SPI carries both: enabled is the application state,
			// sensitive the interacts-with-input reading. They move
			// together in lys-ui (IsEnabled is the effective state).
			out = append(out, stateEvent(now, "enabled", now.st.Enabled),
				stateEvent(now, "sensitive", now.st.Enabled))
		}
		if now.st.Editable != before.st.Editable {
			out = append(out, stateEvent(now, "editable", now.st.Editable))
		}
		if now.st.Name != before.st.Name {
			out = append(out, propertyEvent(now, "accessible-name", dbus.MakeVariant(now.st.Name)))
		}
		if now.st.Description != before.st.Description {
			out = append(out, propertyEvent(now, "accessible-description", dbus.MakeVariant(now.st.Description)))
		}
		if now.ifaces.has(ifValue) && now.st.Value != before.st.Value {
			out = append(out, propertyEvent(now, "accessible-value", dbus.MakeVariant(now.st.Value)))
		}
		if now.ifaces.has(ifText) && now.st.Text != before.st.Text {
			out = append(out, textChangedEvents(now, before.st.Text, now.st.Text)...)
		}
		if now.ifaces.has(ifText) && selectionOf(now.st) != selectionOf(before.st) {
			out = append(out, event{path: pathOf(now), name: eventObject("TextSelectionChanged"), args: plainArgs()})
		}
		if now.ifaces.has(ifText) && now.st.Caret != before.st.Caret {
			out = append(out, event{
				path: pathOf(now), name: eventObject("TextCaretMoved"),
				args: []any{"", intconv.Clamp[int32](now.st.Caret), int32(0), dbus.MakeVariant(int32(0)), map[string]dbus.Variant{}},
			})
		}
		if r := now.extents(); r != before.extents() {
			out = append(out, event{
				path: pathOf(now), name: eventObject("BoundsChanged"),
				args: []any{
					"", int32(0), int32(0),
					dbus.MakeVariant(rectOf(r)),
					map[string]dbus.Variant{},
				},
			})
		}
		// Tree updates: children added or removed under this node.
		for i, c := range now.children {
			if i < len(before.children) && before.children[i] == c {
				continue
			}
			out = append(out, childrenEvent(busName, now, "add", i, c))
		}
		if len(before.children) > len(now.children) {
			for i := len(now.children); i < len(before.children); i++ {
				out = append(out, childrenEvent(busName, now, "remove", i, before.children[i]))
			}
		}
	}
	return out
}

// plainArgs is the empty detail tuple (unused string/ints/variant).
func plainArgs() []any {
	return []any{"", int32(0), int32(0), dbus.MakeVariant(int32(0)), map[string]dbus.Variant{}}
}

// eventObject builds an Event.Object signal name.
func eventObject(member string) string {
	return "org.a11y.atspi.Event.Object." + member
}

// windowEvent is one signal of Event.Window, which carries the window's name.
func windowEvent(n *anode, member string) event {
	return event{
		path: pathOf(n), name: "org.a11y.atspi.Event.Window." + member,
		args: []any{"", int32(0), int32(0), dbus.MakeVariant(n.st.Name), map[string]dbus.Variant{}},
	}
}

// propertyEvent is one PropertyChange: the property's name and its new
// value.
func propertyEvent(n *anode, prop string, value dbus.Variant) event {
	return event{
		path: pathOf(n), name: eventObject("PropertyChange"),
		args: []any{prop, int32(0), int32(0), value, map[string]dbus.Variant{}},
	}
}

// textChangedEvents describes an edit as TextChanged events: the
// differing middle between the common prefix and suffix, deleted then
// inserted, at rune offsets.
func textChangedEvents(n *anode, before, after string) []event {
	b, a := []rune(before), []rune(after)
	pre := 0
	for pre < len(b) && pre < len(a) && b[pre] == a[pre] {
		pre++
	}
	suf := 0
	for suf < len(b)-pre && suf < len(a)-pre && b[len(b)-1-suf] == a[len(a)-1-suf] {
		suf++
	}
	var out []event
	change := func(op string, rs []rune) {
		if len(rs) > 0 {
			out = append(out, event{
				path: pathOf(n), name: eventObject("TextChanged"),
				args: []any{op, intconv.Clamp[int32](pre), intconv.Clamp[int32](len(rs)), dbus.MakeVariant(string(rs)), map[string]dbus.Variant{}},
			})
		}
	}
	change("delete", b[pre:len(b)-suf])
	change("insert", a[pre:len(a)-suf])
	return out
}

// selection is the part of a snapshot TextSelectionChanged watches.
type selection struct {
	start, end int
	on         bool
}

func selectionOf(st widget.A11yState) selection {
	return selection{st.SelStart, st.SelEnd, st.HasSelection}
}

// stateEvent is one StateChanged: the state's name, gained or lost.
func stateEvent(n *anode, state string, on bool) event {
	v := int32(0)
	if on {
		v = 1
	}
	return event{
		path: pathOf(n), name: eventObject("StateChanged"),
		args: []any{state, v, int32(0), dbus.MakeVariant(int32(0)), map[string]dbus.Variant{}},
	}
}

// childrenEvent is one ChildrenChanged: add or remove at an index,
// carrying the child's reference in the variant.
func childrenEvent(busName string, parent *anode, op string, index int, child int32) event {
	return event{
		path: pathOf(parent), name: eventObject("ChildrenChanged"),
		args: []any{
			op, intconv.Clamp[int32](index), int32(0),
			dbus.MakeVariant(objRef{Name: busName, Path: pathOfID(child)}),
			map[string]dbus.Variant{},
		},
	}
}

// send emits one event signal on the bus.
func (b *Bridge) send(ev event) {
	if err := b.emit(ev); err != nil {
		debug.Log("a11y", "emit %s: %v", ev.name, err)
	}
}

// announcements turns what the widgets announced since the last pass
// into Announcement events on their objects (at-spi2-core 2.46's
// object:announcement, the politeness as detail1, the text as any_data):
// one each, after the pass's state changes. An announcement from a
// widget no window shows is not spoken.
func (b *Bridge) announcements(nt *tree) {
	b.taken = widget.TakeAnnouncements(b.taken[:0])
	for _, a := range b.taken {
		id, ok := b.ids[a.Widget]
		if !ok {
			continue
		}
		n, ok := nt.nodes[id]
		if !ok {
			continue
		}
		nt.announce = append(nt.announce, event{
			path: pathOf(n), name: eventObject("Announcement"),
			args: []any{"", int32(a.Politeness), int32(0), dbus.MakeVariant(a.Text), map[string]dbus.Variant{}},
		})
	}
	clear(b.taken)
}
