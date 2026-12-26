package dbus

import (
	"fmt"
	"math"
	"reflect"
)

// convertible returns whether Store turns values of type src into ones of
// type dest: an integer into another integer type that has it, anything else
// within its kind (lys-lib patch). Upstream took every conversion Go has,
// which makes an integer the character of that code, cuts the fraction off a
// double, and makes a number a peer sent a descriptor of the receiver's.
func convertible(dest, src reflect.Type) bool {
	switch {
	case !src.ConvertibleTo(dest):
		return false
	case dest.Kind() == reflect.Interface:
		return true
	case isDescriptor(dest) || isDescriptor(src):
		return dest == src
	default:
		return dest.Kind() == src.Kind() || isInteger(dest) && isInteger(src)
	}
}

// convert returns src as a dest, or an error where dest has no such value.
func convert(dest reflect.Type, src reflect.Value) (reflect.Value, error) {
	if !convertible(dest, src.Type()) {
		return reflect.Value{}, fmt.Errorf(
			"dbus.Store: type mismatch: cannot convert %s to %s",
			src.Type(), dest)
	}
	if isInteger(dest) && !fits(dest, src) {
		return reflect.Value{}, fmt.Errorf(
			"dbus.Store: the %s %v does not fit in %s",
			src.Type(), src, dest)
	}
	return src.Convert(dest), nil
}

func isDescriptor(t reflect.Type) bool {
	return t == reflect.TypeFor[UnixFD]() || t == reflect.TypeFor[UnixFDIndex]()
}

func isInteger(t reflect.Type) bool {
	return isSigned(t) || t.Kind() >= reflect.Uint && t.Kind() <= reflect.Uint64
}

func isSigned(t reflect.Type) bool {
	return t.Kind() >= reflect.Int && t.Kind() <= reflect.Int64
}

// fits returns whether the integer type t has the integer n.
func fits(t reflect.Type, n reflect.Value) bool {
	switch {
	case n.CanInt() && isSigned(t):
		return !t.OverflowInt(n.Int())
	case n.CanInt():
		return n.Int() >= 0 && !t.OverflowUint(uint64(n.Int()))
	case isSigned(t):
		return n.Uint() <= math.MaxInt64 && !t.OverflowInt(int64(n.Uint()))
	default:
		return !t.OverflowUint(n.Uint())
	}
}
