package dbusx

import (
	"context"
	"errors"
	"fmt"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Followed is a property of an interface and what takes its values.
type Followed struct {
	name    string
	deliver func(dbus.Variant) error
}

// OnProperty has handle take the values of p. A descriptor in a value is
// closed once handle returns, so a handler that keeps one duplicates it.
func OnProperty[T, W any](p Declaration[T, W], handle func(T)) Followed {
	return Followed{name: p.name(), deliver: func(value dbus.Variant) error {
		v, err := decodeVariant(p, value)
		if err != nil {
			return err
		}
		handle(v)
		return nil
	}}
}

// Follow has handle take the value p has now, each one the service
// announces, and the one it has whenever the service comes back; none is
// older than one handled before it. failed is told ErrNotRunning when
// there is no service, at the start or once it leaves: until the next
// value there is none. It is also told of each value that could not be
// read or understood, after which the last one handled stands. Both run
// on the watch's goroutine, one at a time, and neither may stop the
// watch. Following never starts the service.
func Follow[T, W any](ctx context.Context, r Remote, p Declaration[T, W], handle func(T), failed func(error)) (*Watch, error) {
	return FollowAll(ctx, r, failed, OnProperty(p, handle))
}

// FollowAll is Follow for several properties of one interface, at the
// cost of following one: they share the watch and are read at once.
func FollowAll(ctx context.Context, r Remote, failed func(error), properties ...Followed) (*Watch, error) {
	return followAll(ctx, r, failed, func() {}, properties)
}

// Record is a value that several properties of one interface make up: it
// lists them, each with a handler that keeps its value in the R given.
type Record[R any] func(*R) []Followed

// Read reads the properties at once, as ReadAll does.
func (record Record[R]) Read(ctx context.Context, r Remote) (R, error) {
	var value, none R
	if err := ReadAll(ctx, r, record(&value)...); err != nil {
		return none, err
	}
	return value, nil
}

// Follow is FollowAll for the value the properties make up. handle takes
// it once for all that were announced together, and not while one of them
// could not be understood.
func (record Record[R]) Follow(ctx context.Context, r Remote, handle func(R), failed func(error)) (*Watch, error) {
	value := new(R)
	return followAll(ctx, r, failed, func() { handle(*value) }, record(value))
}

func followAll(ctx context.Context, r Remote, failed func(error), settled func(), properties []Followed) (*Watch, error) {
	if r.conn == nil {
		return nil, fmt.Errorf("follow %s: %w", r.address.Interface, errNoBus())
	}
	following, cancel := context.WithCancel(ctx)
	f := &follower{remote: r, properties: properties, failed: failed, settled: settled}
	watch, err := startWatch(following, r.conn, FromOwner(r.address.Name), failed,
		func() { f.report(f.read(following)) },
		[]Route{
			f.announcements(),
			OnOwnerChange(r.address.Name, func(old, owner string, announced dbus.Sequence) error {
				return f.ownerChanged(following, old, owner, announced)
			}),
		})
	if err != nil {
		cancel()
		return nil, fmt.Errorf("follow %s: %w", r.address.Interface, err)
	}
	watch.cancel = cancel
	return watch, nil
}

// ReadAll reads several properties of one interface at once and hands
// each to its handler; none of them is newer than another. Like Read it
// never starts the service.
func ReadAll(ctx context.Context, r Remote, properties ...Followed) error {
	values, _, err := getAll(ctx, r.obj, dbus.FlagNoAutoStart, r.address.Interface)
	if err != nil {
		return err
	}
	return r.deliver(values, properties)
}

type presence uint8

const (
	unknown presence = iota
	present
	absent
)

// follower is one FollowAll, on its watch's goroutine.
type follower struct {
	remote     Remote
	properties []Followed
	failed     func(error)
	// settled runs once every property that arrived together was handled.
	settled func()
	service presence
	// asOf is the reply the values were last read from: what was
	// announced before it is already in them.
	asOf dbus.Sequence
}

func (f *follower) report(err error) {
	if err != nil {
		f.failed(err)
	}
}

func (f *follower) announcements() Route {
	return Route{
		objects: objects{path: f.remote.address.Path},
		iface:   PropertiesInterface,
		member:  PropertiesChanged.signal.member,
		name:    PropertiesChanged.Name(),
		deliver: func(sig *dbus.Signal) error { return errors.Join(f.announced(sig), sig.CloseFDs()) },
	}.WithArg0(f.remote.address.Interface)
}

func (f *follower) announced(sig *dbus.Signal) error {
	if f.service == present && sig.Sequence <= f.asOf {
		return nil
	}
	values, err := wireValues(sig.Body[min(1, len(sig.Body)):])
	if err != nil {
		return fmt.Errorf("%s from %s at %s: %w", sig.Name, sig.Sender, sig.Path, err)
	}
	f.service = present
	var errs []error
	arrived := false
	for _, p := range f.properties {
		value, ok := values[p.name]
		if !ok {
			continue
		}
		arrived = true
		if err := p.deliver(value); err != nil {
			errs = append(errs, fmt.Errorf("%s from %s at %s: %s.%s: %w", sig.Name, sig.Sender, sig.Path, f.remote.address.Interface, p.name, err))
		}
	}
	if arrived && len(errs) == 0 {
		f.settled()
	}
	return errors.Join(errs...)
}

func (f *follower) ownerChanged(ctx context.Context, old, owner string, announced dbus.Sequence) error {
	if f.service == present && announced <= f.asOf {
		return nil
	}
	if old != "" {
		f.left(fmt.Errorf("follow %s: %w", f.remote.address.Interface, ErrNotRunning))
	}
	if owner == "" {
		return nil
	}
	return f.read(ctx)
}

func (f *follower) left(why error) {
	if f.service != absent {
		f.service = absent
		f.failed(why)
	}
}

func (f *follower) read(ctx context.Context) error {
	reading, cancel := context.WithTimeout(ctx, watchTimeout)
	defer cancel()
	values, answered, err := getAll(reading, f.remote.obj, dbus.FlagNoAutoStart, f.remote.address.Interface)
	switch {
	case ctx.Err() != nil:
		return dbus.CloseFDs([]any{values})
	case errors.Is(err, ErrNotRunning):
		f.left(err)
		return nil
	case err != nil:
		f.service = unknown
		return err
	}
	f.service, f.asOf = present, answered
	if err := f.remote.deliver(values, f.properties); err != nil {
		return err
	}
	f.settled()
	return nil
}

// deliver hands each of properties its value among those read from r.
func (r Remote) deliver(values map[string]dbus.Variant, properties []Followed) error {
	var errs []error
	for _, p := range properties {
		value, ok := values[p.name]
		if !ok {
			errs = append(errs, unread(r.obj, r.address.Interface, p.name, ErrUnavailable.Errorf("the service has no such property")))
			continue
		}
		if err := p.deliver(value); err != nil {
			errs = append(errs, unread(r.obj, r.address.Interface, p.name, err))
		}
	}
	return errors.Join(append(errs, dbus.CloseFDs([]any{values}))...)
}
