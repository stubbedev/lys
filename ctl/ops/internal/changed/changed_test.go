package changed

import (
	"errors"
	"iter"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

type thing struct {
	name  string
	state int
}

func same(a, b thing) bool  { return a.name == b.name }
func equal(a, b thing) bool { return a == b }

func lists(failure error, all ...[]thing) iter.Seq2[[]thing, error] {
	return func(yield func([]thing, error) bool) {
		for _, list := range all {
			if !yield(list, nil) {
				return
			}
		}
		if failure != nil {
			yield(nil, failure)
		}
	}
}

func TestOf(t *testing.T) {
	lost := errors.New("lost")
	var got []Thing[thing]
	var failure error
	for change, err := range Of(lists(lost,
		[]thing{{"a", 1}, {"b", 1}},
		[]thing{{"b", 1}, {"a", 1}},
		[]thing{{"b", 2}, {"c", 1}},
		nil,
	), same, equal) {
		if failure = err; err == nil {
			got = append(got, change)
		}
	}
	want := []Thing[thing]{
		{Item: thing{"a", 1}},
		{Item: thing{"b", 1}},
		{Item: thing{"a", 1}, Gone: true},
		{Item: thing{"b", 2}},
		{Item: thing{"c", 1}},
		{Item: thing{"b", 2}, Gone: true},
		{Item: thing{"c", 1}, Gone: true},
	}
	if !slices.Equal(got, want) || !errors.Is(failure, lost) {
		t.Errorf("got %v and %v, want %v and %v", got, failure, want, lost)
	}
}

func TestOfStopsWhenItsReaderDoes(t *testing.T) {
	for _, stop := range []int{1, 2, 3} {
		read := 0
		for range Of(lists(nil, []thing{{"a", 1}, {"b", 1}}, []thing{{"c", 1}}), same, equal) {
			if read++; read == stop {
				break
			}
		}
		if read != stop {
			t.Errorf("read %d, want %d", read, stop)
		}
	}
}
