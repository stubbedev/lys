package windowtest

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/widget"
)

// Load is the work that a window has with something done in it, until it is at
// rest again.
type Load struct {
	// Allocs and Bytes are what the window, and what it has run beside its
	// loop, allocate.
	Allocs, Bytes uint64
	// Painted are the pixels drawn, and Asked the requests to a service.
	Painted, Asked int
}

func (l Load) String() string {
	return fmt.Sprintf("%d allocations of %d bytes, %d pixels, %d requests", l.Allocs, l.Bytes, l.Painted, l.Asked)
}

// within reports whether l is no more than most in anything.
func (l Load) within(most Load) bool {
	return l.Allocs <= most.Allocs && l.Bytes <= most.Bytes && l.Painted <= most.Painted && l.Asked <= most.Asked
}

// Meter reads the load of what is done in a window.
type Meter struct {
	Frames *treetest.Frames
	// Do runs something on the loop and waits until nothing is on its way.
	Do func(fn func())
	// Asked is how many requests there were so far.
	Asked func() int
}

// Meter reads the load of what is done in the window of root.
func (h *Host) Meter(root widget.Widget, width, height int) *Meter {
	h.t.Helper()
	return &Meter{Frames: h.Frames(root, width, height).d, Do: h.Do, Asked: func() int { return int(h.spawned.Load()) }}
}

// Step is something done in a window, and the most that it may take.
type Step struct {
	Name string
	// Do is done stepRuns times in each round, and i counts on from round to
	// round, from 0. What it does for one i may be more work than for another,
	// but not than for one that is stepRuns away.
	Do func(i int)
	// Within is the most for the i with the most work.
	Within Load
}

// stepRuns is how often a step is done in a round.
const stepRuns = 6

// Typed is word as far as run i of a step has typed it.
func Typed(word string, i int) string { return word[:i%stepRuns%len(word)+1] }

const (
	// rounds is how often all runs of a step are done: what something else adds
	// to one, or doing it for the first time, is not in the least of them.
	rounds = 3
	// stepFrames is how many frames a window draws after each.
	stepFrames = 8
	// restAllocs and restBytes are the most that a window at rest allocates in
	// stepFrames, and restTries how many times as many frames it has to come to
	// rest in.
	restAllocs = 100
	restBytes  = 16 << 10
	restTries  = 100
)

// Hold does steps one after the other, and fails for one that takes more than
// it may.
func (m *Meter) Hold(t *testing.T, steps ...Step) {
	t.Helper()
	testbuild.SkipAllocBudget(t)
	for _, s := range steps {
		m.settle(t)
		runs := make([][]Load, stepRuns)
		for round := range rounds {
			for i := range runs {
				runs[i] = append(runs[i], m.of(t, func() { m.Do(func() { s.Do(round*stepRuns + i) }) }))
			}
		}
		if is := costliest(runs); !is.within(s.Within) {
			t.Errorf("%s takes %s, want no more than %s", s.Name, is, s.Within)
		}
	}
}

// HoldOpening fails for a window that open makes, which takes more than within
// until it is drawn and at rest. shut closes it.
func (m *Meter) HoldOpening(t *testing.T, width, height int, open func() (root widget.Widget, shut func()), within Load) {
	t.Helper()
	testbuild.SkipAllocBudget(t)
	m.settle(t)
	loads := make([]Load, rounds)
	for i := range loads {
		one := Meter{Frames: treetest.NewFrames(treetest.DrawRaster), Do: m.Do, Asked: m.Asked}
		var shut func()
		loads[i] = one.of(t, func() {
			var root widget.Widget
			m.Do(func() { root, shut = open() })
			m.Do(func() {
				one.Frames.Start(t, root, width, height, render.FractionalDenom, render.Color(0xff000000))
			})
		})
		m.Do(shut)
	}
	if is := least(loads); !is.within(within) {
		t.Errorf("opening the window takes %s, want no more than %s", is, within)
	}
}

// settle draws frames until the window is at rest: nothing in it is drawn, and
// nothing asked for.
func (m *Meter) settle(t *testing.T) {
	t.Helper()
	var last Load
	for range restTries {
		if last = m.of(t, func() {}); last.within(Load{Allocs: restAllocs, Bytes: restBytes}) {
			return
		}
	}
	t.Fatalf("the window does not come to rest: %d frames take %s", stepFrames, last)
}

// of is the load of do and of the frames after it.
func (m *Meter) of(t *testing.T, do func()) Load {
	t.Helper()
	frames := make([]treetest.FrameStat, stepFrames)
	draw := make([]func(), stepFrames)
	for i := range frames {
		draw[i] = func() { frames[i] = m.Frames.Frame(t) }
	}
	asked := m.Asked()
	all := testbuild.AllocatedByAll(func() {
		do()
		for _, fn := range draw {
			m.Do(fn)
		}
	})
	l := Load{Allocs: all.Mallocs, Bytes: all.Bytes, Asked: m.Asked() - asked}
	for _, f := range frames {
		l.Painted += f.Painted
	}
	return l
}

// costliest is the most of each thing that any of runs takes, by the least of
// its rounds.
func costliest(runs [][]Load) Load {
	var most Load
	for _, loads := range runs {
		l := least(loads)
		most = Load{
			Allocs: max(most.Allocs, l.Allocs), Bytes: max(most.Bytes, l.Bytes),
			Painted: max(most.Painted, l.Painted), Asked: max(most.Asked, l.Asked),
		}
	}
	return most
}

// least is the least of each thing by itself.
func least(loads []Load) Load {
	low := loads[0]
	for _, l := range loads[1:] {
		low = Load{
			Allocs: min(low.Allocs, l.Allocs), Bytes: min(low.Bytes, l.Bytes),
			Painted: min(low.Painted, l.Painted), Asked: min(low.Asked, l.Asked),
		}
	}
	return low
}
