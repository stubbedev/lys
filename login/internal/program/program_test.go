package program

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAProgramStartsItselfThroughItsWrapper(t *testing.T) {
	dir := t.TempDir()
	exe, wrapper := filepath.Join(dir, "."+Daemon+"-wrapped"), filepath.Join(dir, Daemon)
	if got := selfAt(exe, Daemon); got != exe {
		t.Errorf("without a wrapper: %s, want the running program %s", got, exe)
	}
	if err := os.WriteFile(wrapper, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := selfAt(exe, Daemon); got != wrapper {
		t.Errorf("beside its wrapper: %s, want %s", got, wrapper)
	}
	if got, want := Beside(wrapper, Login), filepath.Join(dir, Login); got != want {
		t.Errorf("the login screen beside the daemon: %s, want %s", got, want)
	}
}

func TestTheRunningProgramIsFound(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Self("no-such-program"); err != nil || got != exe {
		t.Errorf("Self = %q, %v; want %q", got, err, exe)
	}
}
