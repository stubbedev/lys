package testbuild

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

var sink, theirs []*[64]byte

func TestMallocsCountsWhatTheWorkAllocates(t *testing.T) {
	SkipAllocBudget(t)
	if n := Mallocs(func() {
		for range 5 {
			sink = append(sink[:0], new([64]byte))
		}
	}); n < 5 {
		t.Errorf("five escaping allocations counted %d", n)
	}
	sink = nil
}

func TestMallocsLeavesOutAnotherGoroutinesAllocations(t *testing.T) {
	SkipAllocBudget(t)
	procs := runtime.GOMAXPROCS(0)
	if procs < 2 {
		t.Skip("another goroutine allocates alongside only with two Ps")
	}
	start := make(chan struct{})
	var allocated atomic.Bool
	var done sync.WaitGroup
	done.Go(func() {
		<-start
		for range 4096 {
			theirs = append(theirs, new([64]byte))
		}
		allocated.Store(true)
	})
	n := Mallocs(func() {
		close(start)
		for range 1 << 20 {
			if allocated.Load() {
				return
			}
		}
	})
	done.Wait()
	theirs = nil
	if n != 0 {
		t.Errorf("work that allocates nothing counted %d while another goroutine allocated", n)
	}
	if got := runtime.GOMAXPROCS(0); got != procs {
		t.Errorf("GOMAXPROCS is %d after counting, want %d back", got, procs)
	}
}
