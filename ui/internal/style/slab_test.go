package style

import (
	"slices"
	"testing"
)

func TestSlabValuesAreIndependent(t *testing.T) {
	var s slab[string]
	a, b := s.clone([]string{"a"}), s.clone([]string{"b"})
	a = append(a, "grown")
	if b[0] != "b" || a[0] != "a" {
		t.Errorf("a growing slice overwrote its neighbour: a %v b %v", a, b)
	}
	if got := s.clone(nil); got != nil {
		t.Errorf("an empty clone = %v, want nil", got)
	}
	x, y := s.new(), s.new()
	*x, *y = "x", "y"
	if *x != "x" || x == y {
		t.Errorf("two new values share storage: %q %q", *x, *y)
	}
}

func TestAStackKeepsTheOuterListAcrossANestedOne(t *testing.T) {
	var s stack[string]
	outer := s.mark()
	s.push("a")
	inner := s.mark()
	s.push("x")
	s.push("y")
	nested := s.take(inner)
	s.push("b")
	failed := s.mark()
	s.push("dropped")
	s.drop(failed)
	s.push("c")
	if got := s.take(outer); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("outer list = %v, want [a b c]", got)
	}
	if !slices.Equal(nested, []string{"x", "y"}) {
		t.Errorf("nested list = %v, want [x y]", nested)
	}
	if s.mark() != 0 {
		t.Errorf("the stack holds %d values after every list was taken", s.mark())
	}
}

func TestSelectorListsNestedInASelectorLeaveItWhole(t *testing.T) {
	sheet := Parse(`.x.w:is(.p .q, 1bad, .r) > .y { color: red; }
.k:not(.a, 1bad) { color: red; }
.m:is(.n, .o):nth-child(2 of .s, .t) ~ .u.v { color: red; }`)
	if len(sheet.rules) != 2 {
		t.Fatalf("%d rules, want 2: a strict :not() list with an invalid member drops its rule", len(sheet.rules))
	}
	first := sheet.rules[0].sel
	if len(first.parts) != 2 || string(first.combs) != ">" {
		t.Fatalf("first selector has %d parts and combinators %q, want 2 and \">\"", len(first.parts), first.combs)
	}
	if got := first.parts[0].classes; !slices.Equal(got, []string{"x", "w"}) {
		t.Errorf("first compound classes = %v, want [x w]", got)
	}
	is := first.parts[0].isLists[0].sels
	if len(is) != 2 || len(is[0].parts) != 2 || is[0].parts[1].classes[0] != "q" || is[1].parts[0].classes[0] != "r" {
		t.Errorf(":is() kept %d members, want .p .q and .r with the invalid one dropped", len(is))
	}
	if got := first.parts[1].classes; !slices.Equal(got, []string{"y"}) {
		t.Errorf("subject classes = %v, want [y]", got)
	}
	last := sheet.rules[1].sel
	if len(last.parts) != 2 || string(last.combs) != "~" {
		t.Fatalf("last selector has %d parts and combinators %q, want 2 and \"~\"", len(last.parts), last.combs)
	}
	if got := last.parts[1].classes; !slices.Equal(got, []string{"u", "v"}) {
		t.Errorf("last subject classes = %v, want [u v]", got)
	}
	if of := last.parts[0].nths[0].of; len(of) != 2 || of[1].parts[0].classes[0] != "t" {
		t.Errorf(":nth-child(of) kept %d selectors, want .s and .t", len(of))
	}
	for _, r := range sheet.rules {
		for i := range r.sel.parts {
			if c := r.sel.parts[i].classes; cap(c) != len(c) {
				t.Errorf("classes %v have capacity %d past their %d", c, cap(c), len(c))
			}
		}
	}
}

func TestRulesAreMadeRoomForOnce(t *testing.T) {
	for css, want := range map[string]int{
		"":                                  0,
		"a { color: red; }":                 1,
		"a, b > c, d:hover { color: red; }": 3,
		"a { margin: 0; transition: x, y; } b { color: red; }": 2,
		"a { &:hover, &:focus { color: red; } }":               3,
		"/* a, b { } */ a { color: red; }":                     1,
	} {
		s := parseSheet(css, "", nil, nil)
		if got := mostRules(css); got != want || len(s.rules) > got {
			t.Errorf("%q has %d rules, and room for %d, want %d", css, len(s.rules), got, want)
		}
	}
}
