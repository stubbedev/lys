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

func TestAllocsPerRunIsTheMeanOfTheCountedRuns(t *testing.T) {
	SkipAllocBudget(t)
	runs := 0
	n := AllocsPerRun(10, func() {
		if runs++; runs == 1 {
			for range 1000 {
				sink = append(sink[:0], new([64]byte))
			}
		}
		for range 3 {
			sink = append(sink[:0], new([64]byte))
		}
	})
	sink = nil
	if n != 3 || runs != 11 {
		t.Errorf("three allocations a run counted %v over %d runs, want 3 over 11", n, runs)
	}
}

func TestAllocsPerRunLeavesOutAGoroutineAlreadyWaiting(t *testing.T) {
	SkipAllocBudget(t)
	var done sync.WaitGroup
	runs := 0
	n := AllocsPerRun(1, func() {
		if runs++; runs > 1 {
			runtime.Gosched()
			return
		}
		done.Go(func() {
			for range 4096 {
				theirs = append(theirs, new([64]byte))
			}
		})
	})
	done.Wait()
	theirs = nil
	if n != 0 {
		t.Errorf("work that allocates nothing counted %v while a goroutine from before it allocated", n)
	}
}

func TestAllocatedCountsTheBytesTheWorkAllocates(t *testing.T) {
	SkipAllocBudget(t)
	a := Allocated(func() {
		for range 4 {
			sink = append(sink[:0], new([64]byte))
		}
	})
	if a.Mallocs < 4 || a.Bytes < 4*64 {
		t.Errorf("four escaping 64-byte allocations counted %d objects and %d bytes", a.Mallocs, a.Bytes)
	}
	sink = nil
	if a := Allocated(func() {}); a.Mallocs != 0 || a.Bytes != 0 {
		t.Errorf("work that allocates nothing counted %d objects and %d bytes", a.Mallocs, a.Bytes)
	}
}

func TestHeldCountsWhatAValueKeepsAndNotWhatItsMakingDropped(t *testing.T) {
	SkipAllocBudget(t)
	const kept, dropped = 1 << 20, 8 << 20
	held := Held(func() []byte {
		sink = append(sink[:0], new([64]byte))
		scratch := make([]byte, dropped)
		value := make([]byte, kept)
		copy(value, scratch)
		return value
	})
	sink = nil
	if held.Bytes < kept || held.Bytes >= dropped {
		t.Errorf("a value of %d bytes, made beside %d dropped, holds %d", kept, dropped, held.Bytes)
	}
}

func TestHeldCountsNothingThatTheFirstMakingSetsUp(t *testing.T) {
	SkipAllocBudget(t)
	const kept, once = 1 << 20, 8 << 20
	setUp := sync.OnceValue(func() []byte { return make([]byte, once) })
	held := Held(func() []byte {
		setUp()
		return make([]byte, kept)
	})
	runtime.KeepAlive(setUp)
	if held.Bytes < kept || held.Bytes >= once {
		t.Errorf("a value of %d bytes, made beside %d set up once, holds %d", kept, once, held.Bytes)
	}
}

func TestOverlappingMeasurementsTakeTurns(t *testing.T) {
	procs := runtime.GOMAXPROCS(0)
	if procs < 2 {
		t.Skip("a measurement restoring the wrong GOMAXPROCS shows only with two Ps")
	}
	firstRunning := make(chan struct{})
	var secondRan, secondRanDuringFirst atomic.Bool
	var done sync.WaitGroup
	done.Go(func() {
		<-firstRunning
		Allocated(func() { secondRan.Store(true) })
	})
	Allocated(func() {
		close(firstRunning)
		for range 1000 {
			runtime.Gosched()
			if secondRan.Load() {
				secondRanDuringFirst.Store(true)
				return
			}
		}
	})
	done.Wait()
	if secondRanDuringFirst.Load() {
		t.Error("a second measurement ran inside the first")
	}
	if got := runtime.GOMAXPROCS(0); got != procs {
		t.Errorf("GOMAXPROCS is %d after two overlapping measurements, want %d back", got, procs)
	}
}

var (
	pooled  sync.Pool
	counted [3]*[64]byte
)

func cycle() {
	b, _ := pooled.Get().(*[64]byte)
	if b == nil {
		b = new([64]byte)
	}
	pooled.Put(b)
}

func drainPool() {
	Allocated(func() {
		for pooled.Get() != nil {
		}
	})
}

func TestAllocatedCountsAPoolColdOnItsP(t *testing.T) {
	SkipAllocBudget(t)
	drainPool()
	if n := Mallocs(cycle); n != 1 {
		t.Errorf("a pool holding nothing on the measured P counted %d allocations, want the one it makes", n)
	}
}

func TestAllocatedAfterCountsAPoolItsWarmUpFilledOnTheSameP(t *testing.T) {
	SkipAllocBudget(t)
	drainPool()
	if n := AllocatedAfter(cycle, cycle).Mallocs; n != 0 {
		t.Errorf("a pool the warm-up filled counted %d allocations, want none", n)
	}
}

func TestAllocatedAfterLeavesOutTheWarmUpsAllocations(t *testing.T) {
	SkipAllocBudget(t)
	a := AllocatedAfter(func() {
		for range 5 {
			sink = append(sink[:0], new([64]byte))
		}
	}, func() {
		for i := range counted {
			counted[i] = new([64]byte)
		}
	})
	sink, counted = nil, [3]*[64]byte{}
	if a.Mallocs != 3 || a.Bytes != 3*64 {
		t.Errorf("three counted 64-byte allocations after five warm ones counted %d objects and %d bytes, want 3 and %d", a.Mallocs, a.Bytes, 3*64)
	}
}

type (
	marked  interface{ mark() }
	markedA struct{}
	markedB struct{}
	unmarkA struct{}
	unmarkB struct{}
)

func (markedA) mark() {}
func (markedB) mark() {}

var assertedTypes = [...]any{markedA{}, markedB{}, unmarkA{}, unmarkB{}}

func countMarked() (n int) {
	for _, v := range assertedTypes {
		if _, ok := v.(marked); ok {
			n++
		}
	}
	return n
}

func TestSteadyMallocsCountsNothingForAssertionsOnceCached(t *testing.T) {
	SkipAllocBudget(t)
	for range 1 << 10 {
		if n := SteadyMallocs(func() { countMarked() }); n != 0 {
			t.Fatalf("an assertion site over four types counted %d allocations in the steady state, want none", n)
		}
	}
}

func TestSteadyMallocsCountsWhatTheWorkAllocates(t *testing.T) {
	SkipAllocBudget(t)
	if n := SteadyMallocs(func() { sink = append(sink[:0], new([64]byte)) }); n != 1 {
		t.Errorf("one escaping allocation counted %d in the steady state, want 1", n)
	}
	sink = nil
}
