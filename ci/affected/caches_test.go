package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const mainRef = "refs/heads/main"

var cacheEpoch = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

func cacheEntry(id int64, key string, minutes int) CacheEntry {
	return CacheEntry{ID: id, Key: key, Ref: mainRef, CreatedAt: cacheEpoch.Add(time.Duration(minutes) * time.Minute)}
}

func TestAGoJobWithItsOwnCacheRestoresItAndKeepsIt(t *testing.T) {
	own := cacheEntry(1, "go-Linux-X64-go-ui-3-x86-64-100-1", 0)
	older := cacheEntry(2, "go-Linux-X64-go-ui-3-x86-64-90-2", -10)
	got := testConfig.cachePlan([]CacheEntry{own, older}, mainRef, mainRef)
	if fallback, ok := got.Fallbacks["go-ui-3-x86-64"]; ok {
		t.Errorf("go-ui-3-x86-64 has its own cache but falls back to %s", fallback)
	}
	if len(got.Stale) != 0 {
		t.Errorf("stale = %v, want none: every entry is a current job's", got.Stale)
	}
}

func TestARegroupedGoJobRestoresTheCacheSharingTheMostOfItsTargets(t *testing.T) {
	entries := []CacheEntry{
		cacheEntry(1, "go-Linux-X64-go-ui-1-ui-2-polkit-x86-64-100-1", 0),
		cacheEntry(2, "go-Linux-X64-go-ui-2-polkit-x86-64-200-1", 10),
	}
	got := testConfig.cachePlan(entries, mainRef, mainRef).Fallbacks["go-ui-1-ui-2-lib-race-x86-64"]
	if want := entries[0].Key; got != want {
		t.Errorf("fallback = %q, want %q, which holds two of its targets, over the newer one holding one", got, want)
	}
}

func TestARaceSuiteOutranksGatesTargetsAndAComponentOutranksNone(t *testing.T) {
	race := cacheEntry(1, "go-Linux-X64-go-lib-race-x86-64-100-1", 0)
	gates := cacheEntry(2, "go-Linux-X64-go-ui-2-x86-64-200-1", 10)
	if got := testConfig.cachePlan([]CacheEntry{race, gates}, mainRef, mainRef).Fallbacks["go-ui-1-ui-2-lib-race-x86-64"]; got != race.Key {
		t.Errorf("fallback = %q, want the race suite's %q over the newer gates part", got, race.Key)
	}
	component := cacheEntry(3, "go-Linux-X64-go-ui-4-x86-64-100-1", 0)
	unrelated := cacheEntry(4, "go-Linux-X64-go-polkit-x86-64-200-1", 10)
	if got := testConfig.cachePlan([]CacheEntry{component, unrelated}, mainRef, mainRef).Fallbacks["go-ui-3-x86-64"]; got != component.Key {
		t.Errorf("fallback = %q, want %q, another part of ui, over the newer polkit cache", got, component.Key)
	}
}

func TestAGoJobSharingNothingRestoresTheNewestGoJobCacheOfItsRunnerOnly(t *testing.T) {
	older := cacheEntry(1, "go-Linux-X64-go-polkit-x86-64-100-1", 0)
	newer := cacheEntry(2, "go-Linux-X64-go-login-x86-64-200-1", 10)
	arm := cacheEntry(3, "go-Linux-ARM64-go-polkit-aarch64-300-1", 20)
	component := cacheEntry(4, "go-Linux-X64-ui-gpu-x86-64-300-1", 30)
	pkg := cacheEntry(5, "go-Linux-X64-package-wm-300-1", 30)
	got := testConfig.cachePlan([]CacheEntry{older, newer, arm, component, pkg}, mainRef, mainRef)
	if f := got.Fallbacks["go-ui-3-x86-64"]; f != newer.Key {
		t.Errorf("x86_64 fallback = %q, want the newest x86_64 Go job cache %q", f, newer.Key)
	}
	if f := got.Fallbacks["go-lib-ui-aarch64"]; f != arm.Key {
		t.Errorf("aarch64 fallback = %q, want %q", f, arm.Key)
	}
}

func TestEqualCandidatesResolveToTheLesserKeyWhateverTheirOrder(t *testing.T) {
	a := cacheEntry(1, "go-Linux-X64-go-polkit-x86-64-100-1", 0)
	b := cacheEntry(2, "go-Linux-X64-go-login-x86-64-100-1", 0)
	for _, entries := range [][]CacheEntry{{a, b}, {b, a}} {
		if got := testConfig.cachePlan(entries, mainRef, mainRef).Fallbacks["go-ui-3-x86-64"]; got != b.Key {
			t.Errorf("fallback from %v = %q, want the lesser key %q", entries, got, b.Key)
		}
	}
}

func TestAGoJobWithoutAnyCacheOfItsRunnerHasNoFallback(t *testing.T) {
	got := testConfig.cachePlan([]CacheEntry{cacheEntry(1, "go-Linux-ARM64-go-polkit-aarch64-100-1", 0)}, mainRef, mainRef)
	if f, ok := got.Fallbacks["go-ui-3-x86-64"]; ok {
		t.Errorf("fallback = %q, want none", f)
	}
}

func TestOnlyUnrestoredCachesOfNoCurrentGoJobOnTheRunsRefAreStale(t *testing.T) {
	entries := []CacheEntry{
		cacheEntry(1, "go-Linux-X64-go-ui-3-x86-64-100-1", 0),
		cacheEntry(2, "go-Linux-X64-go-ui-1-ui-2-lib-race-x86-64-100-1", 0),
		cacheEntry(3, "go-Linux-ARM64-go-lib-ui-aarch64-100-1", 0),
		cacheEntry(4, "go-Linux-X64-go-lib-gates-polkit-x86-64-90-1", -10),
		cacheEntry(5, "go-Linux-X64-go-ui-3-ui-4-x86-64-90-1", -10),
		cacheEntry(6, "go-Linux-X64-ui-gpu-x86-64-90-1", -10),
		cacheEntry(7, "go-Linux-X64-package-wm-90-1", -10),
		{ID: 8, Key: "go-Linux-X64-go-polkit-x86-64-90-1", Ref: "refs/pull/7/merge", CreatedAt: cacheEpoch},
	}
	got := testConfig.cachePlan(entries, mainRef, mainRef)
	if f := got.Fallbacks["go-lib-gates-x86-64"]; f != entries[3].Key {
		t.Errorf("go-lib-gates-x86-64 falls back to %q, want %q", f, entries[3].Key)
	}
	if want := []CacheEntry{entries[4]}; !reflect.DeepEqual(got.Stale, want) {
		t.Errorf("stale = %v, want %v: the pinned fallback, current jobs', component jobs', packages' and another ref's stay", got.Stale, want)
	}
}

func TestNoCacheIsStaleWhenThereAreNone(t *testing.T) {
	got := testConfig.cachePlan(nil, mainRef, mainRef)
	data, err := json.Marshal(got.Stale)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "[]" {
		t.Errorf("stale encodes as %s, want []", data)
	}
}

func TestTheFallbackJoinsOnlyItsJobsMatrixEntry(t *testing.T) {
	p := plan(testConfig, []string{"lib", "ui"}, nil)
	jobs := withFallbacks(p.Jobs, map[string]string{"go-ui-3-x86-64": "go-Linux-X64-go-ui-4-x86-64-1-1"})
	for _, m := range jobs {
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		has := strings.Contains(string(data), `"go-cache-fallback"`)
		if want := m.ID == "go-ui-3-x86-64"; has != want || want && m.GoCacheFallback != "go-Linux-X64-go-ui-4-x86-64-1-1" {
			t.Errorf("%s encodes as %s", m.ID, data)
		}
	}
	if p.Jobs[0].GoCacheFallback != "" {
		t.Error("withFallbacks changed the plan it was given")
	}
}

func TestCacheEntriesParseAsGitHubListsThem(t *testing.T) {
	data := `{"id":1,"key":"go-Linux-X64-go-ui-3-x86-64-100-1","ref":"refs/heads/main","created_at":"2026-12-04T12:11:26.142519Z"}
{"id":2,"key":"gomod-Linux-abc","ref":"refs/pull/7/merge","created_at":"2026-12-04T12:11:27Z"}
`
	got, err := parseCacheEntries([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Key != "go-Linux-X64-go-ui-3-x86-64-100-1" || got[1].Ref != "refs/pull/7/merge" || got[0].CreatedAt.Nanosecond() != 142519000 {
		t.Errorf("parsed %+v", got)
	}
	if got, err := parseCacheEntries(nil); err != nil || len(got) != 0 {
		t.Errorf("no entries parse as %v, %v", got, err)
	}
}

func TestACacheEntryThatIsIncompleteOrUnknownIsRefused(t *testing.T) {
	for _, data := range []string{
		`{"id":1,"key":"k","ref":"refs/heads/main"}`,
		`{"key":"k","ref":"refs/heads/main","created_at":"2026-12-04T12:11:27Z"}`,
		`{"id":1,"ref":"refs/heads/main","created_at":"2026-12-04T12:11:27Z"}`,
		`{"id":1,"key":"k","ref":"main","created_at":"2026-12-04T12:11:27Z"}`,
		`{"id":1,"key":"k","ref":"refs/heads/main","created_at":"2026-12-04T12:11:27Z","size_in_bytes":3}`,
		`[{"id":1}]`,
	} {
		if _, err := parseCacheEntries([]byte(data)); err == nil {
			t.Errorf("%s parses", data)
		}
	}
}

func TestOnlyARunOnTheDefaultBranchSavesAndDeletesCaches(t *testing.T) {
	own := cacheEntry(1, "go-Linux-X64-go-ui-3-x86-64-90-1", -10)
	stale := cacheEntry(2, "go-Linux-X64-go-gone-x86-64-80-1", -20)
	onMain := testConfig.cachePlan([]CacheEntry{own, stale}, mainRef, mainRef)
	if !onMain.Save || !reflect.DeepEqual(onMain.Stale, []CacheEntry{stale}) {
		t.Errorf("a run on %s plans save %v and stale %v, want it to save and delete %s", mainRef, onMain.Save, onMain.Stale, stale.Key)
	}
	for _, ref := range []string{"refs/pull/7/merge", "refs/heads/flake-lock-update", "refs/tags/v0.5.3"} {
		entries := []CacheEntry{own, stale}
		for _, e := range []CacheEntry{own, stale} {
			e.ID += 10
			e.Ref = ref
			entries = append(entries, e)
		}
		got := testConfig.cachePlan(entries, ref, mainRef)
		if got.Save || len(got.Stale) != 0 {
			t.Errorf("a run on %s plans save %v and stale %v, want it to save and delete nothing", ref, got.Save, got.Stale)
		}
		if !reflect.DeepEqual(got.Fallbacks, onMain.Fallbacks) {
			t.Errorf("a run on %s falls back to %v, want the default branch's %v", ref, got.Fallbacks, onMain.Fallbacks)
		}
	}
}

func TestAForkPullRequestsPlanForGitHubSavesAndDeletesNoCache(t *testing.T) {
	dir := t.TempDir()
	caches := filepath.Join(dir, "caches.json")
	stale := `{"id":1,"key":"go-Linux-X64-go-no-such-job-x86-64-90-1","ref":"refs/pull/7/merge","created_at":"2026-12-04T12:11:27Z"}` + "\n"
	if err := os.WriteFile(caches, []byte(stale), 0o600); err != nil {
		t.Fatal(err)
	}
	for ref, want := range map[string]string{
		"refs/pull/7/merge": "save-caches=false\nstale-caches=[]\n",
		mainRef:             "save-caches=true\nstale-caches=[]\n",
	} {
		output := filepath.Join(dir, "output")
		if err := os.WriteFile(output, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("GITHUB_OUTPUT", output)
		if err := run([]string{"-github", "-all", "-caches", caches, "-cache-ref", ref, "-default-ref", mainRef}, io.Discard); err != nil {
			t.Fatalf("plan on %s: %v", ref, err)
		}
		data, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(string(data), want) {
			t.Errorf("the plan on %s ends %q, want %q", ref, data[max(0, len(data)-80):], want)
		}
	}
}

func TestThePlanForGitHubNeedsTheCachesAndBothFullRefs(t *testing.T) {
	for _, args := range [][]string{
		{"-github"},
		{"-github", "-caches", "c.json"},
		{"-github", "-cache-ref", mainRef},
		{"-github", "-caches", "c.json", "-cache-ref", mainRef},
		{"-github", "-caches", "c.json", "-default-ref", mainRef},
		{"-caches", "c.json", "-cache-ref", mainRef, "-default-ref", mainRef},
	} {
		if err := run(args, io.Discard); err == nil || !strings.Contains(err.Error(), "go together") {
			t.Errorf("run(%v) = %v, want the flags refused together", args, err)
		}
	}
	for _, refs := range [][2]string{{"main", mainRef}, {mainRef, "main"}, {mainRef, "refs/heads/"}, {"refs//main", mainRef}, {"refs/heads", mainRef}} {
		args := []string{"-github", "-caches", "c.json", "-cache-ref", refs[0], "-default-ref", refs[1]}
		if err := run(args, io.Discard); err == nil || !strings.Contains(err.Error(), "is no full ref") {
			t.Errorf("run(%v) = %v, want the ref refused", args, err)
		}
	}
}
