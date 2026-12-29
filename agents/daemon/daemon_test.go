package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/agents/store"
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
