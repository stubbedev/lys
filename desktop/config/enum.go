package config

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
)

// enumeration is a string type of a fixed set of values, listed in
// schema order; decoding, encoding, and the JSON Schema read the list,
// so a variant exists in all three or in none. Variant descriptions come
// from the constants' doc comments (see schemadoc.go).
type enumeration interface {
	variants() []string
}

// enumerated is an enumeration of another package, which has the words and
// their descriptions (see schemadoc.enumHomes).
type enumerated interface {
	Values() []string
}

func names[T ~string](values ...T) []string {
	variants := make([]string, len(values))
	for i, v := range values {
		variants[i] = string(v)
	}
	return variants
}

var knownVariants sync.Map // reflect.Type -> []string

// enumVariants returns t's variants, or nil when t is no enumeration.
func enumVariants(t reflect.Type) []string {
	if t.Kind() != reflect.String {
		return nil
	}
	if v, ok := knownVariants.Load(t); ok {
		variants, _ := v.([]string)
		return variants
	}
	var variants []string
	if e, ok := reflect.TypeAssert[enumeration](zeroOf(t)); ok {
		variants = e.variants()
	} else if e, ok := reflect.TypeAssert[enumerated](zeroOf(t)); ok {
		variants = e.Values()
	}
	knownVariants.Store(t, variants)
	return variants
}

// decodeEnum validates s against the variants.
func decodeEnum(variants []string, v any) (string, error) {
	s, ok := v.(string)
	if !ok {
		return "", errors.New("invalid type: unit variant, expected string only")
	}
	if slices.Contains(variants, s) {
		return s, nil
	}
	return "", fmt.Errorf("unknown variant `%s`, %s", s, expectedOneOf(variants))
}

// typeOf is reflect.TypeFor, kept short for the schema tables.
func typeOf[T any]() reflect.Type { return reflect.TypeFor[T]() }

// valueOf returns the addressable value behind a pointer.
func valueOf[T any](p *T) reflect.Value { return reflect.ValueOf(p).Elem() }

// parseVariant reads s as one of values, what naming the kind of value in
// the error.
func parseVariant[T ~string](what string, values []T, s string) (T, error) {
	if v := T(s); slices.Contains(values, v) {
		return v, nil
	}
	return "", fmt.Errorf("unknown %s %q, %s", what, s, expectedOneOf(names(values...)))
}

// expectedOneOf renders the accepted variants for an error message.
func expectedOneOf(variants []string) string {
	quoted := make([]string, len(variants))
	for i, n := range variants {
		quoted[i] = "`" + n + "`"
	}
	switch len(quoted) {
	case 0:
		return "there are no variants"
	case 1:
		return "expected " + quoted[0]
	case 2:
		return "expected " + quoted[0] + " or " + quoted[1]
	}
	return "expected one of " + strings.Join(quoted, ", ")
}
