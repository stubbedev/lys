package diff

// intern numbers the strings of a and b, equal ones alike.
func intern(a, b []string) (x, y []int) {
	ids := make(map[string]int, len(a))
	number := func(in []string) []int {
		out := make([]int, len(in))
		for i, s := range in {
			id, ok := ids[s]
			if !ok {
				id = len(ids)
				ids[s] = id
			}
			out[i] = id
		}
		return out
	}
	return number(a), number(b)
}

// leastEffort is how many edits deep the search for the shortest way
// from one sequence to the other always goes. Past it, and past the
// square root of their length, it takes the way that got furthest, so
// texts with little in common cost no more than their length allows.
const leastEffort = 256

// changes is a short list of changes making a into b, by Myers'
// algorithm in linear space.
func changes(a, b []int) []Change {
	effort := leastEffort
	for effort*effort < len(a)+len(b) {
		effort *= 2
	}
	effort = min(effort, (len(a)+len(b)+1)/2+1)
	m := matcher{a: a, b: b, effort: effort, ahead: make([]int, 2*effort+3), back: make([]int, 2*effort+3)}
	m.compare(Span{0, len(a)}, Span{0, len(b)})
	return m.out
}

// matcher compares a with b. ahead and back hold, for each diagonal
// effort+1 from the middle, how far along a the search from the start
// and from the end has got, unreached where it has not.
type matcher struct {
	a, b        []int
	effort      int
	ahead, back []int
	out         []Change
}

const unreached = -1

func (m *matcher) compare(a, b Span) {
	for !a.Empty() && !b.Empty() && m.a[a.From] == m.b[b.From] {
		a.From++
		b.From++
	}
	for !a.Empty() && !b.Empty() && m.a[a.To-1] == m.b[b.To-1] {
		a.To--
		b.To--
	}
	if a.Empty() && b.Empty() {
		return
	}
	if a.Empty() || b.Empty() {
		m.add(Change{Old: a, New: b})
		return
	}
	x, y := m.split(a, b)
	m.compare(Span{a.From, a.From + x}, Span{b.From, b.From + y})
	m.compare(Span{a.From + x, a.To}, Span{b.From + y, b.To})
}

// add records c, joined to the change before it where they touch.
func (m *matcher) add(c Change) {
	if n := len(m.out); n > 0 && m.out[n-1].Old.To == c.Old.From && m.out[n-1].New.To == c.New.From {
		m.out[n-1].Old.To, m.out[n-1].New.To = c.Old.To, c.New.To
		return
	}
	m.out = append(m.out, c)
}

// split is a place on a short way through a and b, neither its start
// nor its end, which differ in their first and in their last element.
func (m *matcher) split(a, b Span) (x, y int) {
	n, h := a.Len(), b.Len()
	delta := n - h
	mid := m.effort + 1
	m.ahead[mid], m.back[mid] = unreached, unreached
	for d := 0; ; d++ {
		if d > 0 {
			m.ahead[mid-d], m.ahead[mid+d] = unreached, unreached
			m.back[mid-d], m.back[mid+d] = unreached, unreached
		}
		for k := -d; k <= d; k += 2 {
			x := reach(m.ahead, mid, k, d, n, h)
			for x != unreached && x < n && x-k < h && m.a[a.From+x] == m.b[b.From+x-k] {
				x++
			}
			m.ahead[mid+k] = x
			if o := delta - k; delta%2 != 0 && -d < o && o < d && meets(x, m.back[mid+o], n) {
				return x, x - k
			}
		}
		for k := -d; k <= d; k += 2 {
			x := reach(m.back, mid, k, d, n, h)
			for x != unreached && x < n && x-k < h && m.a[a.To-1-x] == m.b[b.To-1-x+k] {
				x++
			}
			m.back[mid+k] = x
			if o := delta - k; delta%2 == 0 && -d <= o && o <= d && meets(x, m.ahead[mid+o], n) {
				return n - x, h - x + k
			}
		}
		if d == m.effort {
			return m.furthest(mid, d)
		}
	}
}

// reach is the furthest one edit more gets on diagonal k from what the
// edits before reached in v, unreached where it would leave the n by h
// field.
func reach(v []int, mid, k, d, n, h int) int {
	if d == 0 {
		return 0
	}
	x := unreached
	if k > -d {
		if from := v[mid+k-1]; from != unreached && from < n {
			x = from + 1
		}
	}
	if k < d {
		if from := v[mid+k+1]; from != unreached && from-k <= h {
			x = max(x, from)
		}
	}
	return x
}

// meets reports whether a way x along from the start and one y along
// from the end of n meet.
func meets(x, y, n int) bool { return x != unreached && y != unreached && x+y >= n }

// furthest is the place the search from the start got furthest to.
func (m *matcher) furthest(mid, d int) (x, y int) {
	for k := -d; k <= d; k += 2 {
		if at := m.ahead[mid+k]; at != unreached && at+at-k > x+y {
			x, y = at, at-k
		}
	}
	return x, y
}
