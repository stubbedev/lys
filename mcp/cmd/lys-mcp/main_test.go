package main

import "testing"

func TestEveryToolDeclaresItsEffect(t *testing.T) {
	seen := map[string]bool{}
	for _, g := range desktopGroups(nil, nil) {
		for _, tool := range g.Tools() {
			if seen[tool.Name] {
				t.Errorf("tool %s is declared twice", tool.Name)
			}
			seen[tool.Name] = true
			if tool.Effect.Annotations() == nil {
				t.Errorf("tool %s declares no effect", tool.Name)
			}
		}
	}
	if len(seen) == 0 {
		t.Fatal("no tools")
	}
}
