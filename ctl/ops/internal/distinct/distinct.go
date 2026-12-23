// Package distinct leaves out the repetitions a watch meets: a service
// announces more than a command shows.
package distinct

import (
	"iter"
	"reflect"
)

// Of is what part takes from each value of states, without those that equal
// the one before. An error is passed on.
func Of[S, T any](states iter.Seq2[S, error], part func(S) T) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var last T
		told := false
		for state, err := range states {
			next := part(state)
			if err == nil && told && reflect.DeepEqual(last, next) {
				continue
			}
			last, told = next, err == nil
			if !yield(next, err) {
				return
			}
		}
	}
}
