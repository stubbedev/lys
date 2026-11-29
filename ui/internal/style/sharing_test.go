package style

import (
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
