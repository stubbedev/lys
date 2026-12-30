package windowtest

import (
	"fmt"
	"slices"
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
	// Do is done stepRuns times, the first with 0.
	Do     func(i int)
	Within Load
}

const (
	// stepRuns is how often a step is done, for a run that something else
	// falls in not to count.
	stepRuns = 5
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
		loads := make([]Load, stepRuns)
		for i := range loads {
			loads[i] = m.of(t, func() { m.Do(func() { s.Do(i) }) })
		}
		if is := median(loads); !is.within(s.Within) {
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
	loads := make([]Load, stepRuns)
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
	if is := median(loads); !is.within(within) {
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

// median is that of each thing by itself.
func median(loads []Load) Load {
	return Load{
		Allocs:  middle(loads, func(l Load) uint64 { return l.Allocs }),
		Bytes:   middle(loads, func(l Load) uint64 { return l.Bytes }),
		Painted: middle(loads, func(l Load) int { return l.Painted }),
		Asked:   middle(loads, func(l Load) int { return l.Asked }),
	}
}

func middle[T int | uint64](loads []Load, of func(Load) T) T {
	all := make([]T, len(loads))
	for i, l := range loads {
		all[i] = of(l)
	}
	slices.Sort(all)
	return all[len(all)/2]
}
