package style

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func viewTexts(views [][]token) []string {
	out := make([]string, len(views))
	for i, v := range views {
		out[i] = tokensText(v)
	}
	return out
}

func TestSplitTopAndComponentsReturnEveryViewPastTheFirstEight(t *testing.T) {
	for _, c := range []struct {
		css        string
		top, comps []string
	}{
		{"a", []string{"a"}, []string{"a"}},
		{"a f(b, c), d", []string{"a f(b, c)", " d"}, []string{"a", "f(b, c)", ",", "d"}},
		{"1 2 3 4 5 6 7 8 9 10", []string{"1 2 3 4 5 6 7 8 9 10"}, []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}},
		{"1,2,3,4,5,6,7,8,9,10", []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}, []string{"1", ",", "2", ",", "3", ",", "4", ",", "5", ",", "6", ",", "7", ",", "8", ",", "9", ",", "10"}},
	} {
		ts := tokenize(c.css)
		if got := viewTexts(splitTop(ts, tkComma)); !slices.Equal(got, c.top) {
			t.Errorf("splitTop(%q) = %q, want %q", c.css, got, c.top)
		}
		if got := viewTexts(components(ts)); !slices.Equal(got, c.comps) {
			t.Errorf("components(%q) = %q, want %q", c.css, got, c.comps)
		}
	}
}

func TestSplittingAValueOfUpToEightPartsAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	few, many := tokenize("1px solid calc(2 * 3px), red"), tokenize("1 2 3 4 5 6 7 8 9")
	n := 0
	if got := testbuild.AllocsPerRun(100, func() { n += len(components(few)) + len(splitTop(few, tkComma)) }); got != 0 {
		t.Errorf("splitting a short value allocated %v times", got)
	}
	if got := testbuild.AllocsPerRun(100, func() { n += len(components(many)) }); got == 0 {
		t.Error("nine components fit the stack views; the case no longer covers the heap growth")
	}
}

func TestSingleValueLonghandsParseWithoutAllocating(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	for _, d := range []string{
		"width: 10px", "margin-top: 4px", "border-top-left-radius: 4px", "border-top-style: solid",
		"z-index: 3", "flex-grow: 2", "row-gap: 4px", "display: flex", "align-items: center",
		"position: absolute", "outline-offset: 2px",
	} {
		name, val, _ := strings.Cut(d, ": ")
		def := propTable[name]
		ts := tokenize(val)
		var v Values
		cx := ctx{rem: parseRem, em: parseRem, weight: 400}
		if !def.parse(ts, &cx, &v) {
			t.Fatalf("%s did not parse", d)
		}
		if got := testbuild.AllocsPerRun(100, func() { def.parse(ts, &cx, &v) }); got != 0 {
			t.Errorf("parsing %s allocated %v times", d, got)
		}
	}
}
