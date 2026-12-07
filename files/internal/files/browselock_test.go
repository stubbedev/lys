package files

import (
	"os"
	"path/filepath"
	"testing"
)

// A sweep removes the browse folders no instance holds, read-only ones
// among them, and leaves the one a running instance holds.
func TestASweepRemovesOnlyTheBrowseFoldersNoInstanceHolds(t *testing.T) {
	root := t.TempDir()
	held, err := newBrowseFolder(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.release() }()
	crashed, err := newBrowseFolder(root)
	if err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(crashed.dir, "pack", "dir")
	if err := os.MkdirAll(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locked, "f"), []byte("f"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := readOnly(filepath.Join(crashed.dir, "pack")); err != nil {
		t.Fatal(err)
	}
	if err := crashed.lock.Close(); err != nil {
		t.Fatal(err)
	}
	if err := sweepBrowsed(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(crashed.dir); !os.IsNotExist(err) {
		t.Errorf("the folder no instance holds is still there: %v", err)
	}
	if _, err := os.Lstat(held.dir); err != nil {
		t.Errorf("the folder a running instance holds was swept: %v", err)
	}
}

// A browse folder is locked while it is browsed, and free once it is
// released.
func TestABrowseFolderIsLockedWhileBrowsed(t *testing.T) {
	root := t.TempDir()
	b, err := newBrowseFolder(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := lockFolder(b.dir); ok || err != nil {
		t.Errorf("a browsed folder could be locked again: %v, %v", ok, err)
	}
	if err := b.release(); err != nil {
		t.Fatal(err)
	}
	if err := sweepBrowsed(filepath.Join(t.TempDir(), "never-made")); err != nil {
		t.Errorf("sweeping a browse folder never made: %v", err)
	}
}
