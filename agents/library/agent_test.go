package library

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
)

func (p place) agents(trusted bool) map[string]Agent {
	p.Helper()
	all, err := p.Agents(p.in(trusted))
	if err != nil {
		p.Fatal(err)
	}
	out := map[string]Agent{}
	for _, a := range all {
		out[a.Name] = a
	}
	return out
}

func TestAgents(t *testing.T) {
	p := open(t)
	p.write(filepath.Join(p.home, ".claude/agents/reviewer.md"), "---\nname: reviewer\ndescription: Reviews\ntools: Read, Grep, Glob, Bash(git log:*)\ndisallowedTools: [WebFetch]\nmodel: small\neffort: high\nskills: house-style\nisolation: worktree\n---\nLook hard.")
	p.write(filepath.Join(p.root, ".agents/agents/reviewer.md"), "---\ndescription: not the user's\n---\n")
	p.write(filepath.Join(p.root, ".agents/agents/general.md"), "---\ndescription: of the project\nmodel: ollama/x\n---\nDo it.")
	want := Agent{
		Name: "reviewer", Prompt: "Look hard.", Only: []string{"read", "search"}, Without: []string{"fetch"}, Description: "Reviews",
		Model: ModelSmall, Effort: agentsapi.EffortHigh, Skills: []string{"house-style"}, Worktree: true, Path: filepath.Join(p.home, ".claude/agents/reviewer.md"),
	}
	own := p.agents(false)
	if got := own["reviewer"]; !reflect.DeepEqual(got, want) {
		t.Errorf("it is %+v, want %+v", got, want)
	}
	if got := own["general"]; got.Project || got.Model != ModelLarge {
		t.Errorf("a project nobody trusts has %+v", got)
	}
	all := p.agents(true)
	if got := all["reviewer"]; got.Project {
		t.Errorf("a project took the place of the user's: %+v", got)
	}
	if got := all["general"]; !got.Project || got.Model != "ollama/x" || len(all) != 3 {
		t.Errorf("with trust there are %+v", all)
	}
}

func TestAnAgentThatCannotBeHeldToWhatItSaysIsRefused(t *testing.T) {
	p := open(t)
	for name, tc := range map[string]struct{ set, want string }{
		"part":      {"disallowedTools: Bash(rm:*, x), Read", "Bash(rm:*, x)"},
		"server":    {"disallowedTools: mcp__x__y", "mcp__x__y"},
		"nothing":   {"tools: Bash(git:*)", "no whole tool"},
		"none":      {"tools: []", "no whole tool"},
		"effort":    {"effort: huge", "effort"},
		"isolation": {"isolation: container", "isolation"},
		"name":      {"name: a b", "name"},
	} {
		p.write(filepath.Join(p.home, ".agents/agents/x.md"), "---\ndescription: x\n"+tc.set+"\n---\n")
		all := p.agents(false)
		got := all["x"]
		if name == "name" {
			got = all["a b"]
		}
		if !strings.Contains(got.Problem, tc.want) {
			t.Errorf("%s: %+v, want %s", name, got, tc.want)
		}
	}
}

func TestTheToolsOfARole(t *testing.T) {
	for _, tc := range []struct {
		role Role
		want []string
	}{
		{Role{}, []string{"read", "shell", "edit"}},
		{Role{Only: []string{"read", "gone"}}, []string{"read"}},
		{Role{Without: []string{"shell"}}, []string{"read", "edit"}},
		{Role{Only: []string{"read", "shell"}, Without: []string{"shell"}}, []string{"read"}},
	} {
		got := slices.DeleteFunc([]string{"read", "shell", "edit"}, func(name string) bool { return !tc.role.Has(name) })
		if !slices.Equal(got, tc.want) {
			t.Errorf("%+v has %v, want %v", tc.role, got, tc.want)
		}
	}
}
