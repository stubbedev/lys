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
