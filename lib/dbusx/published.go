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

// PublishedProperty is a Published of any type, as the interface that
// serves it lists it.
type PublishedProperty interface {
	// Name is the property's name.
	Name() string
	// Wire is the value it has now, as it crosses the bus.
	Wire() any
	announceFrom(at *announcer) error
	silence()
}

// Published is a property with its current value. While it is exported
// (Interface.Published) a change of its value is announced, once and
// after the reply to every read of the older one; a value it already has
// is not. Interface.Pace joins the announcements of changes that follow
// each other closely; a read always gets the newest value.
type Published[T, W any] struct {
	property Declaration[T, W]
	equal    func(a, b W) bool

	mu    sync.Mutex
	value W
	at    *announcer
}

// NewPublished is p with the value it starts out with.
func NewPublished[T, W any](p Declaration[T, W], initial T) *Published[T, W] {
	return &Published[T, W]{property: p, equal: equality[W](), value: p.encode(initial)}
}

// Set replaces the value and announces it when it changed. It returns
// without waiting on the bus.
func (p *Published[T, W]) Set(v T) {
	wire := p.property.encode(v)
	at := p.unannounced(wire)
	if at == nil {
		return
	}
	at.changes.Announce(at.path, at.iface, func() map[string]any {
		if !p.replace(wire) {
			return nil
		}
		return at.paced(map[string]any{p.property.name(): wire})
	})
}

// Announce announces the value it has, to those who found none before it
// was exported.
func (p *Published[T, W]) Announce() {
	p.mu.Lock()
	at := p.at
	p.mu.Unlock()
	if at == nil {
		return
	}
	at.changes.Announce(at.path, at.iface, func() map[string]any {
		return at.paced(map[string]any{p.property.name(): p.Wire()})
	})
}

// unannounced replaces the value of a property that is not exported, and
// gives what announces the change of one that is.
func (p *Published[T, W]) unannounced(wire W) *announcer {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.at == nil {
		p.value = wire
	}
	return p.at
}

// Assignment is a new value for a Published.
type Assignment interface {
	unannounced() *announcer
	assign(changed map[string]any)
}

type assignment[T, W any] struct {
	to   *Published[T, W]
	wire W
}

func (a assignment[T, W]) unannounced() *announcer { return a.to.unannounced(a.wire) }

func (a assignment[T, W]) assign(changed map[string]any) {
	if a.to.replace(a.wire) {
		changed[a.to.Name()] = a.wire
	}
}

// To is the value v for p, which Publish sets.
func (p *Published[T, W]) To(v T) Assignment {
	return assignment[T, W]{to: p, wire: p.property.encode(v)}
}

// Publish sets several properties of one interface as a single change:
// those that changed are announced together.
func Publish(values ...Assignment) {
	var at *announcer
	for _, v := range values {
		at = v.unannounced()
	}
	if at == nil {
		return
	}
	at.changes.Announce(at.path, at.iface, func() map[string]any {
		changed := map[string]any{}
		for _, v := range values {
			v.assign(changed)
		}
		return at.paced(changed)
	})
}

func (p *Published[T, W]) replace(wire W) (changed bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.equal(p.value, wire) {
		return false
	}
	p.value = wire
	return true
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

// Wire is the value it has now, as it crosses the bus.
func (p *Published[T, W]) Wire() any {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.value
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
	p.at = nil
	p.mu.Unlock()
	if at != nil {
		at.stop()
	}
}

// announcer is the exported interface a Published is announced from.
type announcer struct {
	changes *PropertyChanges
	path    dbus.ObjectPath
	iface   string
	pace    time.Duration

	// rest runs for pace after an announcement, and held is what changed
	// meanwhile. Both are used only within Announce, which runs one change
	// at a time.
	rest *time.Timer
	held map[string]any
}

// paced is what of changed to announce now; the rest is held until the
// pause after the last announcement is over.
func (a *announcer) paced(changed map[string]any) map[string]any {
	switch {
	case len(changed) == 0 || a.pace == 0:
		return changed
	case a.rest == nil:
		a.startRest()
		return changed
	case a.held == nil:
		a.held = changed
	default:
		maps.Copy(a.held, changed)
	}
	return nil
}

func (a *announcer) startRest() {
	a.rest = time.AfterFunc(a.pace, func() { a.changes.Announce(a.path, a.iface, a.rested) })
}

func (a *announcer) rested() map[string]any {
	held := a.held
	a.rest, a.held = nil, nil
	if held != nil {
		a.startRest()
	}
	return held
}

func (a *announcer) stop() {
	a.changes.Announce(a.path, a.iface, func() map[string]any {
		if a.rest != nil {
			a.rest.Stop()
		}
		a.rest, a.held = nil, nil
		return nil
	})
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
			getters[p.Name()] = p.Wire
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
		at := &announcer{changes: OrderPropertyChanges(conn, logutil.Logged(iface.Name)), path: path, iface: iface.Name, pace: iface.Pace}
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
