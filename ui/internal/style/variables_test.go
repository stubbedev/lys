package style

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func TestVariablesChangedTellsAValueChangeFromAStructureChange(t *testing.T) {
	base := parseOne(t, `@define-color accent_color #3584e4; :root { --accent: #3584e4; --pad: 4px; } label { color: var(--accent); }`)
	for _, c := range []struct {
		name, css string
		ok        bool
		changed   []string
	}{
		{"same", `@define-color accent_color #3584e4; :root { --accent: #3584e4; --pad: 4px; } label { color: var(--accent); }`, true, nil},
		{"a custom value", `@define-color accent_color #3584e4; :root { --accent: rgb(255, 136, 0); --pad: 4px; } label { color: var(--accent); }`, true, []string{"--accent"}},
		{"a define", `@define-color accent_color #ff8800; :root { --accent: #3584e4; --pad: 4px; } label { color: var(--accent); }`, true, []string{"--accent_color"}},
		{"a property value", `@define-color accent_color #3584e4; :root { --accent: #3584e4; --pad: 4px; } label { color: red; }`, false, nil},
		{"a selector", `@define-color accent_color #3584e4; :root { --accent: #3584e4; --pad: 4px; } button { color: var(--accent); }`, false, nil},
		{"a variable more", `@define-color accent_color #3584e4; :root { --accent: #3584e4; --pad: 4px; --gap: 2px; } label { color: var(--accent); }`, false, nil},
	} {
		changed, ok := VariablesChanged(base, parseOne(t, c.css))
		if ok != c.ok || len(changed) != len(c.changed) || ok && len(changed) > 0 && changed[0] != c.changed[0] {
			t.Errorf("%s: changed %v ok %v, want %v %v", c.name, changed, ok, c.changed, c.ok)
		}
	}
}

func TestVariablesReadingFollowsTheValuesThatReadAChangedOne(t *testing.T) {
	s := parseOne(t, `:root { --accent: #3584e4; --ring: var(--accent); --halo: var(--ring); --pad: 4px; }`)
	b := VariablesReading([]Layer{{Sheet: s}}, []string{"--accent"})
	for _, name := range []string{"--accent", "--ring", "--halo"} {
		if !b.Reads(varBit(name)) {
			t.Errorf("a change of --accent leaves %s out", name)
		}
	}
	if b == AllVars {
		t.Error("the bloom of three names is every name")
	}
}

func TestAComputeReportsTheVariablesItRead(t *testing.T) {
	s := parseOne(t, `:root { --accent: #3584e4; } .reads { color: var(--accent); } .plain { color: #ff0000; }`)
	layers := []Layer{{Sheet: s, Priority: PriorityApplication}}
	root := el("window")
	reads, plain := root.add("label", "reads"), root.add("label", "plain")
	var sc Scratch
	var rv, v Values
	Compute(layers, root, nil, nil, Env{Rem: 16}, &sc, &rv)
	if !sc.VarReads().Reads(varBit("--accent")) {
		t.Error("the node declaring --accent does not report it")
	}
	Compute(layers, reads, &rv, nil, Env{Rem: 16}, &sc, &v)
	if !sc.VarReads().Reads(varBit("--accent")) {
		t.Error("a node reading --accent does not report it")
	}
	Compute(layers, plain, &rv, nil, Env{Rem: 16}, &sc, &v)
	if sc.VarReads() != 0 {
		t.Errorf("a node reading no variable reports %b", sc.VarReads())
	}
}

func TestRefreshedVariablesReachTheEnvironmentsInheritingThem(t *testing.T) {
	before := parseOne(t, `window { --accent: #3584e4; } box { padding: 1px; } label { color: var(--accent); }`)
	after := parseOne(t, `window { --accent: #ff8800; } box { padding: 1px; } label { color: var(--accent); }`)
	root := el("window")
	mid := root.add("box")
	lbl := mid.add("label")
	var sc Scratch
	var rv, mv, lv Values
	Compute([]Layer{{Sheet: before}}, root, nil, nil, Env{}, &sc, &rv)
	Compute([]Layer{{Sheet: before}}, mid, &rv, nil, Env{}, &sc, &mv)
	kept := rv.Vars
	old := rv
	sc.RefreshVars = true
	Compute([]Layer{{Sheet: after}}, root, nil, &old, Env{}, &sc, &rv)
	sc.RefreshVars = false
	if rv.Vars != kept {
		t.Fatal("a refresh replaced the environment instead of updating it")
	}
	if ts, _ := mv.Vars.lookup("--accent"); len(ts) == 0 || ts[0].s != "ff8800" {
		t.Errorf("the box, never recomputed, reads --accent as %v, want the new value", ts)
	}
	Compute([]Layer{{Sheet: after}}, lbl, &mv, nil, Env{}, &sc, &lv)
	if lv.Color != render.RGB(0xff, 0x88, 0x00) {
		t.Errorf("a label under the refreshed environment is %08x, want #ff8800", uint32(lv.Color))
	}
}
