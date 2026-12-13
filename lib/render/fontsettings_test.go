package render

import "testing"

func TestEveryFontKindAnswersForItsPrimaryFace(t *testing.T) {
	vf := loadVF(t)
	_, mono := chainTestTypefaces(t)
	chain := NewChain(vf, mono)
	spacedChain := WithSpacing(chain, Spacing{Letter: 1})
	for _, c := range []struct {
		name string
		f    Font
	}{{"typeface", vf}, {"chain", chain}, {"spaced chain", spacedChain}} {
		if !c.f.Loaded() || c.f.Primary() != vf || c.f.Family() != vf.Family() {
			t.Errorf("%s: loaded %v, primary %p, family %q; want the variable face's", c.name, c.f.Loaded(), c.f.Primary(), c.f.Family())
		}
	}
	for _, f := range []Font{(*Typeface)(nil), (*Chain)(nil)} {
		if f.Loaded() {
			t.Errorf("a nil %T reports a face", f)
		}
	}
}

func TestSettingsApplyThroughEveryFontKind(t *testing.T) {
	vf := loadVF(t)
	bold := Variation{Tag: "wght", Value: 700}
	if got := WithVariations(vf, bold); got != Font(vf.WithVariations(bold)) {
		t.Errorf("a typeface's variations gave %v", got)
	}
	if got := WithFeatureSpec(vf, "tnum=1"); got != Font(vf.WithFeatureSpec("tnum=1")) {
		t.Errorf("a typeface's features gave %v", got)
	}
	_, mono := chainTestTypefaces(t)
	chain := NewChain(vf, mono)
	if got := WithVariations(chain, bold); got != Font(chain.WithVariations(bold)) {
		t.Errorf("a chain's variations gave %v", got)
	}
	sp := Spacing{Letter: 2}
	got := WithFeatureSpec(WithVariations(WithSpacing(chain, sp), bold), "tnum=1")
	base, kept := SpacingOf(got)
	if kept != sp || base != Font(chain.WithVariations(bold).WithFeatureSpec("tnum=1")) {
		t.Errorf("a spaced chain's settings gave %v spaced %v, want the set chain spaced %v", base, kept, sp)
	}
}

func TestOnlyAFontWithAResolverFallsBackAndPrewarmsText(t *testing.T) {
	primary, mono := chainTestTypefaces(t)
	var calls int
	resolving := NewChain(primary).WithResolver(hanPicker(mono, &calls), nil)
	for _, c := range []struct {
		name string
		f    Font
		want bool
	}{
		{"typeface", primary, false},
		{"chain without a resolver", NewChain(primary, mono), false},
		{"chain with a resolver", resolving, true},
		{"spaced chain with a resolver", WithSpacing(resolving, Spacing{Letter: 1}), true},
	} {
		if got := c.f.FallsBack(); got != c.want {
			t.Errorf("%s: FallsBack = %v, want %v", c.name, got, c.want)
		}
	}
	WithSpacing(resolving, Spacing{Letter: 1}).PrewarmText("a你")
	if calls != 1 {
		t.Fatalf("prewarming a你 asked the resolver %d times, want once for the uncovered rune", calls)
	}
	resolving.PrewarmText("你")
	if calls != 1 {
		t.Errorf("prewarming a settled rune asked the resolver again (%d calls)", calls)
	}
	primary.PrewarmText("你")
}
