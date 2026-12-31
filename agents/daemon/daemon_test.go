package daemon

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/agents/store"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/toolname"
	"github.com/stubbedev/lys/desktop/config/configtest"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/usersock"
	"github.com/stubbedev/lys/lib/xdg"
)

func environment(t *testing.T) xdg.Env {
	t.Helper()
	env := map[string]string{"HOME": t.TempDir(), xdg.RuntimeDirEnv: sockdir.Dir(t)}
	return func(name string) string { return env[name] }
}

func TestAServiceLeavesTheSessionsOfAnotherAlone(t *testing.T) {
	env := environment(t)
	path, err := agentsock.SocketPath(env)
	if err != nil {
		t.Fatal(err)
	}
	other, err := usersock.Listen(path, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err := Run(t.Context(), env, os.Environ, t.Logf); err == nil {
		t.Error("it ran beside another")
	}
	dir, err := store.Dir(env)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.Path(dir)); !os.IsNotExist(err) {
		t.Errorf("it opened the store: %v", err)
	}
}

func TestAServiceThatCannotRunSaysWhy(t *testing.T) {
	if err := Run(t.Context(), func(string) string { return "" }, os.Environ, t.Logf); err == nil {
		t.Error("it ran without a runtime directory")
	}
	env := environment(t)
	dir, err := store.Dir(env)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Run(t.Context(), env, os.Environ, t.Logf); err == nil {
		t.Error("it ran without a store")
	}
}

func TestEveryToolIsAmongTheNames(t *testing.T) {
	env := environment(t)
	home, _ := env.Home()
	skill := filepath.Join(home, ".agents", "skills", "release", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skill), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skill, []byte("---\ndescription: Prepares a release\n---\nRun the tests.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	notes, err := store.Open(filepath.Join(home, "agents.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer notes.Close()
	settings := configtest.Main(t, "agents: {mcp-servers: {mine: {command: [serve]}}, search: {provider: searxng, url: 'https://search.example.org'}}")
	set, err := Kits(env, settings, notes, nil, nil)(t.Context(), tool.Place{
		Root: filepath.Join(home, "work"), Workspace: filepath.Join(home, "work"), Scratch: filepath.Join(home, "scratch"), Trusted: func() bool { return false },
		Host: struct{ tool.Host }{}, Agents: struct{ tool.Agents }{}, Peers: struct{ tool.Peers }{},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer set.Close()
	got := make([]string, len(set.Tools))
	for i, one := range set.Tools {
		got[i] = one.Spec().Name
	}
	slices.Sort(got)
	want := toolname.All()
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the tools are %q, those named %q", got, want)
	}
}
