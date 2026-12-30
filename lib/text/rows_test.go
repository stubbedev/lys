package text

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// columns fits rows of so many runes.
func columns(most int) func(start, end int) bool {
	return func(start, end int) bool { return end-start <= most }
}

func TestWrapperBreaksBetweenWords(t *testing.T) {
	for _, tc := range []struct {
		line string
		most int
		rows []string
	}{
		{"", 3, []string{""}},
		{"one", 3, []string{"one"}},
		{"one two", 6, []string{"one ", "two"}},
		{"one two   ", 7, []string{"one two   "}},
		{"a/b/c d", 4, []string{"a/b/", "c d"}},
		{"no\u00a0break here", 8, []string{"no\u00a0break ", "here"}},
		{"日本語", 2, []string{"日本", "語"}},
		{"a longest b", 4, []string{"a ", "long", "est ", "b"}},
		{"abc", 0, []string{"a", "b", "c"}},
		{"👍🏽👍🏽", 3, []string{"👍🏽", "👍🏽"}},
		{"👍🏽👍🏽", 1, []string{"👍🏽", "👍🏽"}},
	} {
		line := []rune(tc.line)
		var w Wrapper
		var rows []string
		from := 0
		for _, at := range append(w.AppendBreaks(nil, line, columns(tc.most)), len(line)) {
			rows = append(rows, string(line[from:at]))
			from = at
		}
		if !slices.Equal(rows, tc.rows) {
			t.Errorf("%q in %d is %q, want %q", tc.line, tc.most, rows, tc.rows)
		}
	}
}

func TestWrapperKeepsWhatIsThere(t *testing.T) {
	var w Wrapper
	if got := w.AppendBreaks([]int{7}, []rune("one two"), columns(4)); !slices.Equal(got, []int{7, 4}) {
		t.Errorf("the breaks are %v, want 4 after the 7", got)
	}
}

func TestRowFillLeavesAWordWhole(t *testing.T) {
	line := []rune("a longest b")
	var fill RowFill
	for _, end := range []int{2, 10, 11} {
		fill.Step(line, end, columns(4))
	}
	if !slices.Equal(fill.Breaks, []int{2, 10}) {
		t.Errorf("the breaks are %v, want 2 and 10", fill.Breaks)
	}
}

func TestWrapperReusesItsStorage(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	var w Wrapper
	line := []rune("the quick brown fox jumps over the lazy dog")
	breaks := w.AppendBreaks(nil, line, columns(10))
	if got := testbuild.AllocsPerRun(20, func() { breaks = w.AppendBreaks(breaks[:0], line, columns(10)) }); got != 0 {
		t.Errorf("a line takes %v allocations", got)
	}
}
