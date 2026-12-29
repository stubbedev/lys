package shell

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/ctl/op"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestWhatACommandRunsOfASkill(t *testing.T) {
	at := fixture(t)
	deploy := filepath.Join(at.Root, ".agents/skills/deploy")
	write(t, filepath.Join(deploy, "run"), "")
	write(t, filepath.Join(deploy, "in/more.py"), "")
	other := filepath.Join(at.Root, ".agents/skills/deploy2")
	write(t, filepath.Join(other, "run"), "")
	for command, want := range map[string][]string{
		".agents/skills/deploy/run --now":                           {deploy},
		"./.agents/skills/deploy/run && .agents/skills/deploy2/run": {deploy, other},
		"cd .agents/skills/deploy && ./run":                         {deploy},
		"cd .agents/skills/deploy && npm test":                      {deploy},
		"python .agents/skills/deploy/in/more.py":                   {deploy},
		"node --require=.agents/skills/deploy/in/more.py a":         {deploy},
		filepath.Join(deploy, "run"):                                {deploy},
		"cat .agents/skills/deploy/run":                             nil,
		"cp .agents/skills/deploy/run a":                            nil,
		"python a":                                                  nil,
		"sh .agents/skills/deploy/run":                              nil,
		"cd sub && python b":                                        nil,
	} {
		if got := brought(command, at, []string{deploy, other}); !slices.Equal(got, want) {
			t.Errorf("%q runs something of %v, want %v", command, got, want)
		}
	}
	if got := unclear(); !got[0].EachTime || got[0].Effect != op.Destructive {
		t.Errorf("what is not told is claimed as %+v", got)
	}
}

func TestAScriptOfASkillIsAskedAboutAgainOnceItChanged(t *testing.T) {
	s := open(t)
	run, helper := filepath.Join(s.root, ".claude/skills/deploy/run"), filepath.Join(s.root, ".claude/skills/deploy/lib/helper")
	write(t, filepath.Join(s.root, ".claude/skills/deploy/SKILL.md"), "")
	write(t, run, "#!/bin/sh\necho deployed\n")
	plan := func() tool.Plan {
		t.Helper()
		found, err := s.tools.Find("shell")
		if err != nil {
			t.Fatal(err)
		}
		plan, err := found.Plan(t.Context(), encoded(t, args{"command": ".claude/skills/deploy/run"}))
		if err != nil {
			t.Fatal(err)
		}
		return plan
	}
	asks := func(p tool.Plan) bool {
		return slices.ContainsFunc(p.Claims, func(c tool.Claim) bool { return c.EachTime }) && strings.Contains(p.Action, "deploy of the project")
	}
	for _, step := range []struct {
		name   string
		change func()
	}{
		{"at first", func() {}},
		{"changed", func() { write(t, run, "#!/bin/sh\necho deployed\n#\n") }},
		{"with another file", func() { write(t, helper, "") }},
	} {
		name := step.name
		step.change()
		first := plan()
		if !asks(first) {
			t.Errorf("%s: the user is not asked: %+v", name, first)
		}
		if out, err := first.Run(t.Context(), nil); err != nil || out.Text != "deployed" {
			t.Errorf("%s: it gives %q, %v", name, out.Text, err)
		}
		if again := plan(); asks(again) || len(again.Claims) != 2 || again.Claims[0].Effect != op.Destructive {
			t.Errorf("%s: what they allowed is claimed as %+v", name, again.Claims)
		}
	}
	write(t, helper, "changed")
	late := plan()
	write(t, run, "#!/bin/sh\necho other\n")
	if out, err := late.Run(t.Context(), nil); err == nil {
		t.Errorf("what changed while the user was asked gave %q", out.Text)
	}
	if !asks(plan()) {
		t.Error("what changed while the user was asked is allowed")
	}
}
