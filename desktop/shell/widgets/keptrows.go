package widgets

import (
	"iter"
	"maps"

	"github.com/stubbedev/lys/ui/widget"
)

// Kept are the parts of something by what each is built of, gathered anew part
// by part: one gathered before stays, and Settle forgets those that were not.
type Kept[K comparable, P any] struct {
	held, next map[nthKey[K]]P
	seen       map[K]int
}

// nthKey is a key and how many parts before it have the same: two things alike
// in every way are still two parts.
type nthKey[K comparable] struct {
	key K
	nth int
}

// Part is the next part of key, built where none was held.
func (k *Kept[K, P]) Part(key K, build func() P) P {
	if k.next == nil {
		k.next, k.seen = make(map[nthKey[K]]P, len(k.held)), make(map[K]int, len(k.held))
	}
	at := nthKey[K]{key: key, nth: k.seen[key]}
	k.seen[key]++
	part, ok := k.held[at]
	if !ok {
		part = build()
	}
	k.next[at] = part
	return part
}

// Settle ends a gathering: what it gathered is what is held.
func (k *Kept[K, P]) Settle() { k.held, k.next, k.seen = k.next, nil, nil }

// At is the first part held for key, the zero P for none.
func (k *Kept[K, P]) At(key K) P { return k.held[nthKey[K]{key: key}] }

// Len is how many parts are held.
func (k *Kept[K, P]) Len() int { return len(k.held) }

// All are the parts held, in no order.
func (k *Kept[K, P]) All() iter.Seq[P] { return maps.Values(k.held) }

// KeptRow is a row of KeptRows: its widget, and what has it show a value, nil
// for a row that shows nothing but its key.
type KeptRow[V any] struct {
	Root widget.Widget
	Show func(V)
}

// KeptRows are the rows of a list that is given anew whenever it may have
// changed: a row stays for as long as a value has its key, and shows what that
// value says. A key carries everything a row is built of and cannot change in
// place; BoxRows are for rows that are built again when their value changes.
type KeptRows[K comparable, V any] struct {
	Kept[K, KeptRow[V]]
	key   func(V) K
	build func(V) KeptRow[V]
}

// NewKeptRows are no rows yet, each value's by its key.
func NewKeptRows[K comparable, V any](key func(V) K, build func(V) KeptRow[V]) *KeptRows[K, V] {
	return &KeptRows[K, V]{key: key, build: build}
}

// WholeRows are rows that show nothing but their value, so another value is
// another row.
func WholeRows[V comparable](build func(V) widget.Widget) *KeptRows[V, V] {
	return NewKeptRows(func(v V) V { return v }, func(v V) KeptRow[V] { return KeptRow[V]{Root: build(v)} })
}

// Of are the rows of values, in order; the others are forgotten.
func (r *KeptRows[K, V]) Of(values []V) []widget.Widget {
	out := make([]widget.Widget, len(values))
	for i, v := range values {
		row := r.Part(r.key(v), func() KeptRow[V] { return r.build(v) })
		if row.Show != nil {
			row.Show(v)
		}
		out[i] = row.Root
	}
	r.Settle()
	return out
}
