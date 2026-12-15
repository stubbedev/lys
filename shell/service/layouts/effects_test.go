package layouts

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/desktopentry"
)

func TestTheDesktopLauncherStartsTheEntryTheAppIDNames(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "foot")
	if err := os.WriteFile(program, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	entry := "[Desktop Entry]\nType=Application\nName=Foot\nExec=" + program + "\n"
	if err := os.WriteFile(filepath.Join(dir, "foot.desktop"), []byte(entry), 0o600); err != nil {
		t.Fatal(err)
	}
	l := DesktopLauncher{Dirs: []string{dir}}
	if err := l.Launch("Foot"); !errors.Is(err, desktopentry.ErrNoSpawner) {
		t.Fatalf("launching Foot by its lowercased entry: %v, want it found and refused for no spawner", err)
	}
	if err := l.Launch("mpv"); !errors.Is(err, ErrNoDesktopEntry) {
		t.Fatalf("launching an app without an entry: %v", err)
	}
}
