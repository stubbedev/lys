package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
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
	got := testConfig.cachePlan([]CacheEntry{own}, mainRef, mainRef)
	if fallback, ok := got.Fallbacks["go-ui-3-x86-64"]; ok {
		t.Errorf("go-ui-3-x86-64 has its own cache but falls back to %s", fallback)
	}
	if len(got.Stale) != 0 {
		t.Errorf("stale = %v, want none: every entry is a current job's", got.Stale)
	}
}

// A job restores only its newest entry, so every older one on the run's
// ref, left by a save whose supersede failed, is stale, a component job's
// and a package's as much as a Go job's; another ref's stay.
func TestEveryEntryANewerOneOfItsJobReplacesIsStale(t *testing.T) {
	entries := []CacheEntry{
		cacheEntry(1, "go-Linux-X64-go-ui-3-x86-64-100-1", 0),
		cacheEntry(2, "go-Linux-X64-go-ui-3-x86-64-90-2", -10),
		cacheEntry(3, "go-Linux-X64-ui-gpu-x86-64-100-1", 0),
		cacheEntry(4, "go-Linux-X64-ui-gpu-x86-64-90-1", -10),
		cacheEntry(5, "go-Linux-X64-package-wm-90-1", -10),
		{ID: 6, Key: "go-Linux-X64-go-ui-3-x86-64-80-1", Ref: "refs/pull/7/merge", CreatedAt: cacheEpoch.Add(-20 * time.Minute)},
		cacheEntry(7, "gomod-Linux-abc", -30),
	}
	got := testConfig.cachePlan(entries, mainRef, mainRef)
	if want := []CacheEntry{entries[1], entries[3]}; !reflect.DeepEqual(got.Stale, want) {
		t.Errorf("stale = %v, want the older entries of ui/3 and ui-gpu on %s, %v", got.Stale, mainRef, want)
	}
}

// Two entries of one job saved at the same time resolve to the lesser key
// whatever their order, as fallbacks do, so exactly one of them stays and
// no job falls back to the other.
func TestOfTwoEntriesOfAJobSavedAtOnceTheLesserKeyStays(t *testing.T) {
	a := cacheEntry(1, "go-Linux-X64-go-polkit-x86-64-100-1", 0)
	b := cacheEntry(2, "go-Linux-X64-go-polkit-x86-64-100-2", 0)
	for _, entries := range [][]CacheEntry{{a, b}, {b, a}} {
		got := testConfig.cachePlan(entries, mainRef, mainRef)
		if !reflect.DeepEqual(got.Stale, []CacheEntry{b}) {
			t.Errorf("stale from %v = %v, want %v", entries, got.Stale, b)
		}
		if f := got.Fallbacks["go-ui-3-x86-64"]; f != a.Key {
			t.Errorf("fallback from %v = %q, want the entry that stays, %q", entries, f, a.Key)
		}
	}
}

// An older entry of a job is no fallback, even when it is the only entry
// sharing the most targets: it is the newer one of that job that stays.
func TestAJobFallsBackToTheNewestEntryOfAnotherJobOnly(t *testing.T) {
	newer := cacheEntry(1, "go-Linux-X64-go-ui-1-ui-2-polkit-x86-64-100-1", 0)
	older := cacheEntry(2, "go-Linux-X64-go-ui-1-ui-2-polkit-x86-64-90-1", -10)
	got := testConfig.cachePlan([]CacheEntry{older, newer}, mainRef, mainRef)
	if f := got.Fallbacks["go-ui-1-ui-2-lib-race-x86-64"]; f != newer.Key {
		t.Errorf("fallback = %q, want %q", f, newer.Key)
	}
	if !reflect.DeepEqual(got.Stale, []CacheEntry{older}) {
		t.Errorf("stale = %v, want %v", got.Stale, older)
	}
}

var groupedConfig = Config{
	Components: map[string]Component{
		"ui":    {Gates: []string{"test"}, Race: true, Shards: [][]ShardEntry{packages("./widget"), packages("./app")}},
		"lib":   {Gates: []string{"vet", "test"}, Race: true},
		"login": {Gates: []string{"test"}, Race: true},
	},
	ShardedGates: []string{"test"},
	GoJobs: map[Runner][][]Target{
		X86_64:  {{target("ui/1:race")}, {target("ui/3:race")}, {target("ui/2:race"), target("lib:race")}, {target("ui/2:race")}, {target("ui:gates")}, {target("login")}, {target("lib")}},
		AArch64: {{target("ui")}, {target("lib")}},
	},
}

// The jobs of one cache group, the same suites of the same components,
// restore the entry of the one reaching furthest, its last part or the
// whole component, and save only what they compile beyond it; a job of
// other suites or other components keeps its own entry, and no job
// rests on another runner's.
func TestTheJobsOfACacheGroupRestTheirEntriesOnTheOneReachingFurthest(t *testing.T) {
	got := groupedConfig.cacheBases()
	want := map[string]string{
		"go-ui-1-race-x86-64": "go-ui-3-race-x86-64",
		"go-ui-2-race-x86-64": "go-ui-3-race-x86-64",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("bases = %v, want %v", got, want)
	}
}

// A whole component reaches every part of its group, and of jobs reaching
// as far the lesser id owns the group, whatever their order.
func TestAWholeComponentOwnsItsGroupAndEqualReachResolvesToTheLesserID(t *testing.T) {
	cfg := groupedConfig
	cfg.GoJobs = map[Runner][][]Target{X86_64: {{target("ui/3:race")}, {target("ui:race")}, {target("lib:race")}}}
	if got, want := cfg.cacheBases(), map[string]string{"go-ui-3-race-x86-64": "go-ui-race-x86-64"}; !reflect.DeepEqual(got, want) {
		t.Errorf("bases = %v, want %v", got, want)
	}
	for _, jobs := range [][][]Target{
		{{target("ui/2:race")}, {target("ui/2:race"), target("ui/1:race")}},
		{{target("ui/2:race"), target("ui/1:race")}, {target("ui/2:race")}},
	} {
		cfg.GoJobs = map[Runner][][]Target{X86_64: jobs}
		if got, want := cfg.cacheBases(), map[string]string{"go-ui-2-race-x86-64": "go-ui-2-race-ui-1-race-x86-64"}; !reflect.DeepEqual(got, want) {
			t.Errorf("bases of %v = %v, want %v", jobs, got, want)
		}
	}
}

// A job resting on its group's owner restores the owner's entry, so it
// takes no fallback, even before it saved an entry of its own.
func TestAJobRestingOnItsGroupsOwnerTakesNoFallback(t *testing.T) {
	owner := cacheEntry(1, "go-Linux-X64-go-ui-3-race-x86-64-100-1", 0)
	got := groupedConfig.cachePlan([]CacheEntry{owner}, mainRef, mainRef)
	for _, id := range []string{"go-ui-1-race-x86-64", "go-ui-2-race-x86-64"} {
		if f, ok := got.Fallbacks[id]; ok {
			t.Errorf("%s rests on go-ui-3-race-x86-64 but falls back to %s", id, f)
		}
		if got.Bases[id] != "go-ui-3-race-x86-64" {
			t.Errorf("%s rests on %q, want go-ui-3-race-x86-64", id, got.Bases[id])
		}
	}
	if f := got.Fallbacks["go-login-x86-64"]; f == "" {
		t.Error("go-login-x86-64, which rests on no job and saved nothing, has no fallback")
	}
}

// In ci/components.json the race parts of settings that split one test
// package rest on the job holding its last part, and so do shell's.
func TestTheRepositorysSplitRaceSuitesRestOnTheirLastPart(t *testing.T) {
	cfg, err := load(repository())
	if err != nil {
		t.Fatal(err)
	}
	bases := cfg.cacheBases()
	for _, job := range [][]Target{{target("settings/1:race")}, {target("settings/2:race")}, {target("settings/3:race")}} {
		if got := bases[goJobID(job, X86_64)]; got != "go-settings-4-race-settings-5-race-x86-64" {
			t.Errorf("%s rests on %q, want settings/4 and settings/5's job", goJobID(job, X86_64), got)
		}
	}
	if got := bases["go-shell-2-race-x86-64"]; got != "go-shell-1-race-shell-3-race-x86-64" {
		t.Errorf("shell/2's race job rests on %q, want shell/1 and shell/3's job", got)
	}
	for _, owner := range []string{"go-settings-4-race-settings-5-race-x86-64", "go-shell-1-race-shell-3-race-x86-64"} {
		if got, ok := bases[owner]; ok {
			t.Errorf("%s owns its group but rests on %s", owner, got)
		}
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

func TestTheFallbackAndTheBaseJoinOnlyTheirJobsMatrixEntries(t *testing.T) {
	p := plan(testConfig, []string{"lib", "ui"}, nil)
	jobs := withCaches(p.Jobs, CachePlan{
		Fallbacks: map[string]string{"go-ui-3-x86-64": "go-Linux-X64-go-ui-4-x86-64-1-1"},
		Bases:     map[string]string{"go-lib-gates-x86-64": "go-ui-3-x86-64"},
	})
	for _, m := range jobs {
		data, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		hasFallback, hasBase := strings.Contains(string(data), `"go-cache-fallback"`), strings.Contains(string(data), `"go-cache-base"`)
		if want := m.ID == "go-ui-3-x86-64"; hasFallback != want || want && m.GoCacheFallback != "go-Linux-X64-go-ui-4-x86-64-1-1" {
			t.Errorf("%s encodes as %s", m.ID, data)
		}
		if want := m.ID == "go-lib-gates-x86-64"; hasBase != want || want && m.GoCacheBase != "go-ui-3-x86-64" {
			t.Errorf("%s encodes as %s", m.ID, data)
		}
	}
	if p.Jobs[0].GoCacheFallback != "" || p.Jobs[0].GoCacheBase != "" {
		t.Error("withCaches changed the plan it was given")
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

const (
	ownRepository  = "stubbedev/lys"
	forkRepository = "someone/lys"
)

func planForGitHub(t *testing.T, ref, headRepository string, token bool) (map[string]string, error) {
	t.Helper()
	dir := t.TempDir()
	caches := filepath.Join(dir, "caches.json")
	stale := `{"id":1,"key":"go-Linux-X64-go-no-such-job-x86-64-90-1","ref":"refs/pull/7/merge","created_at":"2026-12-04T12:11:27Z"}` + "\n"
	if err := os.WriteFile(caches, []byte(stale), 0o600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "output")
	if err := os.WriteFile(output, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-github", "-all", "-caches", caches, "-cache-ref", ref, "-default-ref", mainRef, "-repository", ownRepository, "-head-repository", headRepository, "-cache-token=" + strconv.FormatBool(token)}
	if err := run(args, io.Discard, func(k string) string { return map[string]string{"GITHUB_OUTPUT": output}[k] }); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	outputs := map[string]string{}
	for line := range strings.Lines(string(data)) {
		key, value, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "=")
		if !ok {
			t.Fatalf("output line %q is no key=value", line)
		}
		if _, twice := outputs[key]; twice {
			t.Fatalf("output %s is written twice", key)
		}
		outputs[key] = value
	}
	return outputs, nil
}

func TestAForkPullRequestsPlanForGitHubSavesDeletesAndPushesNothing(t *testing.T) {
	for _, tc := range []struct {
		ref, head  string
		token      bool
		save, push string
	}{
		{"refs/pull/7/merge", forkRepository, false, "false", "false"},
		{"refs/pull/7/merge", ownRepository, true, "false", "true"},
		{mainRef, ownRepository, true, "true", "true"},
	} {
		got, err := planForGitHub(t, tc.ref, tc.head, tc.token)
		if err != nil {
			t.Fatalf("plan on %s from %s: %v", tc.ref, tc.head, err)
		}
		want := map[string]string{"save-caches": tc.save, "stale-caches": "[]", "push-cache": tc.push}
		for key, value := range want {
			if got[key] != value {
				t.Errorf("the plan on %s from %s has %s=%s, want %s", tc.ref, tc.head, key, got[key], value)
			}
		}
		for _, key := range []string{"components", "shells", "builds", "jobs", "lanes", "packages"} {
			if got[key] == "" || got[key] == "null" {
				t.Errorf("the plan on %s from %s has no %s", tc.ref, tc.head, key)
			}
		}
	}
}

func TestAForkPullRequestsPlanPlansTheSameWorkAsTheRepositorysOwn(t *testing.T) {
	fork, err := planForGitHub(t, "refs/pull/7/merge", forkRepository, false)
	if err != nil {
		t.Fatal(err)
	}
	own, err := planForGitHub(t, "refs/pull/7/merge", ownRepository, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"components", "shells", "builds", "jobs", "lanes", "packages"} {
		if fork[key] != own[key] {
			t.Errorf("a fork's pull request plans %s %s, want the repository's own %s", key, fork[key], own[key])
		}
	}
}

func TestOnlyTheRepositorysOwnCommitsPushToTheBinaryCache(t *testing.T) {
	for _, tc := range []struct {
		head  string
		token bool
		want  bool
	}{
		{ownRepository, true, true},
		{forkRepository, false, false},
		{forkRepository, true, false},
	} {
		got, err := binaryCachePush(ownRepository, tc.head, tc.token)
		if err != nil || got != tc.want {
			t.Errorf("binaryCachePush(%s, %s, %v) = %v, %v, want %v", ownRepository, tc.head, tc.token, got, err, tc.want)
		}
	}
}

func TestTheRepositorysOwnRunWithoutTheTokenFailsItsPlan(t *testing.T) {
	if _, err := binaryCachePush(ownRepository, ownRepository, false); err == nil || !strings.Contains(err.Error(), "XILO_TOKEN is not set") {
		t.Errorf("binaryCachePush without the token on the repository's own run = %v, want XILO_TOKEN named as missing", err)
	}
	if _, err := planForGitHub(t, mainRef, ownRepository, false); err == nil || !strings.Contains(err.Error(), "XILO_TOKEN is not set") {
		t.Errorf("the plan on %s without the token = %v, want it refused naming XILO_TOKEN", mainRef, err)
	}
}

func noEnv(string) string { return "" }

func TestThePlanForGitHubWithoutGITHUB_OUTPUTSaysSo(t *testing.T) {
	caches := filepath.Join(t.TempDir(), "caches.json")
	if err := os.WriteFile(caches, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-github", "-all", "-caches", caches, "-cache-ref", mainRef, "-default-ref", mainRef, "-repository", ownRepository, "-head-repository", ownRepository, "-cache-token"}
	if err := run(args, io.Discard, noEnv); err == nil || !strings.Contains(err.Error(), "GITHUB_OUTPUT is not set") {
		t.Errorf("run(%v) without GITHUB_OUTPUT = %v, want it refused naming GITHUB_OUTPUT", args, err)
	}
}

func TestThePlanForGitHubNeedsTheCachesBothFullRefsAndBothRepositories(t *testing.T) {
	full := []string{"-caches", "c.json", "-cache-ref", mainRef, "-default-ref", mainRef, "-repository", ownRepository, "-head-repository", ownRepository, "-cache-token"}
	for _, args := range [][]string{
		{"-github"},
		{"-github", "-caches", "c.json"},
		{"-github", "-cache-ref", mainRef},
		{"-github", "-caches", "c.json", "-cache-ref", mainRef},
		{"-github", "-caches", "c.json", "-default-ref", mainRef},
		{"-github", "-caches", "c.json", "-cache-ref", mainRef, "-default-ref", mainRef},
		{"-github", "-caches", "c.json", "-cache-ref", mainRef, "-default-ref", mainRef, "-repository", ownRepository, "-head-repository", ownRepository},
		{"-github", "-caches", "c.json", "-cache-ref", mainRef, "-default-ref", mainRef, "-repository", ownRepository, "-cache-token"},
		full,
		{"-repository", ownRepository},
		{"-cache-token=false"},
	} {
		if err := run(args, io.Discard, noEnv); err == nil || !strings.Contains(err.Error(), "go together") {
			t.Errorf("run(%v) = %v, want the flags refused together", args, err)
		}
	}
	for _, refs := range [][2]string{{"main", mainRef}, {mainRef, "main"}, {mainRef, "refs/heads/"}, {"refs//main", mainRef}, {"refs/heads", mainRef}} {
		args := []string{"-github", "-caches", "c.json", "-cache-ref", refs[0], "-default-ref", refs[1], "-repository", ownRepository, "-head-repository", ownRepository, "-cache-token"}
		if err := run(args, io.Discard, noEnv); err == nil || !strings.Contains(err.Error(), "is no full ref") {
			t.Errorf("run(%v) = %v, want the ref refused", args, err)
		}
	}
	for _, repos := range [][2]string{{"", ownRepository}, {ownRepository, ""}, {"stubbedev", ownRepository}, {ownRepository, "/lys"}, {"stubbedev/", ownRepository}, {ownRepository, "a/b/c"}} {
		args := []string{"-github", "-caches", "c.json", "-cache-ref", mainRef, "-default-ref", mainRef, "-repository", repos[0], "-head-repository", repos[1], "-cache-token"}
		if err := run(args, io.Discard, noEnv); err == nil || !strings.Contains(err.Error(), "is no repository") {
			t.Errorf("run(%v) = %v, want the repository refused", args, err)
		}
	}
}
