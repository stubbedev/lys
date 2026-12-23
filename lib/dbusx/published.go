package dbusx

import (
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// PropertyReads is the lane on which conn answers property reads (Get,
// GetAll), one at a time in arrival order. What is run on it is ordered
// against them: a read is answered with either all of what a task changed,
// after every signal the task sent, or none of it, before them. Replies and
// signals leave a connection in the order they are sent, and the bus
// delivers them in that order. Call it before exporting the properties; a
// getter must not wait on another read of conn.
func PropertyReads(conn *dbus.Conn) *dbus.Lane {
	return conn.DispatchInOrder(PropertiesInterface, "Get", "GetAll")
}

// PublishedProperty is a Published of any type, as the interface that
// serves it lists it.
type PublishedProperty interface {
	// Name is the property's name.
	Name() string
	// Shown is the value a read over the bus gets, as it crosses it.
	Shown() any
	announceFrom(at *announcer) error
	silence()
	// show shows the newest value, and reports whether at owes the bus an
	// announcement of the one shown.
	show(at *announcer) (owed bool)
	// pay adds the value shown to changed when it is owed.
	pay(at *announcer, changed map[string]dbus.Variant)
}

// Published is a property with its current value. While it is exported
// (Interface.Published) a change of its value is announced; a value it
// already has is not. Peers see one order of values, whether they read them
// or are told: the lane that answers the reads shows a new value and
// announces it in one step, so no reply carries an older value than an
// announcement before it, and no announcement an older one than a reply
// before it. A read that arrives after a Set gets that value or a newer
// one. Changes that follow each other before the lane gets to them are
// announced as one, and so are, with Interface.Pace, those that follow
// each other closely.
type Published[T, W any] struct {
	property Declaration[T, W]
	equal    func(a, b W) bool

	mu            sync.Mutex
	newest, shown W
	unshown, owed bool
	at            *announcer
}

// NewPublished is p with the value it starts out with.
func NewPublished[T, W any](p Declaration[T, W], initial T) *Published[T, W] {
	wire := p.encode(initial)
	return &Published[T, W]{property: p, equal: equality[W](), newest: wire, shown: wire}
}

// Set replaces the value and announces it when it changed. It returns
// without waiting on the bus.
func (p *Published[T, W]) Set(v T) {
	if at := p.replace(p.property.encode(v)); at != nil {
		at.schedule()
	}
}

// Announce announces the value it has, to those who found none before it
// was exported.
func (p *Published[T, W]) Announce() {
	p.mu.Lock()
	at := p.at
	p.owed = at != nil
	p.mu.Unlock()
	if at != nil {
		at.schedule()
	}
}

// replace takes wire as the newest value and gives what is to announce it:
// nil when it is the one before, or the property is not exported.
func (p *Published[T, W]) replace(wire W) *announcer {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.equal(p.newest, wire) {
		return nil
	}
	p.newest = wire
	if p.at == nil {
		p.shown = wire
		return nil
	}
	p.unshown = true
	return p.at
}

func (p *Published[T, W]) announcer() *announcer {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.at
}

// Assignment is a new value for a Published.
type Assignment interface {
	announcer() *announcer
	assign() *announcer
}

type assignment[T, W any] struct {
	to   *Published[T, W]
	wire W
}

func (a assignment[T, W]) announcer() *announcer { return a.to.announcer() }

func (a assignment[T, W]) assign() *announcer { return a.to.replace(a.wire) }

// To is the value v for p, which Publish sets.
func (p *Published[T, W]) To(v T) Assignment {
	return assignment[T, W]{to: p, wire: p.property.encode(v)}
}

// Publish sets several properties of one interface as a single change:
// those that changed are announced together, and one GetAll gets all of
// them or none.
func Publish(values ...Assignment) {
	var at *announcer
	if len(values) > 0 {
		at = values[0].announcer()
	}
	if at != nil {
		at.showing.Lock()
	}
	var changed *announcer
	for _, v := range values {
		if by := v.assign(); by != nil {
			changed = by
		}
	}
	if at != nil {
		at.showing.Unlock()
	}
	if changed != nil {
		changed.schedule()
	}
}

// Track sets the value to what current returns, now and after every tick,
// until ticks closes; wait returns once it no longer does.
func (p *Published[T, W]) Track(ticks <-chan struct{}, current func() T) (wait func()) {
	p.Set(current())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range ticks {
			p.Set(current())
		}
	}()
	return func() { <-done }
}

// Tracked is a property and the state it is kept at.
type Tracked[T, W any] struct {
	Property Declaration[T, W]
	// Current is the state.
	Current func() T
	// Changes ticks after every change of the state; stop ends the feed.
	Changes func() (ticks <-chan struct{}, stop func())
}

// ExportTracking serves methods and one property at address on conn, the
// property at its current state, until the returned func runs.
func ExportTracking[T, W any](conn *dbus.Conn, address Address, methods any, tracked Tracked[T, W]) (unexport func(), err error) {
	var zero T
	published := NewPublished(tracked.Property, zero)
	ticks, stop := tracked.Changes()
	wait := published.Track(ticks, tracked.Current)
	release, err := Export(conn, address.Path, Interface{Name: address.Interface, Methods: methods, Published: []PublishedProperty{published}})
	if err != nil {
		stop()
		wait()
		return nil, err
	}
	return func() {
		stop()
		wait()
		release()
	}, nil
}

// Name is the property's name.
func (p *Published[T, W]) Name() string { return p.property.name() }

// Wire is the newest value, as it crosses the bus.
func (p *Published[T, W]) Wire() W {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.newest
}

// Shown is the value a read over the bus gets, as it crosses it.
func (p *Published[T, W]) Shown() any {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.shown
}

func (p *Published[T, W]) announceFrom(at *announcer) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.at != nil {
		return fmt.Errorf("export %s.%s at %s: it is already exported as %s at %s", at.iface, p.property.name(), at.path, p.at.iface, p.at.path)
	}
	p.at = at
	return nil
}

func (p *Published[T, W]) silence() {
	p.mu.Lock()
	at := p.at
	p.at, p.shown, p.unshown, p.owed = nil, p.newest, false, false
	p.mu.Unlock()
	if at != nil {
		at.stopResting()
	}
}

func (p *Published[T, W]) show(at *announcer) (owed bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.at != at {
		return false
	}
	if p.unshown {
		p.unshown = false
		if !p.equal(p.shown, p.newest) {
			p.shown, p.owed = p.newest, true
		}
	}
	return p.owed
}

func (p *Published[T, W]) pay(at *announcer, changed map[string]dbus.Variant) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.at == at && p.owed {
		p.owed = false
		changed[p.property.name()] = dbus.MakeVariant(p.shown)
	}
}

// announcer is the exported interface a Published is announced from.
type announcer struct {
	conn       *dbus.Conn
	reads      *dbus.Lane
	path       dbus.ObjectPath
	iface      string
	pace       time.Duration
	properties []PublishedProperty
	failed     func(error)
	// announceNow is announce, made a func once instead of with each
	// change.
	announceNow func()

	// showing keeps the values Publish sets as one from being shown apart.
	showing sync.Mutex

	mu        sync.Mutex
	scheduled bool
	// rest runs for pace after an announcement; what is shown meanwhile is
	// owed until it is over.
	rest *time.Timer
}

func newAnnouncer(conn *dbus.Conn, path dbus.ObjectPath, iface Interface) *announcer {
	a := &announcer{conn: conn, reads: PropertyReads(conn), path: path, iface: iface.Name, pace: iface.Pace, properties: iface.Published, failed: logutil.Logged(iface.Name)}
	a.announceNow = a.announce
	return a
}

// schedule has the lane of reads show and announce what changed.
func (a *announcer) schedule() {
	a.mu.Lock()
	due := !a.scheduled
	a.scheduled = true
	a.mu.Unlock()
	if !due {
		return
	}
	if err := a.reads.Run(a.announceNow); err != nil {
		a.failed(fmt.Errorf("announce a change at %s: %w", a.path, err))
	}
}

// announce runs on the lane of reads.
func (a *announcer) announce() {
	a.mu.Lock()
	a.scheduled = false
	resting := a.rest != nil
	a.mu.Unlock()
	if !a.show() || resting {
		return
	}
	changed := make(map[string]dbus.Variant, len(a.properties))
	for _, p := range a.properties {
		p.pay(a, changed)
	}
	if len(changed) == 0 {
		return
	}
	if a.pace > 0 {
		a.mu.Lock()
		a.rest = time.AfterFunc(a.pace, a.rested)
		a.mu.Unlock()
	}
	if err := PropertiesChanged.signal.Emit(a.conn, a.path, ChangedProperties{Interface: a.iface, Changed: changed, Invalidated: []string{}}); err != nil {
		a.failed(fmt.Errorf("announce %v at %s: %w", slices.Sorted(maps.Keys(changed)), a.path, err))
	}
}

func (a *announcer) show() (owed bool) {
	a.showing.Lock()
	defer a.showing.Unlock()
	for _, p := range a.properties {
		if p.show(a) {
			owed = true
		}
	}
	return owed
}

func (a *announcer) rested() {
	a.mu.Lock()
	a.rest = nil
	a.mu.Unlock()
	a.schedule()
}

func (a *announcer) stopResting() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.rest != nil {
		a.rest.Stop()
	}
}

func publishes(iface Interface) bool { return len(iface.Published) > 0 }

// withPublished is ifaces with the published properties of each among
// its getters.
func withPublished(path dbus.ObjectPath, ifaces []Interface) ([]Interface, error) {
	if !slices.ContainsFunc(ifaces, publishes) {
		return ifaces, nil
	}
	served := slices.Clone(ifaces)
	for i, iface := range served {
		getters := make(Getters, len(iface.Properties)+len(iface.Published))
		maps.Copy(getters, iface.Properties)
		for _, p := range iface.Published {
			if _, dup := getters[p.Name()]; dup {
				return nil, fmt.Errorf("export %s at %s: the property %s is given twice", iface.Name, path, p.Name())
			}
			getters[p.Name()] = p.Shown
		}
		served[i].Properties = getters
	}
	return served, nil
}

// announceFrom has the published properties of ifaces announced from
// path on conn, all or none of them.
func announceFrom(conn *dbus.Conn, path dbus.ObjectPath, ifaces []Interface) error {
	for i, iface := range ifaces {
		if !publishes(iface) {
			continue
		}
		at := newAnnouncer(conn, path, iface)
		for j, p := range iface.Published {
			if err := p.announceFrom(at); err != nil {
				silence(append(slices.Clone(ifaces[:i]), Interface{Published: iface.Published[:j]}))
				return err
			}
		}
	}
	return nil
}

func silence(ifaces []Interface) {
	for _, iface := range ifaces {
		for _, p := range iface.Published {
			p.silence()
		}
	}
}
