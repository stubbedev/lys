package skill

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/library"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/xdg"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheModelOpensSkills(t *testing.T) {
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home, root := filepath.Join(top, "home"), filepath.Join(top, "work")
	env := xdg.Env(func(name string) string { return map[string]string{"HOME": home}[name] })
	trusted := false
	kit := func() []tool.Tool {
		t.Helper()
		set, err := Kit(library.New(env), env)(t.Context(), tool.Place{Root: root, Trusted: func() bool { return trusted }})
		if err != nil {
			t.Fatal(err)
		}
		return set.Tools
	}
	deploy := filepath.Join(root, ".agents/skills/deploy")
	write(t, filepath.Join(deploy, "SKILL.md"), "---\ndescription: Deploys it\n---\nRun ./go.")
	write(t, filepath.Join(deploy, "go"), "echo go")
	if tools := kit(); len(tools) > 0 {
		t.Error("a project nobody trusts offers its skills")
	}
	review := filepath.Join(home, ".claude/skills/review")
	write(t, filepath.Join(review, "SKILL.md"), "---\ndescription: Reviews\n---\nLook hard.")
	write(t, filepath.Join(home, ".claude/skills/mine/SKILL.md"), "---\ndescription: Hidden\ndisable-model-invocation: true\n---\n")
	write(t, filepath.Join(home, ".claude/skills/broken/SKILL.md"), "")
	skill := kit()[0]
	if got := skill.Spec().Description; !strings.HasSuffix(got, ":\n- review: Reviews") {
		t.Errorf("it is offered as %q", got)
	}
	trusted = true
	if got := kit()[0].Spec().Description; !strings.HasSuffix(got, ":\n- deploy: Deploys it\n- review: Reviews") {
		t.Errorf("with trust it is offered as %q", got)
	}
	opens := func(name, file string) string {
		t.Helper()
		data, err := json.Marshal(args{Name: name, File: file})
		if err != nil {
			t.Fatal(err)
		}
		plan, err := skill.Plan(t.Context(), data)
		if err != nil {
			return "! " + err.Error()
		}
		for _, c := range plan.Claims {
			if c.Effect != op.Read {
				t.Errorf("%s %s claims %+v", name, file, c)
			}
		}
		out, err := plan.Run(t.Context(), nil)
		if err != nil {
			return "! " + err.Error()
		}
		return out.Text
	}
	for _, tc := range []struct{ name, file, want string }{
		{"review", "", "The skill review of the user, in " + review + ":\n\nLook hard."},
		{"deploy", "", "The skill deploy of the project, in " + deploy + ":\n\nRun ./go.\n\nIts other files: go"},
		{"deploy", "go", "echo go"},
		{"mine", "", `! there is no skill "mine"; there are: deploy, review`},
		{"broken", "", `! there is no skill "broken"; there are: deploy, review`},
	} {
		if got := opens(tc.name, tc.file); got != tc.want {
			t.Errorf("%s %s opens as %q, want %q", tc.name, tc.file, got, tc.want)
		}
	}
	for _, file := range []string{"../review/SKILL.md", "/etc/hostname-of-it", "gone"} {
		if got := opens("review", file); !strings.HasPrefix(got, "! ") {
			t.Errorf("%s opens as %q", file, got)
		}
	}
	trusted = false
	if got := opens("deploy", ""); !strings.HasPrefix(got, "! ") {
		t.Errorf("one of a project that is no longer trusted opens as %q", got)
	}
}
