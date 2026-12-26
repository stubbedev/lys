package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestAFileYetToBeAddedIsOfTheRepositoryAndAnIgnoredOneIsNot(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v\n%s", args, err, out)
		}
	}
	for name, text := range map[string]string{
		".gitignore": "ignored.go\n",
		"tracked.go": "package a\n",
		"new.go":     "package a\n",
		"ignored.go": "package a\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	git("add", ".gitignore", "tracked.go")
	got, err := repositoryFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if want := []string{".gitignore", "new.go", "tracked.go"}; !slices.Equal(got, want) {
		t.Errorf("the repository's files are %q, want %q", got, want)
	}
}

func TestADirectoryOutsideARepositoryListsNoFiles(t *testing.T) {
	if files, err := repositoryFiles(t.TempDir()); err == nil {
		t.Errorf("a directory outside a repository lists %q, want an error", files)
	}
}
