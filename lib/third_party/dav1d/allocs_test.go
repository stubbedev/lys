package dav1d

import (
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// TestNoAllocationPerBlock pins that decoding allocates per frame, a
// handful of headers and the output, never per block, row or tile: a
// stream decoded again on the same decoder reuses every buffer.
func TestNoAllocationPerBlock(t *testing.T) {
	if !testbuild.AllocBudgetsHold {
		t.Skip("lysdebug, -race and -cover allocate on their own")
	}
	const perFrame = 8
	for _, name := range []string{"inter8.obu", "comp8.obu", "tiles8.obu", "superres8.obu", "intra12_444.obu"} {
		units := temporalUnits(t, readTestdata(t, name))
		d := NewDecoder(Settings{Threads: 1})
		run := func() {
			for _, tu := range units {
				p, err := d.Decode(tu)
				for ; p != nil && err == nil; p, err = d.Next() {
					p.Release()
				}
				if err != nil {
					t.Fatal(err)
				}
			}
		}
		run()
		if got := testbuild.AllocsPerRun(3, run); got > float64(perFrame*len(units)) {
			t.Errorf("%s: %v allocations for %d frames, want at most %d a frame", name, got, len(units), perFrame)
		}
	}
}
