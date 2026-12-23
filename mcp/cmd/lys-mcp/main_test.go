package main

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/mcp"
)

func TestEveryToolDeclaresItsEffect(t *testing.T) {
	seen := map[string]bool{}
	for _, g := range desktopGroups(dial.New(), nil, nil) {
		for _, tool := range g.Tools() {
			if seen[tool.Name] {
				t.Errorf("tool %s is declared twice", tool.Name)
			}
			seen[tool.Name] = true
			if tool.Effect == 0 {
				t.Errorf("tool %s declares no effect", tool.Name)
			}
		}
	}
	if len(seen) == 0 {
		t.Fatal("no tools")
	}
}

func TestEveryDefaultRuleIsForATool(t *testing.T) {
	var tools []string
	for _, g := range desktopGroups(dial.New(), nil, nil) {
		for _, tool := range g.Tools() {
			tools = append(tools, tool.Name)
		}
	}
	for _, rule := range mcp.DefaultSettings().ConfirmPatterns() {
		if !slices.Contains(tools, rule) {
			t.Errorf("%s asks by default and is no tool", rule)
		}
	}
}
