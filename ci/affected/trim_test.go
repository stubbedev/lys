package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type trimCase struct {
	completed, holdsRestored string
	files                    map[string]time.Duration // relative file path to age
	shared                   []string
}

func runTrim(t *testing.T, c trimCase) (string, map[string]bool, error) {
	t.Helper()
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache")
	for name, age := range c.files {
		path := filepath.Join(cache, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		when := time.Now().Add(-age)
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	shared := filepath.Join(dir, "shared")
	var listed []string
	for _, name := range c.shared {
		listed = append(listed, filepath.Join(cache, name))
	}
	if err := os.WriteFile(shared, []byte(strings.Join(listed, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "output")
	if err := os.WriteFile(output, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", filepath.Join("..", "..", ".github", "actions", "go-cache-save", "trim"))
	cmd.Env = append(os.Environ(),
		"CACHED="+cache,
		"MARKED="+cache,
		"COMPLETED="+c.completed,
		"HOLDS_RESTORED="+c.holdsRestored,
		"SHARED_FILES="+shared,
		"GITHUB_OUTPUT="+output,
	)
	out, err := cmd.CombinedOutput()
	data, readErr := os.ReadFile(output)
	if readErr != nil {
		t.Fatal(readErr)
	}
	kept := map[string]bool{}
	for name := range c.files {
		_, statErr := os.Stat(filepath.Join(cache, name))
		kept[name] = statErr == nil
	}
	return string(out) + string(data), kept, err
}

// A job whose Go work stopped early after restoring neither an entry of its
// own nor a fallback compiled a fragment that must not shadow the fallback
// its next run gets.
func TestTrimSavesNoFragmentFromAJobThatStoppedEarlyOnNothing(t *testing.T) {
	out, kept, err := runTrim(t, trimCase{
		completed: "false", holdsRestored: "false",
		files: map[string]time.Duration{"aa/new": 0},
	})
	if err != nil {
		t.Fatalf("trim failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "save=false") || !strings.Contains(out, "fragment") {
		t.Errorf("trim = %q, want save=false naming the fragment", out)
	}
	if !kept["aa/new"] {
		t.Error("trim deleted files of a job it saved nothing for")
	}
}

// A job that restored its own entry or a fallback and then failed or timed
// out keeps every entry, the old ones included, so the next run still has
// them and starts further than this one did.
func TestTrimKeepsEveryEntryOfAFailedJobThatHoldsWhatItRestored(t *testing.T) {
	out, kept, err := runTrim(t, trimCase{
		completed: "false", holdsRestored: "true",
		files:  map[string]time.Duration{"aa/old": 3 * time.Hour, "aa/new": 0, "bb/shared": 0},
		shared: []string{"bb/shared"},
	})
	if err != nil {
		t.Fatalf("trim failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "save=true") {
		t.Errorf("trim = %q, want save=true", out)
	}
	for name, want := range map[string]bool{"aa/old": true, "aa/new": true, "bb/shared": false} {
		if kept[name] != want {
			t.Errorf("%s kept = %v, want %v", name, kept[name], want)
		}
	}
}

// A job that ran to its end saves only the entries it used, drops the root
// and base files its shared list names, and keeps what it compiled now.
func TestTrimDropsUnusedAndSharedEntriesOfAJobThatRanToItsEnd(t *testing.T) {
	out, kept, err := runTrim(t, trimCase{
		completed: "true", holdsRestored: "true",
		files:  map[string]time.Duration{"aa/unused": 3 * time.Hour, "aa/used": 0, "bb/shared": 0},
		shared: []string{"bb/shared"},
	})
	if err != nil {
		t.Fatalf("trim failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "save=true") {
		t.Errorf("trim = %q, want save=true", out)
	}
	for name, want := range map[string]bool{"aa/unused": false, "aa/used": true, "bb/shared": false} {
		if kept[name] != want {
			t.Errorf("%s kept = %v, want %v", name, kept[name], want)
		}
	}
}

// A job that used no entry saves nothing, whatever it restored.
func TestTrimSavesNothingWhenTheJobUsedNoEntry(t *testing.T) {
	out, kept, err := runTrim(t, trimCase{
		completed: "true", holdsRestored: "true",
		files: map[string]time.Duration{"aa/old": 3 * time.Hour},
	})
	if err != nil {
		t.Fatalf("trim failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "save=false") || !strings.Contains(out, "used no entry") {
		t.Errorf("trim = %q, want save=false saying it used no entry", out)
	}
	if !kept["aa/old"] {
		t.Error("trim deleted entries when it saved nothing")
	}
}

func TestTrimSavesNothingWithoutACacheDirectory(t *testing.T) {
	out, _, err := runTrim(t, trimCase{completed: "true", holdsRestored: "true"})
	if err != nil {
		t.Fatalf("trim failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "save=false") || !strings.Contains(out, "no build cache") {
		t.Errorf("trim = %q, want save=false naming the missing build cache", out)
	}
}

// A failed test leaves no package unreached, so what the job left unused can
// go; a package that did not build does, whichever recipe met it.
func TestReachedTellsAFailedTestFromAPackageThatDidNotBuild(t *testing.T) {
	const failedTest = "--- FAIL: TestX (0.21s)\nFAIL\nFAIL\texample.org/a\t14.598s\nFAIL\n"
	for _, tc := range []struct {
		name string
		logs []string
		want string
	}{
		{"nothing failed", nil, "reached=true\n"},
		{"a failed test", []string{failedTest}, "reached=true\n"},
		{"lint findings", []string{"a.go:1:1: unused (unused)\n1 issues:\n"}, "reached=true\n"},
		{"a package that did not build", []string{failedTest, "FAIL\texample.org/b [build failed]\n"}, ""},
		{"a package that did not load", []string{"FAIL\texample.org/b [setup failed]\n", failedTest}, ""},
	} {
		dir := t.TempDir()
		args := []string{filepath.Join("..", "..", ".github", "actions", "go-cache-save", "reached")}
		for i, log := range tc.logs {
			path := filepath.Join(dir, "log"+strconv.Itoa(i))
			if err := os.WriteFile(path, []byte(log), 0o600); err != nil {
				t.Fatal(err)
			}
			args = append(args, path)
		}
		output := filepath.Join(dir, "output")
		if err := os.WriteFile(output, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", args...)
		cmd.Env = append(os.Environ(), "GITHUB_OUTPUT="+output)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", tc.name, err, out)
		}
		if got, err := os.ReadFile(output); err != nil || string(got) != tc.want {
			t.Errorf("%s: wrote %q (%v), want %q", tc.name, got, err, tc.want)
		}
	}
}
