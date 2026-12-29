package undolog

import (
	"context"
	"testing"
)

func none(context.Context) (Step, error) { return nil, nil }

func TestAStepIsTakenOnce(t *testing.T) {
	var log Log[string]
	first, second := log.Add(none), log.Add(none)
	if first == second {
		t.Fatalf("two changes have the token %q", first)
	}
	if _, ok := log.Take(first); !ok {
		t.Error("the first is not there")
	}
	if _, ok := log.Take(first); ok {
		t.Error("the first is taken twice")
	}
	if _, ok := log.Take(second); !ok {
		t.Error("the second went with the first")
	}
}

func TestTheOldestGoes(t *testing.T) {
	var log Log[string]
	oldest := log.Add(none)
	next := log.Add(none)
	for range kept - 1 {
		log.Add(none)
	}
	if _, ok := log.Take(oldest); ok {
		t.Error("the oldest is still there")
	}
	if _, ok := log.Take(next); !ok {
		t.Error("more than the oldest went")
	}
}
