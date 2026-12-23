package dbusx

import (
	"fmt"
	"maps"
	"slices"
	"sync"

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
// is not.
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
	p.mu.Lock()
	at := p.at
	if at == nil {
		p.value = wire
	}
	p.mu.Unlock()
	if at == nil {
		return
	}
	at.changes.Announce(at.path, at.iface, func() map[string]any {
		if !p.replace(wire) {
			return nil
		}
		return map[string]any{p.property.name(): wire}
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
	defer p.mu.Unlock()
	p.at = nil
}

// announcer is the exported interface a Published is announced from.
type announcer struct {
	changes *PropertyChanges
	path    dbus.ObjectPath
	iface   string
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
		at := &announcer{changes: OrderPropertyChanges(conn, logutil.Logged(iface.Name)), path: path, iface: iface.Name}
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
