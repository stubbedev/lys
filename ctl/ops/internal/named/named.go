// Package named finds and completes the things a person names on the
// command line, such as a sound device or an app.
package named

import (
	"context"
	"strconv"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
)

// Kind is a kind of thing, as the messages say that none of them, or
// several, go by a $name; the second has their $count, and says what tells
// them apart.
type Kind struct {
	NoneCalled    locale.Key
	SeveralCalled locale.Key
}

// One is the item of kind that goes by name.
func One[T any](kind Kind, items []T, name string, called func(T, string) bool) (T, error) {
	var found []T
	for _, item := range items {
		if called(item, name) {
			found = append(found, item)
		}
	}
	var none T
	switch len(found) {
	case 0:
		return none, locale.Fail(kind.NoneCalled, Quoted(name))
	case 1:
		return found[0], nil
	default:
		return none, locale.Fail(kind.SeveralCalled, Quoted(name), locale.Int("count", len(found)))
	}
}

// Quoted is the $name a person gave, as a message repeats it.
func Quoted(name string) locale.Arg { return locale.Str("name", strconv.Quote(name)) }

// Completing is the completion that asks service for a list and offers
// each item of it as candidate makes it.
func Completing[S, T any](service op.Service[S], list func(context.Context, S) ([]T, error), candidate func(T) op.Candidate) func(context.Context) ([]op.Candidate, error) {
	return op.CompletingFrom(service, func(ctx context.Context, on S) ([]op.Candidate, error) {
		items, err := list(ctx, on)
		if err != nil {
			return nil, err
		}
		candidates := make([]op.Candidate, len(items))
		for i, item := range items {
			candidates[i] = candidate(item)
		}
		return candidates, nil
	})
}
