package dbusx

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"time"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Declaration is one property of an interface: its name, and how its
// value, a T, crosses the bus as a W, whose Go type is the property's
// D-Bus type. An interface's package declares each property once, as a
// Property or a Plain, and its server publishes and its client reads and
// follows it by that declaration.
type Declaration[T, W any] interface {
	name() string
	encode(T) W
	decode(W) (T, error)
}

// Property declares a property whose value crosses the bus in another
// form.
type Property[T, W any] struct {
	Name   string
	Encode func(T) W
	Decode func(W) (T, error)
}

func (p Property[T, W]) name() string { return p.Name }

func (p Property[T, W]) encode(v T) W { return p.Encode(v) }

func (p Property[T, W]) decode(wire W) (T, error) { return p.Decode(wire) }

// Plain declares, by its name, a property whose value crosses the bus as
// it is.
type Plain[T any] string

func (p Plain[T]) name() string { return string(p) }

func (p Plain[T]) encode(v T) T { return v }

func (p Plain[T]) decode(wire T) (T, error) { return wire, nil }

// Moment declares, by its name, a property that is a point in time, in
// Unix seconds and 0 for none, which is the zero Time.
func Moment(name string) Property[time.Time, int64] {
	return Property[time.Time, int64]{
		Name: name,
		Encode: func(at time.Time) int64 {
			if at.IsZero() {
				return 0
			}
			return at.Unix()
		},
		Decode: func(unix int64) (time.Time, error) {
			if unix == 0 {
				return time.Time{}, nil
			}
			return time.Unix(unix, 0), nil
		},
	}
}

// Seconds declares, by its name, a property that is a length of time in
// whole seconds.
func Seconds(name string) Property[time.Duration, uint32] {
	return Property[time.Duration, uint32]{
		Name:   name,
		Encode: func(d time.Duration) uint32 { return uint32(min(max(d/time.Second, 0), math.MaxUint32)) },
		Decode: func(seconds uint32) (time.Duration, error) { return time.Duration(seconds) * time.Second, nil },
	}
}

// Word declares, by its name, a property that is one of words.
func Word[T ~string](name string, words ...T) Property[T, string] {
	return Property[T, string]{
		Name:   name,
		Encode: func(word T) string { return string(word) },
		Decode: func(wire string) (T, error) {
			if !slices.Contains(words, T(wire)) {
				return "", fmt.Errorf("%q is none of %q", wire, words)
			}
			return T(wire), nil
		},
	}
}

// Read reads p from the service r addresses. It never starts the
// service: one that is not running is ErrNotRunning, whether or not a
// call may start it.
func Read[T, W any](ctx context.Context, r Remote, p Declaration[T, W]) (T, error) {
	var none T
	wire, err := get[W](ctx, r.obj, dbus.FlagNoAutoStart, r.address.Interface, p.name())
	if err != nil {
		return none, err
	}
	v, err := p.decode(wire)
	if err != nil {
		return none, unread(r.obj, r.address.Interface, p.name(), err)
	}
	return v, nil
}

// equality compares two values as they cross the bus. Values Go
// compares with == are compared so, which allocates nothing; a variant
// may hold one it does not.
func equality[W any]() func(a, b W) bool {
	t := reflect.TypeFor[W]()
	if t.Comparable() && !strings.ContainsRune(dbus.SignatureOfType(t).String(), 'v') {
		return func(a, b W) bool { return any(a) == any(b) }
	}
	return func(a, b W) bool { return reflect.DeepEqual(a, b) }
}

func decodeVariant[T, W any](p Declaration[T, W], value dbus.Variant) (T, error) {
	wire, err := VariantAs[W](value)
	if err != nil {
		var none T
		return none, err
	}
	return p.decode(wire)
}
