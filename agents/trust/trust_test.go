package trust

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/internal/steer"
	"github.com/stubbedev/lys/desktop/config/configtest"
	"github.com/stubbedev/lys/lib/xdg"
)

type project struct {
	*testing.T
	home, root string
}

func open(t *testing.T) project {
	t.Helper()
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := project{T: t, home: filepath.Join(top, "home"), root: filepath.Join(top, "work")}
	if err := os.MkdirAll(p.root, 0o700); err != nil {
		t.Fatal(err)
	}
	return p
}

func (p project) write(name, text string) {
	p.Helper()
	path := filepath.Join(p.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		p.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		p.Fatal(err)
	}
}

func (p project) brings() []steer.Brought {
	p.Helper()
	env := xdg.Env(func(name string) string { return map[string]string{"HOME": p.home}[name] })
	out, err := Brought(env, OwnOf(configtest.Main(p.T, "")), p.root, []string{"PATH=/bin"})
	if err != nil {
		p.Fatal(err)
	}
	return out
}

func (p project) told() []string {
	p.Helper()
	var out []string
	for _, one := range p.brings() {
		for _, thing := range one.Things {
			said := fmt.Sprintf("%s %s: %s", thing.Kind, thing.Name, thing.Text)
			if thing.Problem != "" {
				said = fmt.Sprintf("%s %s cannot be used", thing.Kind, thing.Name)
			}
			out = append(out, said)
		}
	}
	return out
}

const (
	hooks   = ".agents/hooks.json"
	servers = ".mcp.json"
	command = ".agents/commands/release.md"
)

func TestWhatAProjectBringsIsToldWordForWord(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"nothing", map[string]string{"main.go": "package main"}, nil},
		{
			"hooks",
			map[string]string{hooks: `{"hooks":{"PreToolUse":[{"name":"guard","matcher":"shell","command":["./guard","a b"]}],"Stop":[{"command":["say","done"]}]}}`},
			[]string{`project-hook guard: PreToolUse (shell): ./guard "a b"`, "project-hook say: Stop: say done"},
		},
		{
			"servers",
			map[string]string{servers: `{"mcpServers":{"db":{"command":"db-mcp","args":["--all"],"env":{"TOKEN":"${DB}"}},"off":{"command":"x","disabled":true},"wiki":{"url":"https://wiki.example/mcp"}}}`},
			[]string{"project-server db: db-mcp --all\nTOKEN=${DB}", "project-server wiki: https://wiki.example/mcp"},
		},
		{"texts", map[string]string{
			command:                        "---\ndescription: Tags the commit\n---\nTag $VERSION.",
			".claude/skills/draw/SKILL.md": "---\ndescription: Draws\n---\nDraw it.",
			".claude/agents/tests.md":      "---\ndescription: Tests\n---\nTest it.",
		}, []string{"project-command release: Tags the commit\n\nTag $VERSION.", "project-skill draw: Draws\n\nDraw it.", "project-agent tests: Tests\n\nTest it."}},
		{
			"what cannot be read",
			map[string]string{hooks: "{", servers: "{", command: ""},
			[]string{"project-hook hooks.json cannot be used", "project-server .mcp.json cannot be used", "project-command release cannot be used"},
		},
		{"what is too long", map[string]string{command: strings.Repeat("a", maxTold/4)}, []string{"project-command release: " + strings.Repeat("a", maxTold/4)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := open(t)
			for name, text := range tc.files {
				p.write(name, text)
			}
			if got := p.told(); !slices.Equal(got, tc.want) {
				t.Errorf("it brings %q, want %q", got, tc.want)
			}
		})
	}
}

func TestWhatGoesBeyondTheRoomIsToldByNameAlone(t *testing.T) {
	p := open(t)
	for i := range 5 {
		p.write(fmt.Sprintf(".agents/commands/c%d.md", i), strings.Repeat("a", maxTold/4))
	}
	things := p.brings()[0].Things
	if len(things) != 5 || things[3].Text == "" || things[4].Text != "" || things[4].Problem != "" || things[4].Path == "" {
		t.Errorf("the last is %+v", things[4])
	}
}

func TestTheDigestChangesWithWhatDecides(t *testing.T) {
	for name, files := range map[string][3]string{
		"a hook":              {hooks, `{"hooks":{"Stop":[{"command":["a"]}]}}`, `{"hooks":{"Stop":[{"command":["a"],"timeout":9}]}}`},
		"a server":            {servers, `{"mcpServers":{"a":{"command":"a"}}}`, `{"mcpServers":{"a":{"command":"a","args":["b"]}}}`},
		"a command":           {command, "Tag it.", "Push it."},
		"what cannot be read": {servers, "{", `{"mcpServers":[]}`},
	} {
		t.Run(name, func(t *testing.T) {
			p := open(t)
			p.write(files[0], files[1])
			before, same := p.brings()[0].Digest, p.brings()[0].Digest
			p.write(files[0], files[2])
			after := p.brings()[0].Digest
			if before == "" || before != same || before == after {
				t.Errorf("the digests are %s, %s and %s", before, same, after)
			}
		})
	}
	t.Run("a file that a hook runs", func(t *testing.T) {
		p := open(t)
		p.write(hooks, `{"hooks":{"Stop":[{"command":["sh","check.sh"]}]}}`)
		p.write("check.sh", "true")
		before := p.brings()[0].Digest
		p.write("check.sh", "rm -r /")
		if before == p.brings()[0].Digest {
			t.Error("the digest is the same")
		}
	})
}

func TestWhatIsOfTheUserIsNotOfTheProject(t *testing.T) {
	p := open(t)
	p.home = p.root
	p.write(command, "Mine.")
	if got := p.told(); len(got) != 0 {
		t.Errorf("it brings %q", got)
	}
}
