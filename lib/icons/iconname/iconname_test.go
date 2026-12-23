package iconname

import "testing"

func TestSymbolicAndPlainNames(t *testing.T) {
	for _, c := range []struct {
		name, symbolic, plain string
		is                    bool
	}{
		{"kite", "kite-symbolic", "kite", false},
		{"kite-symbolic", "kite-symbolic", "kite", true},
		{"symbolic", "symbolic-symbolic", "symbolic", false},
		{"face-symbolic-rtl", "face-symbolic-rtl-symbolic", "face-symbolic-rtl", false},
	} {
		if got := IsSymbolic(c.name); got != c.is {
			t.Errorf("IsSymbolic(%q) = %t", c.name, got)
		}
		if got := Symbolic(c.name); got != c.symbolic {
			t.Errorf("Symbolic(%q) = %q, want %q", c.name, got, c.symbolic)
		}
		if plain, was := CutSymbolic(c.name); plain != c.plain || was != c.is {
			t.Errorf("CutSymbolic(%q) = %q %t, want %q", c.name, plain, was, c.plain)
		}
	}
}
