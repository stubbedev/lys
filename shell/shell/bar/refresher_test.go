package bar

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
)

// TestRefresherOrdersAndCoalesces pins the reader every dropdown goes
// through: requests during a read coalesce into one more read, results
// apply in the order their reads started (a read that began before a
// newer one never lands last), requestThen runs after the read that
// starts after it, a closed dropdown applies nothing more, and it reads
// nothing more either.
// Regression: the battery dropdown's write re-read and its follower
// raced, so a stale profile could overwrite the daemon's newer one.
func TestRefresherOrdersAndCoalesces(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	var reads, allowed atomic.Int32
	gates := make(chan chan struct{}, 8)
	var applied []int
	// The reads run one at a time, each held until the test opens its
	// gate, so a read the test does not expect is nothing to wait for:
	// it fails the test at once, with the count it reached.
	read := func(context.Context) int {
		n := int(reads.Add(1))
		if n > int(allowed.Load()) {
			t.Errorf("read %d started: the test expects %d", n, allowed.Load())
			return n
		}
		gate := make(chan struct{})
		gates <- gate
		<-gate
		return n
	}
	r := newRefresher(ctx, ctx.Life(), read, func(n int) { applied = append(applied, n) })
	allow := func(n int32) { allowed.Store(n) }
	appliedSoFar := func() []int { return onHeadlessLoop(ctx.loop, func() []int { return slices.Clone(applied) }) }

	allow(1)
	r.request()
	first := <-gates // read 1 runs
	var thenSaw []int
	r.request()
	r.request()
	r.requestThen(func() { thenSaw = slices.Clone(applied) })
	allow(2)
	close(first)
	second := <-gates // the three requests are one more read
	close(second)
	waitHeadless(t, ctx.loop, "both reads applied", func() bool { return len(applied) == 2 })
	if got := appliedSoFar(); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("applied = %v, want 1 then 2", got)
	}
	if got := reads.Load(); got != 2 {
		t.Errorf("reads = %d, want 2: 3 requests during a read are one more read", got)
	}
	if got := onHeadlessLoop(ctx.loop, func() []int { return thenSaw }); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("then ran after %v, want after the read that started after it", got)
	}

	// Closed: a read in flight applies nothing, and nothing reads at all
	// once the dropdown's life is over.
	allow(3)
	r.request()
	third := <-gates
	ctx.gen.retire()
	close(third)
	awaitWork(t, "the read in flight to end with the dropdown", ctx.gen.waitWork)
	r.request()
	awaitWork(t, "the request after the dropdown closed to cost nothing", ctx.gen.waitWork)
	if got := appliedSoFar(); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("a closed dropdown applied %v, want 1 then 2", got)
	}
	if got := reads.Load(); got != 3 {
		t.Errorf("reads = %d, want 3: a closed dropdown reads nothing more", got)
	}
}
