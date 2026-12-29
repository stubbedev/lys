package offloop

import (
	"context"
	"testing"
	"time"
)

type inline struct{ invoked int }

func (l *inline) Spawn(fn func()) { fn() }

func (l *inline) Invoke(fn func()) {
	l.invoked++
	fn()
}

func TestAnAnswerComesBackToTheLoopUnlessLifeEnded(t *testing.T) {
	life, end := context.WithCancel(context.Background())
	l := &inline{}
	var got []int
	ask := func() {
		Call(life, l, time.Minute, func(context.Context) (int, error) { return 5, nil }, func(n int, _ error) { got = append(got, n) })
	}
	ask()
	end()
	ask()
	if l.invoked != 1 || len(got) != 1 || got[0] != 5 {
		t.Errorf("came back %d times with %v, want once with 5", l.invoked, got)
	}
}
