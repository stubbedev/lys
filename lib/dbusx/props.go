package dbusx

import (
	"context"
	"fmt"
	"reflect"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Get reads the property prop of iface on obj as a T. A value whose
// D-Bus signature is not T's is an error: it is never converted.
func Get[T any](ctx context.Context, obj dbus.BusObject, iface, prop string) (T, error) {
	return get[T](ctx, obj, 0, iface, prop)
}

func get[T any](ctx context.Context, obj dbus.BusObject, flags dbus.Flags, iface, prop string) (T, error) {
	var raw dbus.Variant
	if err := obj.CallWithContext(ctx, MethodGet, flags, iface, prop).Store(&raw); err != nil {
		var zero T
		return zero, unread(obj, iface, prop, received(err))
	}
	v, err := VariantAs[T](raw)
	if err != nil {
		return v, unread(obj, iface, prop, err)
	}
	return v, nil
}

func unread(obj dbus.BusObject, iface, prop string, err error) error {
	return fmt.Errorf("read %s.%s of %s at %s: %w", iface, prop, obj.Destination(), obj.Path(), err)
}

// GetAll reads every property of iface on obj.
func GetAll(ctx context.Context, obj dbus.BusObject, iface string) (map[string]dbus.Variant, error) {
	props, _, err := GetAllAsOf(ctx, obj, iface)
	return props, err
}

// GetAllAsOf is GetAll with the sequence of the reply, which orders the
// values against those a PropertiesChanged of obj carries.
func GetAllAsOf(ctx context.Context, obj dbus.BusObject, iface string) (props map[string]dbus.Variant, answered dbus.Sequence, err error) {
	return getAll(ctx, obj, 0, iface)
}

func getAll(ctx context.Context, obj dbus.BusObject, flags dbus.Flags, iface string) (props map[string]dbus.Variant, answered dbus.Sequence, err error) {
	call := obj.CallWithContext(ctx, MethodGetAll, flags, iface)
	props, err = propertiesOf(call, obj, iface)
	return props, call.ResponseSequence, err
}

// propertiesOf are the properties of iface on obj that call, a finished
// GetAll, was answered with.
func propertiesOf(call *dbus.Call, obj dbus.BusObject, iface string) (map[string]dbus.Variant, error) {
	err := received(call.Err)
	if err == nil {
		var props map[string]dbus.Variant
		if props, err = wireValues(call.Body); err == nil {
			return props, nil
		}
	}
	return nil, fmt.Errorf("read the properties of %s of %s at %s: %w", iface, obj.Destination(), obj.Path(), err)
}

// Properties are the properties read of one object, or why they were not.
type Properties struct {
	Values map[string]dbus.Variant
	Err    error
}

// GetAllOf is GetAll on each of objs, asked for all at once, so that many
// objects take one round trip. The answers are in the order of objs.
func GetAllOf(ctx context.Context, objs []dbus.BusObject, iface string) []Properties {
	calls := make([]*dbus.Call, len(objs))
	for i, obj := range objs {
		calls[i] = obj.GoWithContext(ctx, MethodGetAll, 0, make(chan *dbus.Call, 1), iface)
	}
	read := make([]Properties, len(objs))
	for i, call := range calls {
		<-call.Done
		read[i].Values, read[i].Err = propertiesOf(call, objs[i], iface)
	}
	return read
}

// wireValues are the property values a message carries first in body,
// uncopied. A dict of another type is an error, where storing it would
// make variants of its values.
func wireValues(body []any) (map[string]dbus.Variant, error) {
	if len(body) > 0 {
		if values, ok := body[0].(map[string]dbus.Variant); ok {
			return values, nil
		}
	}
	return nil, fmt.Errorf("the message carries (%s) where a{sv} belongs", dbus.SignatureOf(body...))
}

// Entry is the value dict, an a{sv}, holds under key as a T, and whether it
// holds one: an absent key is no error, and a value whose D-Bus signature
// is not T's is one, naming the key.
func Entry[T any](dict map[string]dbus.Variant, key string) (value T, present bool, err error) {
	raw, present := dict[key]
	if !present {
		return value, false, nil
	}
	value, err = VariantAs[T](raw)
	if err != nil {
		return value, true, fmt.Errorf("%s: %w", key, err)
	}
	return value, true, nil
}

// VariantAs is value as a T. As a dbus.Variant it is whatever value holds,
// of its own type or, where that type is a variant, of any. A value whose
// D-Bus signature is not T's is an error: it is never converted.
func VariantAs[T any](value dbus.Variant) (T, error) {
	if v, ok := any(value).(T); ok {
		if held, ok := value.Value().(T); ok {
			return held, nil
		}
		return v, nil
	}
	var v T
	want := reflect.TypeFor[T]()
	if got, sig := value.Signature(), dbus.SignatureOfType(want); got != sig {
		return v, fmt.Errorf("the value is a %T of signature %s, not a %s of signature %s", value.Value(), got, want, sig)
	}
	if err := dbus.Store([]any{value.Value()}, &v); err != nil {
		return v, fmt.Errorf("decode the %s value: %w", value.Signature(), err)
	}
	return v, nil
}
