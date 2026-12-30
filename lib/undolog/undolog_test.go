package undolog

import (
	"context"
	"testing"
)

func none(context.Context) (Step, error) { return nil, nil }

func TestAStepIsTakenOnce(t *testing.T) {
	log := From[string](1)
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
	log := From[string](1)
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

func TestATokenOfAnEarlierRunUndoesNothing(t *testing.T) {
	earlier, now := From[string](7), From[string](70)
	old := earlier.Add(none)
	current := now.Add(none)
	if _, ok := now.Take(old); ok {
		t.Errorf("the token %q of an earlier run undoes a change of this one", old)
	}
	if _, ok := now.Take(current); !ok {
		t.Error("the change of this run went with it")
	}
}
