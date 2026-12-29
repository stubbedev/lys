package msgraph

import "slices"

// words are what each of a few values is called by Microsoft. The first is
// what any other value, and any other word, is taken for.
type words[T comparable] []word[T]

type word[T comparable] struct {
	value T
	name  string
}

// told is what value is called, false where it has no word of its own.
func (w words[T]) told(value T) (string, bool) {
	i := slices.IndexFunc(w, func(one word[T]) bool { return one.value == value })
	return w[max(0, i)].name, i >= 0
}

// say is what value, or what it is taken for, is called.
func (w words[T]) say(value T) string {
	name, _ := w.told(value)
	return name
}

// meant is the value that is called name.
func (w words[T]) meant(name string) T {
	return w[max(0, slices.IndexFunc(w, func(one word[T]) bool { return one.name == name }))].value
}
