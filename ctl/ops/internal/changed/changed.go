// Package changed makes a watch of single things of one of whole lists.
package changed

import (
	"iter"
	"slices"
)

// Thing is a thing of a list that is new or another than before, or gone.
type Thing[T any] struct {
	// Item is the thing as the last list that had it says.
	Item T
	Gone bool
}

// Of is what each of lists has another than the list before, those that are
// gone first. All of the first list is new. same tells whether two items are
// one thing, and equal whether that is as it was.
func Of[T any](lists iter.Seq2[[]T, error], same, equal func(a, b T) bool) iter.Seq2[Thing[T], error] {
	return func(yield func(Thing[T], error) bool) {
		var before []T
		for now, err := range lists {
			if err != nil {
				yield(Thing[T]{}, err)
				return
			}
			for _, was := range before {
				if !slices.ContainsFunc(now, func(is T) bool { return same(was, is) }) && !yield(Thing[T]{Item: was, Gone: true}, nil) {
					return
				}
			}
			for _, is := range now {
				i := slices.IndexFunc(before, func(was T) bool { return same(was, is) })
				if (i < 0 || !equal(before[i], is)) && !yield(Thing[T]{Item: is}, nil) {
					return
				}
			}
			before = now
		}
	}
}
