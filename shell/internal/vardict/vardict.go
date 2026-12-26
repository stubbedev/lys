// Package vardict reads the a{sv} another process sent: the options of a
// portal request, a notification's hints, a tray item's properties. An
// entry of the wrong type is reported and read as absent, so a mistake of
// the peer's costs that entry and not the rest.
package vardict

import (
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Dict is an a{sv} as it came, for one goroutine to read.
type Dict struct {
	entries map[string]dbus.Variant
	report  func(error)
	// reported are the keys report heard of: once each, however often
	// they are read.
	reported map[string]struct{}
}

// New is entries, whose mistyped ones report hears of as they are read.
func New(entries map[string]dbus.Variant, report func(error)) *Dict {
	return &Dict{entries: entries, report: report}
}

// Refuse reports the entry at key as one its reader cannot take, for what
// a type alone does not say.
func (d *Dict) Refuse(key string, err error) { d.tell(key, fmt.Errorf("%s: %w", key, err)) }

func (d *Dict) tell(key string, err error) {
	if _, told := d.reported[key]; told {
		return
	}
	if d.reported == nil {
		d.reported = map[string]struct{}{}
	}
	d.reported[key] = struct{}{}
	d.report(err)
}

// Lookup is the entry at key as a T, and whether d holds one.
func Lookup[T any](d *Dict, key string) (value T, ok bool) {
	value, present, err := dbusx.Entry[T](d.entries, key)
	if err != nil {
		d.tell(key, err)
		return value, false
	}
	return value, present
}

// Or is the entry at key, fallback where d holds none.
func Or[T any](d *Dict, key string, fallback T) T {
	if value, ok := Lookup[T](d, key); ok {
		return value
	}
	return fallback
}

// Value is the entry at key, the zero T where d holds none.
func Value[T any](d *Dict, key string) T {
	var zero T
	return Or(d, key, zero)
}

// Under is the a{sv} d holds at key, empty where it holds none. What is
// mistyped in it is reported under key.
func (d *Dict) Under(key string) *Dict {
	return d.nested(key, held[map[string]dbus.Variant](d, key))
}

// List are the dicts of the aa{sv} d holds at key, none where it holds none.
// What is mistyped in one is reported under key and its index.
func (d *Dict) List(key string) []*Dict {
	entries := held[[]map[string]dbus.Variant](d, key)
	dicts := make([]*Dict, len(entries))
	for i, e := range entries {
		dicts[i] = d.nested(fmt.Sprintf("%s[%d]", key, i), e)
	}
	return dicts
}

func (d *Dict) nested(at string, entries map[string]dbus.Variant) *Dict {
	return New(entries, func(err error) { d.report(fmt.Errorf("%s: %w", at, err)) })
}

// held is the entry at key as the wire typed it: decoding it into a T, as
// Lookup does, rebuilds the variants within and loses their signatures.
func held[T any](d *Dict, key string) T {
	var none T
	v, ok := Lookup[dbus.Variant](d, key)
	if !ok {
		return none
	}
	value, ok := v.Value().(T)
	if !ok {
		d.Refuse(key, fmt.Errorf("the value is a %T of signature %s, not a %T", v.Value(), v.Signature(), none))
	}
	return value
}
