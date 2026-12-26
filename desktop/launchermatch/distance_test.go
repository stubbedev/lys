package launchermatch

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestSortingByDistanceMeasuresEachTextOnce(t *testing.T) {
	const query, perText = "firefox", 6
	for _, n := range []int{200, 3200} {
		texts := make([]string, n)
		for i := range texts {
			texts[i] = fmt.Sprintf("%0*d firefox and more than fits a stack buffer", 1+i*7919%23, i)
		}
		opts := DefaultOptions()
		opts.Sort, opts.SortMethod = true, SortLevenshtein
		e := NewEngine(opts)
		e.SetTexts(texts, nil)
		e.SetQuery(query)
		var got []uint32
		allocs := testbuild.Allocated(func() { got = e.Matched() }).Mallocs
		if len(got) != n || allocs > uint64(perText*n) {
			t.Errorf("ordering %d of %d texts allocates %d objects, want at most %d", len(got), n, allocs, perText*n)
		}
		for i := 1; i < len(got); i++ {
			a, b := levenshtein(query, texts[got[i-1]]), levenshtein(query, texts[got[i]])
			if a > b {
				t.Fatalf("%q, %d away, comes before %q, %d away", texts[got[i-1]], a, texts[got[i]], b)
			}
		}
	}
}
