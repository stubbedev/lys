package style

import "testing"

func TestEqualBesidesVarsLeavesOutOnlyTheVariables(t *testing.T) {
	s := parseOne(t, `.a { --x: 1px; color: #ff0000; } .b { --x: 2px; color: #ff0000; } .c { --x: 1px; color: #00ff00; }`)
	a, b, c := computeTree(s, el("box", "a")), computeTree(s, el("box", "b")), computeTree(s, el("box", "c"))
	if a.Equal(&b) {
		t.Fatal("styles with different variables are Equal")
	}
	if !a.EqualBesidesVars(&b) {
		t.Error("styles differing only in their variables are not EqualBesidesVars")
	}
	if a.EqualBesidesVars(&c) {
		t.Error("styles of different colors are EqualBesidesVars")
	}
}
