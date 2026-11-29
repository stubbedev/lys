package style

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func TestAVarValueParsesOncePerSubstitution(t *testing.T) {
	s := parseOne(t, `
		.a { --c: #102030; --t: 120ms; }
		.b { --c: #405060; --t: 300ms; }
		label { background: var(--c); transition: opacity var(--t) ease; }
	`)
	first, second := el("window", "a").add("label"), el("window", "b").add("label")
	layers := []Layer{{Sheet: s, Priority: PriorityApplication}}
	var sc Scratch
	var pv, v Values
	Compute(layers, first.parent, nil, nil, Env{Rem: 16}, &sc, &pv)
	Compute(layers, first, &pv, nil, Env{Rem: 16}, &sc, &v)
	allocs := testing.AllocsPerRun(20, func() {
		Compute(layers, first, &pv, nil, Env{Rem: 16}, &sc, &v)
	})
	if allocs != 0 {
		t.Errorf("recomputing a var() background and transition allocates %v times, want their parses kept", allocs)
	}
	for range 2 {
		a, b := computeTree(s, first), computeTree(s, second)
		if a.Background != render.RGB(0x10, 0x20, 0x30) || b.Background != render.RGB(0x40, 0x50, 0x60) {
			t.Fatalf("backgrounds %08x and %08x, want each its own variable's", uint32(a.Background), uint32(b.Background))
		}
		if !transitionFor(a, PropOpacity, 0.12) || !transitionFor(b, PropOpacity, 0.3) {
			t.Fatalf("transitions %+v and %+v, want 120ms and 300ms", a.Transition, b.Transition)
		}
	}
}

func TestAVarValueReadingTheNodeParsesPerNode(t *testing.T) {
	s := parseOne(t, `
		:root { --w: 2em; --r: 2rem; }
		.big { font-size: 20px; }
		label { padding-top: var(--w); padding-left: var(--r); }
	`)
	root := el("window")
	plain, big := root.add("label"), root.add("label", "big")
	for range 2 {
		if v := computeTree(s, plain); v.Padding.Top != 32 {
			t.Errorf("2em at 16px is %d, want 32", v.Padding.Top)
		}
		if v := computeTree(s, big); v.Padding.Top != 40 {
			t.Errorf("2em at 20px is %d, want 40", v.Padding.Top)
		}
	}
	layers := []Layer{{Sheet: s, Priority: PriorityApplication}}
	for _, rem := range []float64{16, 10, 16} {
		var sc Scratch
		var rv, v Values
		Compute(layers, root, nil, nil, Env{Rem: rem}, &sc, &rv)
		Compute(layers, plain, &rv, nil, Env{Rem: rem}, &sc, &v)
		if want := int(2 * rem); v.Padding.Left != want {
			t.Errorf("2rem at a %vpx rem is %d, want %d", rem, v.Padding.Left, want)
		}
	}
}

func TestRevalidateTellsPositionsApart(t *testing.T) {
	s := parseOne(t, `
		.row { padding: 1px; }
		.row:first-child { margin-top: 2px; }
		.row:nth-child(even) .name { color: #ff0000; }
		.list > .row { opacity: 0.5; }
	`)
	layers := []Layer{{Sheet: s, Priority: PriorityApplication}}
	list := el("box", "list")
	var rows []*node
	for range 4 {
		rows = append(rows, list.add("box", "row"))
	}
	var names []*node
	for _, r := range rows {
		names = append(names, r.add("label", "name"))
	}
	var sc Scratch
	rv := func(n *node) Revalidation {
		got, ok := sc.Revalidate(layers, n)
		if !ok {
			t.Fatal("four rules overflowed a Revalidation")
		}
		return got
	}
	if rv(rows[0]) == rv(rows[1]) {
		t.Error("the first row revalidates like the second")
	}
	if rv(rows[1]) != rv(rows[2]) {
		t.Error("two middle rows revalidate apart, though no rule reads what tells them apart")
	}
	if rv(names[0]) == rv(names[1]) || rv(names[1]) == rv(names[2]) || rv(names[1]) != rv(names[3]) {
		t.Error("names under rows of another parity revalidate alike")
	}
	if got := rv(list); got != (Revalidation{}) {
		t.Errorf("a node no revalidated rule files under has bits %+v", got)
	}
}

func TestRevalidateRefusesWhatItCannotHold(t *testing.T) {
	s := parseOne(t, `@scope (.row:first-child) { .name { color: #ff0000; } }`)
	n := el("box", "row").add("label", "name")
	var sc Scratch
	if _, ok := sc.Revalidate([]Layer{{Sheet: s}}, n); ok {
		t.Error("a rule whose @scope root reads a position revalidated, though the bits do not carry its proximity")
	}
	css := strings.Repeat(".name:first-child { color: #ff0000; }\n", maxRevalidation+1)
	if _, ok := sc.Revalidate([]Layer{{Sheet: parseOne(t, css)}}, n); ok {
		t.Errorf("%d revalidated rules fit a Revalidation of %d", maxRevalidation+1, maxRevalidation)
	}
}

func TestACustomPropertyReadingAVariableSubstitutesOncePerValue(t *testing.T) {
	s := parseOne(t, `
		window { --base: #102030; --ring: var(--base); --pad: calc(var(--gap, 2px) * 2); }
		label { color: var(--ring); padding: var(--pad); }
	`)
	layers := []Layer{{Sheet: s, Priority: PriorityApplication}}
	root := el("window")
	lbl := root.add("label")
	var sc Scratch
	var rv, v Values
	Compute(layers, root, nil, nil, Env{Rem: 16}, &sc, &rv)
	Compute(layers, lbl, &rv, nil, Env{Rem: 16}, &sc, &v)
	if v.Color != render.RGB(0x10, 0x20, 0x30) || v.Padding.Top != 4 {
		t.Fatalf("color %08x padding %v, want the base color and 4px", uint32(v.Color), v.Padding)
	}
	ring, _ := rv.Vars.lookup("--ring")
	again := testing.AllocsPerRun(20, func() {
		Compute(layers, root, nil, nil, Env{Rem: 16}, &sc, &rv)
	})
	if got, _ := rv.Vars.lookup("--ring"); &got[0] != &ring[0] {
		t.Error("recomputing the root substituted --ring into a new slice, want the kept one")
	}
	if again > 5 {
		t.Errorf("recomputing custom properties that read variables allocates %v times, want only the environment's own", again)
	}
}
