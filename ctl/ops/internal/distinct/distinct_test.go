package distinct

import (
	"context"
	"errors"
	"iter"
	"slices"
	"testing"
)

type reading struct {
	shown, hidden int
	err           error
}

func readings(all ...reading) iter.Seq2[reading, error] {
	return func(yield func(reading, error) bool) {
		for _, r := range all {
			if !yield(r, r.err) {
				return
			}
		}
	}
}

func TestOf(t *testing.T) {
	lost := errors.New("lost")
	var shown []int
	var failures int
	for n, err := range Of(readings(reading{shown: 0}, reading{hidden: 1}, reading{shown: 1}, reading{shown: 1}, reading{shown: 1, err: lost}, reading{shown: 1}, reading{}), func(r reading) int { return r.shown }) {
		if err != nil {
			failures++
			continue
		}
		shown = append(shown, n)
	}
	if want := []int{0, 1, 1, 0}; !slices.Equal(shown, want) || failures != 1 {
		t.Errorf("shown %v with %d failures, want %v with one", shown, failures, want)
	}
}

func TestOfStopsWhenItsReaderDoes(t *testing.T) {
	read := 0
	states := func(yield func(int, error) bool) {
		for yield(read, nil) {
			read++
		}
	}
	for range Of(states, func(n int) int { return n }) {
		break
	}
	if read != 0 {
		t.Errorf("read %d more", read)
	}
}

func TestReadTellsAgainAfterATickThatChangedSomething(t *testing.T) {
	ticks, stopped := make(chan struct{}, 3), false
	changes := func(context.Context) (<-chan struct{}, func() error, error) {
		return ticks, func() error { stopped = true; return nil }, nil
	}
	for range 3 {
		ticks <- struct{}{}
	}
	close(ticks)
	answers := []int{1, 1, 2, 2}
	var told []int
	for n, err := range Read(t.Context(), changes, func(context.Context) (int, error) {
		n := answers[0]
		answers = answers[1:]
		return n, nil
	}) {
		if err != nil {
			t.Fatal(err)
		}
		told = append(told, n)
	}
	if !slices.Equal(told, []int{1, 2}) || len(answers) != 0 || !stopped {
		t.Errorf("told %v, %d answers are left, stopped %t", told, len(answers), stopped)
	}
}

func TestReadTellsOfAServiceThatIsLost(t *testing.T) {
	lost := errors.New("lost")
	for name, tc := range map[string]struct {
		ended bool
		why   error
		want  []error
	}{
		"lost":              {why: lost, want: []error{nil, lost}},
		"ended by the user": {ended: true, why: lost, want: []error{nil}},
		"ended quietly":     {want: []error{nil}},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		ticks := make(chan struct{})
		changes := func(context.Context) (<-chan struct{}, func() error, error) {
			return ticks, func() error { return tc.why }, nil
		}
		var got []error
		for _, err := range Read(ctx, changes, func(context.Context) (int, error) { return 0, nil }) {
			if len(got) == 0 {
				if tc.ended {
					cancel()
				}
				close(ticks)
			}
			got = append(got, err)
		}
		cancel()
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

func TestReadEndsWithAFailure(t *testing.T) {
	lost := errors.New("lost")
	works := func(context.Context) (<-chan struct{}, func() error, error) {
		return make(chan struct{}), func() error { return nil }, nil
	}
	fails := func(context.Context) (<-chan struct{}, func() error, error) { return nil, nil, lost }
	for name, changes := range map[string]Changes{"reading": works, "following": fails} {
		var failures []error
		for _, err := range Read(t.Context(), changes, func(context.Context) (int, error) { return 0, lost }) {
			failures = append(failures, err)
		}
		if len(failures) != 1 || !errors.Is(failures[0], lost) {
			t.Errorf("%s: %v", name, failures)
		}
	}
}
