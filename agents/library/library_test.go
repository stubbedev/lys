package library

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/xdg"
)

type place struct {
	*testing.T
	home, root string
	Library
}

func open(t *testing.T) place {
	t.Helper()
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := place{T: t, home: filepath.Join(top, "home"), root: filepath.Join(top, "work")}
	if err := os.MkdirAll(p.root, 0o700); err != nil {
		t.Fatal(err)
	}
	p.Library = New(xdg.Env(func(name string) string { return map[string]string{"HOME": p.home}[name] }))
	return p
}

func (p place) write(path, text string) {
	p.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		p.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		p.Fatal(err)
	}
}

func (p place) link(to, at string) {
	p.Helper()
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		p.Fatal(err)
	}
	if err := os.Symlink(to, at); err != nil {
		p.Fatal(err)
	}
}

func (p place) in(trusted bool) Project { return Project{Root: p.root, Trusted: trusted} }

func skill(description string) string { return "---\ndescription: " + description + "\n---\nDo it." }

func (p place) skills(trusted bool) map[string]string {
	p.Helper()
	all, err := p.Skills(p.in(trusted))
	if err != nil {
		p.Fatal(err)
	}
	out := map[string]string{}
	for _, s := range all {
		out[s.Name] = s.Description
		if s.Problem != "" {
			out[s.Name] = "! " + s.Problem
		}
	}
	return out
}

func TestSkills(t *testing.T) {
	p := open(t)
	p.write(filepath.Join(p.home, ".config/lys-agents/skills/own/SKILL.md"), skill("of lys"))
	p.write(filepath.Join(p.home, ".agents/skills/own/SKILL.md"), skill("of others"))
	p.write(filepath.Join(p.home, ".claude/skills/review/SKILL.md"), "---\nname: review\ndescription: |\n  Reviews\n  a change\n---\n")
	p.write(filepath.Join(p.home, ".claude/skills/notes.txt"), "no directory")
	p.write(filepath.Join(p.home, ".claude/skills/empty/README.md"), "no skill")
	p.write(filepath.Join(p.root, ".agents/skills/review/SKILL.md"), skill("not what the user means by it"))
	p.write(filepath.Join(p.root, ".agents/skills/deploy/SKILL.md"), skill("Deploys"))
	p.link("../.agents/skills", filepath.Join(p.root, ".claude/skills"))
	users := map[string]string{"own": "of lys", "review": "Reviews a change"}
	if got := p.skills(false); !reflect.DeepEqual(got, users) {
		t.Errorf("without trust there are %v", got)
	}
	users["deploy"] = "Deploys"
	if got := p.skills(true); !reflect.DeepEqual(got, users) {
		t.Errorf("with trust there are %v", got)
	}
}

func TestASkillThatCannotBeUsedSaysWhy(t *testing.T) {
	p := open(t)
	secret := filepath.Join(p.home, "secret")
	p.write(secret, skill("secret"))
	at := func(name string) string { return filepath.Join(p.root, ".agents/skills", name, SkillFile) }
	p.write(at("other"), "---\nname: another\ndescription: x\n---\n")
	p.write(at("bare"), "Do it.")
	p.write(at("broken"), "---\ndescription: [a] b\n---\n")
	p.write(at("spaced name"), skill("x"))
	p.write(at("long"), skill("x")+strings.Repeat("x", maxDocument))
	p.write(at("binary"), skill("x")+"\x00")
	p.link(secret, at("away"))
	p.link("../../../../home/secret", at("up"))
	if err := os.MkdirAll(at("dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	got := p.skills(true)
	for name, want := range map[string]string{
		"other": `calls itself "another"`, "bare": "no description", "broken": "front matter", "spaced name": "letters", "long": "larger than", "binary": "no text",
		"away": "escapes", "up": "escapes", "dir": "no regular file",
	} {
		if !strings.HasPrefix(got[name], "! ") || !strings.Contains(got[name], want) {
			t.Errorf("%s: %q, want %q", name, got[name], want)
		}
	}
	if len(got) != 9 {
		t.Errorf("there are %v", got)
	}
}

func TestFilesBesideASkill(t *testing.T) {
	p := open(t)
	p.write(filepath.Join(p.home, "secret"), "secret")
	dir := filepath.Join(p.root, ".agents/skills/deploy")
	p.write(filepath.Join(dir, SkillFile), skill("Deploys"))
	p.write(filepath.Join(dir, "more/how.md"), "like this")
	p.link(filepath.Join(p.home, "secret"), filepath.Join(dir, "away"))
	all, err := p.Skills(p.in(true))
	if err != nil || len(all) != 1 {
		t.Fatalf("there are %v, %v", all, err)
	}
	if got, err := p.Beside(p.in(true), all[0], "./more/how.md"); got != "like this" || err != nil {
		t.Errorf("%q, %v", got, err)
	}
	for _, name := range []string{"", ".", "..", "../other/SKILL.md", "more/../../x", "away", "gone", "more", "/etc/hostname-of-it"} {
		if got, err := p.Beside(p.in(true), all[0], name); err == nil {
			t.Errorf("%q gives %q", name, got)
		}
	}
	if got, err := p.Beside(p.in(false), all[0], "more/how.md"); err == nil {
		t.Errorf("without trust it gives %q", got)
	}
	if got, err := Files(dir); err != nil || len(got) != 3 {
		t.Errorf("its files are %v, %v", got, err)
	}
	p.link("../../.agents/skills/deploy", filepath.Join(p.root, ".claude/skills/again"))
	if got, err := Brought(p.root); err != nil || !reflect.DeepEqual(got, []string{dir}) {
		t.Errorf("the project brings %v, %v", got, err)
	}
	if got, err := Brought(p.home); err != nil || len(got) > 0 {
		t.Errorf("a project without skills brings %v, %v", got, err)
	}
}

func TestCommands(t *testing.T) {
	p := open(t)
	p.write(filepath.Join(p.home, ".claude/commands/git/commit.md"), "---\ndescription: Commits\nargument-hint: [message]\n---\nCommit with $MESSAGE on $BRANCH, then $MESSAGE.")
	p.write(filepath.Join(p.home, ".claude/commands/plain.md"), "Say hello.")
	p.write(filepath.Join(p.home, ".claude/commands/read me.md"), "x")
	p.write(filepath.Join(p.home, ".claude/commands/empty.md"), "\n")
	p.write(filepath.Join(p.home, ".claude/commands/notes.txt"), "x")
	p.write(filepath.Join(p.home, ".claude/skills/review/SKILL.md"), skill("Reviews"))
	p.write(filepath.Join(p.home, ".claude/skills/inner/SKILL.md"), "---\ndescription: x\nuser-invocable: false\n---\n")
	p.write(filepath.Join(p.root, ".agents/commands/plain.md"), "Of the project")
	list := func(trusted bool) string {
		all, err := p.Commands(p.in(trusted))
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, len(all))
		for i, c := range all {
			out[i] = fmt.Sprintf("%s|%s|%s|%s|%v", c.ID, c.Description, c.Hint, strings.Join(c.Values, ","), c.Problem != "")
		}
		return strings.Join(out, "\n")
	}
	const rest = "skill:review|Reviews|||false\nuser:empty||||true\nuser:git:commit|Commits|[message]|MESSAGE,BRANCH|false\nuser:plain||||false\nuser:read me||||true"
	if got := list(false); got != rest {
		t.Errorf("without trust there are\n%s", got)
	}
	if got := list(true); got != "project:plain||||false\n"+rest {
		t.Errorf("with trust there are\n%s", got)
	}
	for id, want := range map[agentsapi.CommandID]string{
		"user:plain": "Say hello.", "project:plain": "Of the project",
		"skill:review": "Use the skill review, whose files are in " + p.home + "/.claude/skills/review:\n\nDo it.\n\nArguments: x  y",
	} {
		args := ""
		if id == "skill:review" {
			args = " x  y "
		}
		if got, err := p.Say(p.in(true), agentsapi.RunCommand{Command: id, Arguments: args}); got != want || err != nil {
			t.Errorf("%s says %q, %v", id, got, err)
		}
	}
	for id, want := range map[agentsapi.CommandID]error{
		"plain": agentsapi.ErrNotFound, "project:plain": agentsapi.ErrNotFound, "skill:inner": agentsapi.ErrNotFound,
		"user:empty": agentsapi.ErrInvalid, "user:git:commit": agentsapi.ErrInvalid,
	} {
		if got, err := p.Say(p.in(false), agentsapi.RunCommand{Command: id}); err == nil || agentsapi.AsError(err).Code != agentsapi.AsError(want).Code {
			t.Errorf("%s says %q, %v", id, got, err)
		}
	}
}

func TestTheValuesOfACommand(t *testing.T) {
	for _, tc := range []struct {
		text, arguments string
		values          map[string]string
		want            string
	}{
		{"Fix $ARGUMENTS now", "a  b ", nil, "Fix a  b now"},
		{"Fix $ARGUMENTS now", "", nil, "Fix  now"},
		{"Fix it", "a b", nil, "Fix it\n\nArguments: a b"},
		{"$ONE and $TWO, $ONE", "a b  c", nil, "a and b  c, a"},
		{"$ONE and $TWO", "a", nil, "! it needs TWO"},
		{"$ONE and $TWO", "", nil, "! it needs ONE, TWO"},
		{"$ONE and $TWO", "x y", map[string]string{"ONE": "a b"}, "a b and x y"},
		{"$ONE and $TWO", "more", map[string]string{"ONE": "$TWO", "TWO": "$ARGUMENTS"}, "$TWO and $ARGUMENTS\n\nArguments: more"},
		{"$ONE", "a", map[string]string{"THREE": "x"}, "! it takes no value THREE"},
		{"$ONE of $ARGUMENTS", "a b", nil, "a b of a b"},
		{"$1 costs $5 or $lower", "", nil, "$1 costs $5 or $lower"},
	} {
		got, err := filled(agentsapi.Command{Text: tc.text, Values: values(tc.text)}, agentsapi.RunCommand{Arguments: tc.arguments, Values: tc.values})
		if err != nil {
			got = "! " + err.Error()
		}
		if got != tc.want {
			t.Errorf("%q with %q and %v is %q, want %q", tc.text, tc.arguments, tc.values, got, tc.want)
		}
	}
}

func FuzzCommandsAreFilledOnce(f *testing.F) {
	f.Add("a $ONE $TWO $ARGUMENTS", "x y")
	f.Add("$ONE", "$ONE $TWO")
	f.Fuzz(func(t *testing.T, text, arguments string) {
		if len(text)+len(arguments) > 4<<10 {
			t.Skip()
		}
		c := agentsapi.Command{Text: text, Values: values(text)}
		got, err := filled(c, agentsapi.RunCommand{Arguments: arguments})
		if err != nil {
			return
		}
		if len(c.Values) == 0 && !strings.Contains(text, "$"+everything) && !strings.HasPrefix(got, text) {
			t.Errorf("%q became %q", text, got)
		}
	})
}
