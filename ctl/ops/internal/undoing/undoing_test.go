package undoing

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type token string

func TestAllChangesAreMadeOrNone(t *testing.T) {
	refused, stuck := errors.New("refused"), errors.New("stuck")
	for name, tc := range map[string]struct {
		changes []error
		undo    error
		did     []string
		want    Changes[token]
		fails   []error
	}{
		"none":                     {},
		"one":                      {changes: []error{nil}, did: []string{"make a"}, want: Changes[token]{Change: Change[token]{Undo: "a"}, Then: []token{}}},
		"the last is undone first": {changes: []error{nil, nil, nil}, did: []string{"make a", "make b", "make c"}, want: Changes[token]{Change: Change[token]{Undo: "c"}, Then: []token{"b", "a"}}},
		"the first fails":          {changes: []error{refused, nil}, did: []string{"make a"}, fails: []error{refused}},
		"the last fails":           {changes: []error{nil, nil, refused}, did: []string{"make a", "make b", "make c", "undo b", "undo a"}, fails: []error{refused}},
		"nor can it go back":       {changes: []error{nil, refused}, undo: stuck, did: []string{"make a", "make b", "undo a"}, fails: []error{refused, stuck}},
	} {
		t.Run(name, func(t *testing.T) {
			var did []string
			changes := make([]func(context.Context) (token, error), len(tc.changes))
			for i, err := range tc.changes {
				changes[i] = func(context.Context) (token, error) {
					made := token('a' + rune(i))
					did = append(did, "make "+string(made))
					return made, err
				}
			}
			got, err := All(t.Context(), func(_ context.Context, back token) (token, error) {
				did = append(did, "undo "+string(back))
				return "", tc.undo
			}, changes...)
			if !reflect.DeepEqual(got, tc.want) || !reflect.DeepEqual(did, tc.did) {
				t.Errorf("got %+v after %q, want %+v after %q", got, did, tc.want, tc.did)
			}
			if (err != nil) != (len(tc.fails) > 0) {
				t.Errorf("error %v", err)
			}
			for _, want := range tc.fails {
				if !errors.Is(err, want) {
					t.Errorf("error %v is not %v", err, want)
				}
			}
		})
	}
}
