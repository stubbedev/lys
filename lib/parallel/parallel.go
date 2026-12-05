// Package parallel bounds the goroutines work off a frame loop spreads
// over, so a frame loop of the same process always finds a processor.
package parallel

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// Background is how many goroutines background work may keep running
// at once: one fewer than GOMAXPROCS, and at least one.
func Background() int { return max(1, runtime.GOMAXPROCS(0)-1) }

// Each calls the function worker returns with every index of [0, n),
// on at most Background goroutines, worker running once on each. With
// one, it runs on the calling goroutine.
func Each(n int, worker func() func(i int)) {
	if n <= 0 {
		return
	}
	workers := min(Background(), n)
	if workers == 1 {
		run := worker()
		for i := range n {
			run(i)
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			run := worker()
			for i := int(next.Add(1) - 1); i < n; i = int(next.Add(1) - 1) {
				run(i)
			}
		})
	}
	wg.Wait()
}
