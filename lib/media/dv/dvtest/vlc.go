package dvtest

import "github.com/stubbedev/lys/lib/intconv"

type symbol struct{ run, amp int }

// codeLengths lists BT.1618-1 Table 25's codewords but its escapes, in
// its order, by Table 24's lengths without the sign bit; the codes are
// canonical, each the one after the last, lengthened.
var codeLengths = []struct {
	bits    int
	symbols []symbol
}{
	{2, []symbol{{0, 1}}},
	{3, []symbol{{0, 2}}},
	{4, []symbol{endOfBlock, {1, 1}, {0, 3}, {0, 4}}},
	{5, []symbol{{2, 1}, {1, 2}, {0, 5}, {0, 6}}},
	{6, []symbol{{3, 1}, {4, 1}, {0, 7}, {0, 8}}},
	{7, []symbol{{5, 1}, {6, 1}, {2, 2}, {1, 3}, {1, 4}, {0, 9}, {0, 10}, {0, 11}}},
	{8, []symbol{{7, 1}, {8, 1}, {9, 1}, {10, 1}, {3, 2}, {4, 2}, {2, 3}, {1, 5}, {1, 6}, {1, 7}, {0, 12}, {0, 13}, {0, 14}, {0, 15}, {0, 16}, {0, 17}}},
	{9, []symbol{{11, 1}, {12, 1}, {13, 1}, {14, 1}, {5, 2}, {6, 2}, {3, 3}, {4, 3}, {2, 4}, {2, 5}, {1, 8}, {0, 18}, {0, 19}, {0, 20}, {0, 21}, {0, 22}}},
	{10, []symbol{{5, 3}, {3, 4}, {3, 5}, {2, 6}, {1, 9}, {1, 10}, {1, 11}}},
	{11, []symbol{{0, 0}, {1, 0}, {6, 3}, {4, 4}, {3, 6}, {1, 12}, {1, 13}, {1, 14}}},
	{12, []symbol{{2, 0}, {3, 0}, {4, 0}, {5, 0}, {7, 2}, {8, 2}, {9, 2}, {10, 2}, {7, 3}, {8, 3}, {4, 5}, {3, 7}, {2, 7}, {2, 8}, {2, 9}, {2, 10}, {2, 11}, {1, 15}, {1, 16}, {1, 17}}},
}

var endOfBlock = symbol{-1, -1}

type code struct{ value, bits int }

var codes = func() map[symbol]code {
	m := map[symbol]code{}
	value, last := 0, 0
	for _, group := range codeLengths {
		value <<= group.bits - last
		last = group.bits
		for _, s := range group.symbols {
			m[s] = code{value, group.bits}
			value++
		}
	}
	return m
}()

var eob = func() []byte {
	var w bitWriter
	c := codes[endOfBlock]
	w.put(intconv.Must[uint32](c.value), c.bits)
	return w.bits
}()

const (
	runEscape     = 0b1111110
	ampEscape     = 0b1111111
	minEscapedRun = 6
	minEscapedAmp = 23
)

type bitWriter struct{ bits []byte }

func (w *bitWriter) put(v uint32, n int) {
	for i := n - 1; i >= 0; i-- {
		w.bits = append(w.bits, byte(v>>uint(i)&1))
	}
}

func (w *bitWriter) zeros(run int) {
	if run >= minEscapedRun {
		w.put(runEscape, 7)
		w.put(intconv.Must[uint32](run), 6)
		return
	}
	c := codes[symbol{run, 0}]
	w.put(intconv.Must[uint32](c.value), c.bits)
}

// symbol codes run zeros and then a coefficient of amp, as one codeword
// or as (run-1, 0) and (0, amp) when Table 25 has none for the pair.
func (w *bitWriter) symbol(run, amp int, negative bool) {
	c, ok := codes[symbol{run, amp}]
	if !ok {
		if run > 0 {
			w.zeros(run - 1)
		}
		if amp >= minEscapedAmp {
			w.put(ampEscape, 7)
			w.put(intconv.Must[uint32](amp), 8)
			w.sign(negative)
			return
		}
		c = codes[symbol{0, amp}]
	}
	w.put(intconv.Must[uint32](c.value), c.bits)
	w.sign(negative)
}

func (w *bitWriter) sign(negative bool) {
	if negative {
		w.bits = append(w.bits, 1)
		return
	}
	w.bits = append(w.bits, 0)
}
