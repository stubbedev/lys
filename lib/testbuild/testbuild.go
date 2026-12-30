// Package testbuild reports how the test binary was built.
package testbuild

import (
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/debug"
)

// AllocBudgetsHold reports a build whose instrumentation does not allocate:
// neither lysdebug, whose traces allocate, nor -race.
const AllocBudgetsHold = !debug.Enabled && !Race

// SkipAllocBudget skips an allocation budget in a build whose instrumentation allocates.
func SkipAllocBudget(t testing.TB) {
	t.Helper()
	if !AllocBudgetsHold {
		t.Skip("allocation budgets hold for the default build, not lysdebug or -race, whose instrumentation allocates")
	}
}

// Allocation is what a measured function allocated on the heap.
type Allocation struct {
	// Mallocs is the number of heap objects allocated.
	Mallocs uint64
	// Bytes is the number of bytes those objects took.
	Bytes uint64
}

var measuring sync.Mutex

// Allocated is what f allocates, counted on one P after the goroutines
// already waiting for it ran, so no other goroutine allocates meanwhile.
// Measurements take turns, so each restores the GOMAXPROCS it found.
func Allocated(f func()) Allocation { return AllocatedAfter(func() {}, f) }

// AllocatedAfter is what f allocates, as Allocated counts it, once warm
// has run uncounted on the same P. A measurement runs on the P that
// GOMAXPROCS(1) leaves, whose per-P caches, sync.Pool private slots and
// the runtime's sudog, goroutine and defer caches, start cold when the
// work warmed up on another P: warm is the steady state's first round,
// run where the counted rounds run.
func AllocatedAfter(warm, f func()) Allocation {
	measuring.Lock()
	defer measuring.Unlock()
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	warm()
	runtime.Gosched()
	return AllocatedByAll(f)
}

// AllocatedByAll is what all goroutines allocate while f runs, on as many Ps
// as there are: for work that f hands to others and waits for, and that
// measures parts of itself with Allocated.
func AllocatedByAll(f func()) Allocation {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return Allocation{Mallocs: after.Mallocs - before.Mallocs, Bytes: after.TotalAlloc - before.TotalAlloc}
}

// makings is how often Held makes its value.
const makings = 4

// Held is what the value make returns keeps alive on the heap, counted
// after collecting everything unreachable. It is the least of several
// makings: a thread that the runtime starts meanwhile stays on the heap and
// counts in the one it falls in, as does what the first sets up for good.
func Held[T any](make func() T) Allocation {
	measuring.Lock()
	defer measuring.Unlock()
	least := Allocation{Mallocs: math.MaxUint64, Bytes: math.MaxUint64}
	for range makings {
		before := live()
		v := make()
		after := live()
		runtime.KeepAlive(v)
		least.Mallocs = min(least.Mallocs, after.HeapObjects-before.HeapObjects)
		least.Bytes = min(least.Bytes, after.HeapAlloc-before.HeapAlloc)
	}
	return least
}

func live() (stats runtime.MemStats) {
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&stats)
	return stats
}

// Mallocs is how many heap objects f allocates, as Allocated counts them.
func Mallocs(f func()) uint64 { return Allocated(f).Mallocs }

// LiveHeap is the bytes of the heap still reachable, after full
// collections: two, for a sync.Pool lets go of its objects at the second.
func LiveHeap() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// AllocsPerRun is the mean number of heap objects a run of f allocates over
// runs runs, rounded down as testing.AllocsPerRun rounds it, after one run
// that is not counted. Unlike testing's, it leaves out what the goroutines
// already waiting allocate, as Allocated does.
func AllocsPerRun(runs int, f func()) float64 {
	return float64(AllocatedAfter(f, func() {
		for range runs {
			f()
		}
	}).Mallocs / uint64(runs)) //nolint:gosec // a count of runs is positive
}

const steadyRounds = 1 << 16

// SteadyMallocs is how many heap objects f allocates once the runtime's
// per-site interface assertion caches, which fill on a random one in
// about a thousand misses, hold every type f asserts: AllocatedAfter
// after steadyRounds uncounted runs of f, for cheap, repeatable work.
func SteadyMallocs(f func()) uint64 {
	return AllocatedAfter(func() {
		for range steadyRounds {
			f()
		}
	}, f).Mallocs
}

// GoroutineID is the calling goroutine's id, parsed from its stack header.
func GoroutineID() uint64 {
	buf := make([]byte, 64)
	n := runtime.Stack(buf, false)
	id, _, _ := strings.Cut(strings.TrimPrefix(string(buf[:n]), "goroutine "), " ")
	v, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		panic(err)
	}
	return v
}
