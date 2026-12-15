package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runBudget(t *testing.T, entries string) (string, string, error) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	gh := "#!/usr/bin/env bash\ncat \"$FAKE_CACHES\"\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(gh), 0o755); err != nil {
		t.Fatal(err)
	}
	caches := filepath.Join(dir, "caches.tsv")
	if err := os.WriteFile(caches, []byte(entries), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GITHUB_REPOSITORY", "stubbedev/lys")
	t.Setenv("FAKE_CACHES", caches)
	cmd := exec.Command("bash", filepath.Join("..", "..", ".github", "actions", "go-cache-save", "budget"))
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func TestBudgetCountsOnlyTheNewestEntryOfEachJobOnARef(t *testing.T) {
	entries := strings.Join([]string{
		"1\tgo-Linux-X64-go-ui-3-x86-64-1-1\trefs/heads/main\t6000000000\t2026-12-04T12:00:00Z",
		"2\tgo-Linux-X64-go-ui-3-x86-64-2-1\trefs/heads/main\t5000000000\t2026-12-04T13:00:00Z",
		"3\tgo-Linux-X64-go-wm-x86-64-1-1\trefs/heads/main\t3000000000\t2026-12-04T12:00:00Z",
	}, "\n") + "\n"
	stdout, stderr, err := runBudget(t, entries)
	if err != nil {
		t.Fatalf("budget failed on caches whose steady state is within its share: %v\n%s", err, stderr)
	}
	if want := "budget: the caches take 8000000000 bytes, within 90% of the 10000000000 GitHub keeps"; !strings.Contains(stdout, want) {
		t.Errorf("budget stdout = %q, want it to contain %q", stdout, want)
	}
}

func TestBudgetRefusesCachesOverItsShareAndNamesTheirLargestEntries(t *testing.T) {
	entries := strings.Join([]string{
		"1\tgo-Linux-X64-go-ui-3-x86-64-1-1\trefs/heads/main\t6000000000\t2026-12-04T12:00:00Z",
		"2\tgo-Linux-X64-go-ui-3-x86-64-2-1\trefs/heads/main\t5000000000\t2026-12-04T13:00:00Z",
		"3\tgo-Linux-X64-go-wm-x86-64-1-1\trefs/heads/main\t4100000000\t2026-12-04T12:00:00Z",
	}, "\n") + "\n"
	_, stderr, err := runBudget(t, entries)
	if err == nil {
		t.Fatal("budget passed caches whose steady state is past its share")
	}
	for _, want := range []string{
		"budget: the caches take 9100000000 bytes, past 90% of the 10000000000 GitHub keeps",
		"5000000000 go-Linux-X64-go-ui-3-x86-64-2-1 refs/heads/main",
		"4100000000 go-Linux-X64-go-wm-x86-64-1-1 refs/heads/main",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("budget stderr = %q, want it to contain %q", stderr, want)
		}
	}
	if strings.Contains(stderr, "6000000000 go-Linux-X64-go-ui-3-x86-64-1-1") {
		t.Errorf("budget stderr = %q, names the superseded entry as one of the largest", stderr)
	}
}

func TestBudgetRefusesASizeThatIsNotANumberOfBytes(t *testing.T) {
	entries := "1\tgo-Linux-X64-go-ui-3-x86-64-1-1\trefs/heads/main\tnope\t2026-12-04T12:00:00Z\n"
	_, stderr, err := runBudget(t, entries)
	if err == nil {
		t.Fatal("budget passed a cache entry whose size is not a number of bytes")
	}
	if !strings.Contains(stderr, "not a number of bytes") {
		t.Errorf("budget stderr = %q, want it to name a size that is not a number of bytes", stderr)
	}
}
