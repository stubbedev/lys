package tables

import "testing"

func TestAnAbsentCoverageCoversNothing(t *testing.T) {
	subs, _, err := ParseLigatureSubs([]byte{0, 1, 0, 0, 0, 0})
	if err != nil {
		t.Fatalf("a ligature substitution without coverage: %v", err)
	}
	if subs.Coverage == nil || subs.Coverage.Len() != 0 {
		t.Fatalf("its coverage is %#v, want an empty one", subs.Coverage)
	}
	if _, covered := subs.Coverage.Index(3); covered {
		t.Error("its coverage covers glyph 3")
	}
	if err := subs.Sanitize(); err != nil {
		t.Errorf("it does not sanitize: %v", err)
	}
}

func TestAnAbsentClassDefinitionClassesNothing(t *testing.T) {
	subs, _, err := ParseContextualSubs2([]byte{0, 2, 0, 0, 0, 0, 0, 0})
	if err != nil {
		t.Fatalf("a class-based contextual substitution without coverage or classes: %v", err)
	}
	if subs.ClassDef == nil {
		t.Fatal("its class definition is nil")
	}
	if class, ok := subs.ClassDef.Class(3); ok || class != 0 {
		t.Errorf("glyph 3 is in class %d (%v), want none", class, ok)
	}
}
