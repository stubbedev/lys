package feed

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestLatestKeepsOneCallPendingWithTheNewest(t *testing.T) {
	var posted []func()
	var shown []int
	l := NewLatest(func(fn func()) { posted = append(posted, fn) }, func(v int) { shown = append(shown, v) })
	for v := range 100 {
		l.Give(v)
	}
	if len(posted) != 1 {
		t.Fatalf("%d calls waiting on the loop, want 1", len(posted))
	}
	posted[0]()
	if len(shown) != 1 || shown[0] != 99 {
		t.Errorf("shown %v, want the newest alone", shown)
	}
	l.Give(100)
	if len(posted) != 2 {
		t.Fatal("a value after the call ran queued nothing")
	}
	posted[1]()
	if len(shown) != 2 || shown[1] != 100 {
		t.Errorf("shown %v, want 100 after 99", shown)
	}
}

func TestGatherHandsOffFramesWithoutAllocating(t *testing.T) {
	var posted []func()
	var shown, last []float64
	g := NewGather(func(fn func()) { posted = append(posted, fn) }, make([]float64, 3), make([]float64, 3),
		func(b *[]float64, frame []float64) { copy(*b, frame) },
		func(b *[]float64) { shown, last = append(shown, (*b)[0]), *b })
	frame := []float64{1, 2, 3}
	for v := range 10 {
		frame[0] = float64(v)
		g.Give(frame)
	}
	if len(posted) != 1 {
		t.Fatalf("%d calls waiting on the loop for 10 frames, want 1", len(posted))
	}
	posted[0]()
	if !slices.Equal(shown, []float64{9}) || !slices.Equal(last, []float64{9, 2, 3}) {
		t.Fatalf("shown %v ending at %v, want the newest frame once", shown, last)
	}
	posted, shown = posted[:0], shown[:0]
	if allocs := testbuild.AllocsPerRun(100, func() {
		g.Give(frame)
		g.Give(frame)
		fn := posted[0]
		posted = posted[:0]
		fn()
		shown = shown[:0]
	}); allocs != 0 {
		t.Errorf("%.1f allocs per hand-off, want 0", allocs)
	}
}

func TestGatherDeliversABatchInOrderInOnePass(t *testing.T) {
	var posted []func()
	var delivered [][]int
	g := NewGather(func(fn func()) { posted = append(posted, fn) }, []int(nil), []int(nil),
		func(b *[]int, v int) { *b = append(*b, v) },
		func(b *[]int) {
			delivered = append(delivered, append([]int(nil), *b...))
			*b = (*b)[:0]
		})
	for v := range 5 {
		g.Give(v)
	}
	if len(posted) != 1 {
		t.Fatalf("%d calls waiting on the loop for one batch, want 1", len(posted))
	}
	posted[0]()
	if len(delivered) != 1 || !slices.Equal(delivered[0], []int{0, 1, 2, 3, 4}) {
		t.Fatalf("delivered %v, want 0..4 in one pass", delivered)
	}
	g.Give(5)
	if len(posted) != 2 {
		t.Fatal("an event after the pass queued nothing")
	}
	posted[1]()
	if len(delivered) != 2 || !slices.Equal(delivered[1], []int{5}) {
		t.Errorf("delivered %v, want the late event alone in the next pass", delivered)
	}
}
