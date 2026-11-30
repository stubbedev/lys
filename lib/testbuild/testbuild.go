// Package testbuild reports how the test binary was built.
package testbuild

import (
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
func Allocated(f func()) Allocation {
	measuring.Lock()
	defer measuring.Unlock()
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	runtime.Gosched()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return Allocation{Mallocs: after.Mallocs - before.Mallocs, Bytes: after.TotalAlloc - before.TotalAlloc}
}

// Mallocs is how many heap objects f allocates, as Allocated counts them.
func Mallocs(f func()) uint64 { return Allocated(f).Mallocs }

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
