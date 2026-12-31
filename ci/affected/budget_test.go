package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const cacheActionDir = "../../.github/actions/go-cache-save/"

// savedEntry is a cache entry and what record is told of it when its job
// saves it.
type savedEntry struct {
	job      string
	run      int
	size     int64
	restsOn  string
	files    map[string]int // path under the cache to size
	unlisted bool
}

func (e savedEntry) key() string { return fmt.Sprintf("go-Linux-X64-%s-%d-1", e.job, e.run) }

// budgetOf runs budget on what the entries' jobs saved and recorded.
func budgetOf(t *testing.T, saved []savedEntry) (string, string, error) {
	t.Helper()
	artifacts, cache := t.TempDir(), filepath.Join(t.TempDir(), "go-build")
	var listing strings.Builder
	for i, e := range saved {
		fmt.Fprintf(&listing, "%d\t%s\trefs/heads/main\t%d\t2026-12-04T12:00:%02dZ\n", i+1, e.key(), e.size, i)
		if e.unlisted {
			continue
		}
		if err := os.RemoveAll(cache); err != nil {
			t.Fatal(err)
		}
		for name, size := range e.files {
			path := filepath.Join(cache, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		record := exec.Command("bash", cacheActionDir+"record", filepath.Join(artifacts, strconv.Itoa(e.run), e.key()))
		record.Env = append(os.Environ(), "CACHED="+cache+"\n"+filepath.Join(cache, "absent"), "RESTS_ON="+e.restsOn)
		if out, err := record.CombinedOutput(); err != nil {
			t.Fatalf("record %s: %v\n%s", e.key(), err, out)
		}
	}
	return runBudgetOn(t, listing.String(), artifacts)
}

func runBudget(t *testing.T, entries string) (string, string, error) {
	t.Helper()
	return runBudgetOn(t, entries, t.TempDir())
}

// runBudgetOn runs budget with a gh that lists entries as the repository's
// caches and holds artifacts, a directory for each run of one for each
// artifact.
func runBudgetOn(t *testing.T, entries, artifacts string) (string, string, error) {
	t.Helper()
	caches := filepath.Join(t.TempDir(), "caches.tsv")
	if err := os.WriteFile(caches, []byte(entries), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := stub(t, map[string]string{"gh": `case "$*" in
"api --paginate repos/stubbedev/lys/actions/caches?"*) cat "$FAKE_CACHES" ;;
"api --paginate repos/stubbedev/lys/actions/runs/"*"/artifacts?"*)
	run=${3#*/runs/}
	run=${run%%/*}
	if [ -d "$FAKE_ARTIFACTS/$run" ]; then ls "$FAKE_ARTIFACTS/$run"; fi ;;
"run download $3 --repo stubbedev/lys --pattern go-*-$3-* --dir "*) mkdir -p "$9" && cp -R "$FAKE_ARTIFACTS/$3/." "$9" ;;
*) echo "unexpected gh $*" >&2; exit 1 ;;
esac`})
	cmd := exec.Command("bash", cacheActionDir+"budget")
	cmd.Env = append(os.Environ(),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"GITHUB_REPOSITORY=stubbedev/lys",
		"FAKE_CACHES="+caches,
		"FAKE_ARTIFACTS="+artifacts,
	)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

// Entries of 9.5 GB pass only when enough of them is files a job they rest
// on saved in the same run, which the next run of their jobs drops.
func TestBudgetLeavesOutOnlyTheCopiesOfWhatARootSavedInTheSameRun(t *testing.T) {
	const root, base, job = "go-lib-3-race-x86-64", "go-wm-2-race-x86-64", "go-wm-1-race-x86-64"
	shared := map[string]int{"aa/lib-d": 300, "aa/lib-a": 100}
	compiled := map[string]int{"aa/lib-d": 300, "aa/lib-a": 100, "bb/wm-d": 400}
	own := map[string]int{"bb/wm-d": 800}
	rootEntry := savedEntry{job: root, run: 7, size: 5_500_000_000, files: shared}
	for _, tc := range []struct {
		name    string
		entries []savedEntry
		counted string
		fits    bool
	}{
		{"a root's copies", []savedEntry{rootEntry, {job: job, run: 7, size: 4_000_000_000, restsOn: "  " + root + " ", files: compiled}}, "7500000000", true},
		{"copies of either of two jobs it rests on", []savedEntry{
			{job: root, run: 7, size: 5_000_000_000, files: map[string]int{"aa/lib-d": 300}},
			{job: base, run: 7, size: 500_000_000, files: map[string]int{"aa/lib-a": 100}},
			{job: job, run: 7, size: 4_000_000_000, restsOn: root + " " + base, files: compiled},
		}, "7500000000", true},
		{"copies a later run of other jobs left", []savedEntry{
			rootEntry,
			{job: job, run: 7, size: 3_900_000_000, restsOn: root, files: compiled},
			{job: "go-mail-x86-64", run: 8, size: 100_000_000, files: own},
		}, "7550000000", true},
		{"the same size without a copy", []savedEntry{rootEntry, {job: job, run: 7, size: 4_000_000_000, restsOn: root, files: own}}, "9500000000", false},
		{"a root of an older run", []savedEntry{{job: root, run: 6, size: 5_500_000_000, files: shared}, {job: job, run: 7, size: 4_000_000_000, restsOn: root, files: compiled}}, "9500000000", false},
		{"copies of a job it does not rest on", []savedEntry{rootEntry, {job: job, run: 7, size: 4_000_000_000, restsOn: base, files: compiled}}, "9500000000", false},
		{"an entry without a record", []savedEntry{rootEntry, {job: job, run: 7, size: 4_000_000_000, unlisted: true}}, "9500000000", false},
		{"a root without a record", []savedEntry{{job: root, run: 7, size: 5_500_000_000, unlisted: true}, {job: job, run: 7, size: 4_000_000_000, restsOn: root, files: compiled}}, "9500000000", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, err := budgetOf(t, tc.entries)
			if (err == nil) != tc.fits {
				t.Fatalf("budget = %v, want it to pass: %v\n%s%s", err, tc.fits, stdout, stderr)
			}
			if want := "budget: the caches take " + tc.counted + " bytes, "; !strings.Contains(stdout+stderr, want) {
				t.Errorf("budget = %q, want it to contain %q", stdout+stderr, want)
			}
		})
	}
}

// What the entries hold beyond their copies still grows past the budget, and
// the largest named are the largest without them.
func TestBudgetRefusesGrowthBesideCopiesAndRanksEntriesWithoutThem(t *testing.T) {
	const root = "go-lib-3-race-x86-64"
	saved := []savedEntry{
		{job: root, run: 7, size: 4_000_000_000, files: map[string]int{"aa/lib-d": 300}},
		{job: "go-ui-1-race-x86-64", run: 7, size: 5_000_000_000, restsOn: root, files: map[string]int{"aa/lib-d": 300, "bb/ui-d": 100}},
		{job: "go-mail-x86-64", run: 7, size: 4_500_000_000, restsOn: root, files: map[string]int{"cc/mail-d": 100}},
	}
	_, stderr, err := budgetOf(t, saved)
	if err == nil {
		t.Fatal("budget passed caches past its share without their copies")
	}
	if want := "budget: the caches take 9750000000 bytes, past 90%"; !strings.Contains(stderr, want) {
		t.Errorf("budget stderr = %q, want it to contain %q", stderr, want)
	}
	want := fmt.Sprintf("4500000000 %s refs/heads/main\n4000000000 %s refs/heads/main\n1250000000 %s refs/heads/main\n", saved[2].key(), saved[0].key(), saved[1].key())
	if !strings.HasSuffix(stderr, want) {
		t.Errorf("budget stderr = %q, want it to end with %q", stderr, want)
	}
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
