package parallel

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func withProcs(t *testing.T, procs int) {
	t.Helper()
	old := runtime.GOMAXPROCS(procs)
	t.Cleanup(func() { runtime.GOMAXPROCS(old) })
}

func TestBackgroundLeavesOneProcessor(t *testing.T) {
	for _, c := range []struct{ procs, want int }{{1, 1}, {2, 1}, {4, 3}, {8, 7}} {
		withProcs(t, c.procs)
		if got := Background(); got != c.want {
			t.Errorf("GOMAXPROCS %d: Background %d, want %d", c.procs, got, c.want)
		}
	}
}

type tally struct {
	workers    atomic.Int64
	mu         sync.Mutex
	seen       map[int]int
	goroutines map[uint64]bool
}

func (c *tally) each(n int) {
	c.seen, c.goroutines = map[int]int{}, map[uint64]bool{}
	Each(n, func() func(int) {
		c.workers.Add(1)
		return func(i int) {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.seen[i]++
			c.goroutines[testbuild.GoroutineID()] = true
		}
	})
}

func TestEachRunsEveryIndexOnceOnAtMostBackgroundWorkers(t *testing.T) {
	for _, c := range []struct{ procs, n, workers int }{{4, 100, 3}, {8, 100, 7}, {8, 2, 2}} {
		withProcs(t, c.procs)
		var got tally
		got.each(c.n)
		if w := got.workers.Load(); w != int64(c.workers) {
			t.Errorf("GOMAXPROCS %d, %d indices: %d workers, want %d", c.procs, c.n, w, c.workers)
		}
		if len(got.goroutines) > c.workers {
			t.Errorf("GOMAXPROCS %d, %d indices: ran on %d goroutines, want at most %d", c.procs, c.n, len(got.goroutines), c.workers)
		}
		for i := range c.n {
			if got.seen[i] != 1 {
				t.Errorf("GOMAXPROCS %d: index %d ran %d times", c.procs, i, got.seen[i])
			}
		}
		if len(got.seen) != c.n {
			t.Errorf("GOMAXPROCS %d: ran %d indices, want %d", c.procs, len(got.seen), c.n)
		}
	}
}

func TestEachWithOneWorkerRunsOnTheCaller(t *testing.T) {
	caller := testbuild.GoroutineID()
	for _, procs := range []int{1, 2} {
		withProcs(t, procs)
		var got tally
		got.each(10)
		if got.workers.Load() != 1 || len(got.goroutines) != 1 || !got.goroutines[caller] || len(got.seen) != 10 {
			t.Errorf("GOMAXPROCS %d: %d workers on goroutines %v ran %d indices, want one worker on the caller %d running 10", procs, got.workers.Load(), got.goroutines, len(got.seen), caller)
		}
	}
}

func TestEachOfNothingStartsNoWorker(t *testing.T) {
	var got tally
	got.each(0)
	if got.workers.Load() != 0 {
		t.Errorf("%d workers for no indices", got.workers.Load())
	}
}
