package distinct

import (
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
