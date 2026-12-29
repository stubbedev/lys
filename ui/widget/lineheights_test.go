package widget

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// naiveHeights is a lineHeights without blocks: each line's height, zero
// for one not measured, every answer a sum over them all.
type naiveHeights struct {
	px       []int
	gap      int
	estimate int
}

func (m *naiveHeights) height(i int) int {
	if m.px[i] == 0 {
		return m.estimate
	}
	return m.px[i]
}

func (m *naiveHeights) top(i int) int {
	y := 0
	for j := range i {
		y += m.height(j) + m.gap
	}
	return y
}

func (m *naiveHeights) extent() int { return max(0, m.top(len(m.px))-m.gap) }

// checkHeights compares h with m at every line and around every edge.
func checkHeights(t *testing.T, h *lineHeights, m *naiveHeights, after string) {
	t.Helper()
	if h.n != len(m.px) || h.extent() != m.extent() {
		t.Fatalf("after %s: %d lines %d tall, want %d lines %d tall", after, h.n, h.extent(), len(m.px), m.extent())
	}
	y := 0
	for i := range m.px {
		if got := h.top(i); got != y {
			t.Fatalf("after %s: top(%d) = %d, want %d", after, i, got, y)
		}
		if got := h.height(i); got != m.height(i) {
			t.Fatalf("after %s: height(%d) = %d, want %d", after, i, got, m.height(i))
		}
		end := y + m.height(i) + m.gap
		if first, last := h.at(y), h.at(end-1); first != i || last != i {
			t.Fatalf("after %s: at(%d) = %d and at(%d) = %d, want line %d", after, y, first, end-1, last, i)
		}
		y = end
	}
	if got := h.top(h.n); got != y {
		t.Fatalf("after %s: the line past the last at %d, want %d", after, got, y)
	}
	if got := h.at(y); got != h.n {
		t.Fatalf("after %s: at(%d) = %d past the last line, want %d", after, y, got, h.n)
	}
	if got := h.at(-1); got != 0 {
		t.Fatalf("after %s: at(-1) = %d, want 0", after, got)
	}
}

func TestLineHeights(t *testing.T) {
	for _, tc := range []struct {
		name string
		n    int
		gap  int
		do   func(h *lineHeights)
		want []int
	}{
		{"no line", 0, 5, func(*lineHeights) {}, nil},
		{"none measured", 3, 5, func(*lineHeights) {}, []int{0, 0, 0}},
		{"one measured", 3, 0, func(h *lineHeights) { h.set(1, 40) }, []int{0, 40, 0}},
		{"measured again", 3, 2, func(h *lineHeights) { h.set(1, 40); h.set(1, 7) }, []int{0, 7, 0}},
		{"inserted before the first", 2, 1, func(h *lineHeights) { h.set(0, 40); h.insert(0, 2) }, []int{0, 0, 40, 0}},
		{"inserted between", 2, 1, func(h *lineHeights) { h.set(0, 40); h.set(1, 30); h.insert(1, 1) }, []int{40, 0, 30}},
		{"inserted after the last", 2, 1, func(h *lineHeights) { h.set(1, 40); h.insert(2, 1) }, []int{0, 40, 0}},
		{"inserted into none", 0, 1, func(h *lineHeights) { h.insert(0, 2); h.set(1, 9) }, []int{0, 9}},
		{"removed", 4, 1, func(h *lineHeights) { h.set(0, 40); h.set(1, 30); h.set(3, 20); h.remove(1, 2) }, []int{40, 20}},
		{"removed whole", 3, 1, func(h *lineHeights) { h.set(1, 30); h.remove(0, 3) }, nil},
		{"resized shorter", 3, 1, func(h *lineHeights) { h.set(0, 40); h.set(2, 30); h.resize(2) }, []int{40, 0}},
		{"resized longer", 1, 1, func(h *lineHeights) { h.set(0, 40); h.resize(3) }, []int{40, 0, 0}},
		{"resized the same", 2, 1, func(h *lineHeights) { h.set(0, 40); h.resize(2) }, []int{40, 0}},
		{"forgotten", 3, 1, func(h *lineHeights) { h.set(1, 40); h.forget() }, []int{0, 0, 0}},
		{"gap changed", 2, 1, func(h *lineHeights) { h.set(0, 40); _ = h.top(1); h.setGap(9) }, []int{40, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newLineHeights(20)
			h.setGap(tc.gap)
			h.insert(0, tc.n)
			tc.do(h)
			checkHeights(t, h, &naiveHeights{px: tc.want, gap: h.gap, estimate: 20}, tc.name)
		})
	}
}

func TestLineHeightsSetReportsTheGrowth(t *testing.T) {
	h := newLineHeights(20)
	h.insert(0, 100)
	for _, step := range []struct{ px, grew int }{{35, 15}, {35, 0}, {10, -25}} {
		if got := h.set(70, step.px); got != step.grew {
			t.Errorf("a line measuring %d changed by %d, want %d", step.px, got, step.grew)
		}
	}
}

// A page counts whole lines both ways, as even lines do.
func TestLineHeightsPage(t *testing.T) {
	h, even := newLineHeights(20), &evenLines{rowH: 20, gap: 3}
	h.setGap(3)
	h.resize(200)
	even.resize(200)
	for _, px := range []int{100, 92, 5} {
		for _, dir := range []int{1, -1} {
			if got, want := h.page(100, dir*px), even.page(100, dir*px); got != want {
				t.Errorf("a page of %d px moves %d lines, want the %d of even lines", dir*px, got, want)
			}
		}
	}
	h.set(101, 70)
	if got := h.page(100, 100); got != 2 {
		t.Errorf("a page over a tall line moves %d lines, want 2", got)
	}
}

func TestLineHeightsMatchAPlainSliceOverRandomEdits(t *testing.T) {
	for _, seed := range []uint64{1, 2, 3} {
		rng := rand.New(rand.NewPCG(seed, 1147))
		h, m := newLineHeights(20), &naiveHeights{estimate: 20}
		for range 1500 / testbuild.Sample {
			n := len(m.px)
			op := rng.IntN(20)
			name := "a measure"
			switch {
			case op == 0 || n == 0:
				name = "a large insert"
				i, k := rng.IntN(n+1), 1+rng.IntN(300)
				h.insert(i, k)
				m.px = slices.Insert(m.px, i, make([]int, k)...)
			case op == 1 && n > 300:
				name = "a large removal"
				i := rng.IntN(n)
				k := 1 + rng.IntN(min(n-i, 300))
				h.remove(i, k)
				m.px = slices.Delete(m.px, i, i+k)
			case op < 5:
				name = "an insert"
				i, k := rng.IntN(n+1), 1+rng.IntN(3)
				h.insert(i, k)
				m.px = slices.Insert(m.px, i, make([]int, k)...)
			case op < 8:
				name = "a removal"
				i := rng.IntN(n)
				h.remove(i, 1)
				m.px = slices.Delete(m.px, i, i+1)
			case op == 8:
				name = "a gap"
				m.gap = rng.IntN(5)
				h.setGap(m.gap)
			case op == 9:
				name = "a new estimate"
				h.reestimate()
				m.estimate = h.estimate
			default:
				i, px := rng.IntN(n), 1+rng.IntN(200)
				if got, want := h.set(i, px), px-m.height(i); got != want {
					t.Fatalf("seed %d: line %d measuring %d changed by %d, want %d", seed, i, px, got, want)
				}
				m.px[i] = px
			}
			if rng.IntN(8) > 0 && len(m.px) > 0 {
				i := rng.IntN(len(m.px))
				if y := m.top(i); h.top(i) != y || h.at(y) != i {
					t.Fatalf("seed %d after %s: line %d at %d, line %d at that offset, want it at %d", seed, name, i, h.top(i), h.at(y), y)
				}
				continue
			}
			checkHeights(t, h, m, name)
			for k, b := range h.blocks {
				if b.n <= 0 || b.heights != nil && (len(b.heights) != b.n || b.n > 2*heightBlockLines) {
					t.Fatalf("seed %d after %s: block %d holds %d lines, %d heights", seed, name, k, b.n, len(b.heights))
				}
			}
		}
	}
}

// A list costs heights only where it was scrolled to, whatever its
// length.
func TestLineHeightsHoldOnlyTheBlocksMeasured(t *testing.T) {
	h := newLineHeights(20)
	h.resize(1_000_000)
	for _, i := range []int{0, 500_000, 500_001, 999_999} {
		h.set(i, 30)
	}
	held := 0
	for _, b := range h.blocks {
		held += len(b.heights)
	}
	if held > 3*heightBlockLines || len(h.blocks) > 5 {
		t.Errorf("4 lines measured of a million hold %d heights in %d blocks, want at most three blocks' and the runs between", held, len(h.blocks))
	}
}

func TestLineHeightsEstimateFollowsTheFirstMeasured(t *testing.T) {
	h := newLineHeights(20)
	h.resize(1600)
	if h.reestimate() {
		t.Error("with no line measured the estimate changed")
	}
	want := 20
	for i := range 200 {
		h.set(i, 40+i)
		sum := 0
		for j := range i + 1 {
			sum += 40 + j
		}
		n := i + 1
		if n&(n-1) == 0 && n <= 1600/heightSampleShare {
			want = (sum + n/2) / n
		}
		h.reestimate()
		if h.estimate != want {
			t.Fatalf("with %d lines measured the estimate is %d, want %d", n, h.estimate, want)
		}
	}
	if h.height(1000) != want {
		t.Errorf("a line not measured counts as %d, want the estimate %d", h.height(1000), want)
	}
}
