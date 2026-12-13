package search

import (
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/identity"
)

func TestTheFrecencyFileLiesUnderTheGivenEnvironmentsStateDirectory(t *testing.T) {
	state := t.TempDir()
	env := func(name string) string {
		if name == "XDG_STATE_HOME" {
			return state
		}
		return ""
	}
	got, ok := FrecencyPath(env)
	if want := filepath.Join(state, identity.Name, frecencyFileName); !ok || got != want {
		t.Errorf("FrecencyPath = %q, %v; want %q", got, ok, want)
	}
	if got, ok := FrecencyPath(func(string) string { return "" }); ok {
		t.Errorf("FrecencyPath without HOME or XDG_STATE_HOME = %q, want none", got)
	}
}
