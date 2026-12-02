package document

// heights are the rows' heights in a Fenwick tree: a row's top, the row
// at an offset and a height's change each cost a walk of the tree's
// depth, never one of the rows.
type heights struct {
	vals []int
	tree []int
}

// reset holds vals, the rows' heights, in O(rows), reusing the tree's
// array when it is large enough.
func (h *heights) reset(vals []int) {
	h.vals = vals
	if cap(h.tree) < len(vals)+1 {
		h.tree = make([]int, len(vals)+1)
	} else {
		h.tree = h.tree[:len(vals)+1]
		clear(h.tree)
	}
	for i, v := range vals {
		h.tree[i+1] += v
		if j := (i + 1) + (i+1)&-(i+1); j <= len(vals) {
			h.tree[j] += h.tree[i+1]
		}
	}
}

// len is how many rows the tree holds.
func (h *heights) len() int { return len(h.vals) }

// height is row i's height.
func (h *heights) height(i int) int { return h.vals[i] }

// set makes row i's height v.
func (h *heights) set(i, v int) {
	d := v - h.vals[i]
	if d == 0 {
		return
	}
	h.vals[i] = v
	for j := i + 1; j < len(h.tree); j += j & -j {
		h.tree[j] += d
	}
}

// top is how far row i starts from the first row's top: the heights of
// the rows before it.
func (h *heights) top(i int) int {
	s := 0
	for j := min(i, len(h.vals)); j > 0; j -= j & -j {
		s += h.tree[j]
	}
	return s
}

// total is every row's height.
func (h *heights) total() int { return h.top(len(h.vals)) }

// at is the row standing at offset y: the last row starting at or above
// it, the first row above the first and the last below the last.
func (h *heights) at(y int) int {
	n := len(h.vals)
	if n == 0 {
		return 0
	}
	i, step := 0, 1
	for step*2 <= n {
		step *= 2
	}
	for ; step > 0; step /= 2 {
		if j := i + step; j <= n && h.tree[j] <= y {
			i = j
			y -= h.tree[j]
		}
	}
	return min(i, n-1)
}
