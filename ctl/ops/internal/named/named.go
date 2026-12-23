// Package named finds and completes the things a person names on the
// command line, such as a sound device or an app.
package named

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/ctl/op"
)

// Kind is a kind of thing: the word for one of them, and what tells apart
// those that share a name.
type Kind struct {
	Word string
	Key  string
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
		return none, fmt.Errorf("no %s is called %q", kind.Word, name)
	case 1:
		return found[0], nil
	default:
		return none, fmt.Errorf("%d %ss are called %q; name one of them by its %s", len(found), kind.Word, name, kind.Key)
	}
}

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
